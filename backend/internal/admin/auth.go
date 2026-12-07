package admin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"hub.itstudio.club/backend/internal/store"
)

const (
	sessionCookieName = "mirrorits_admin"
	sessionTTL        = 24 * time.Hour
)

type SessionInfo struct {
	Username string `json:"username"`
	CSRF     string `json:"csrf"`
}

type sessionEntry struct {
	Username string
	CSRF     string
	Expires  time.Time
}

type sessionStore struct {
	mu     sync.Mutex
	tokens map[string]sessionEntry
}

func newSessionStore() *sessionStore {
	return &sessionStore{tokens: make(map[string]sessionEntry)}
}

func (s *sessionStore) add(token string, entry sessionEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[token] = entry
}

func (s *sessionStore) get(token string) (sessionEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.tokens[token]
	if !ok || time.Now().After(entry.Expires) {
		delete(s.tokens, token)
		return sessionEntry{}, false
	}
	return entry, true
}

func (s *sessionStore) remove(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, token)
}

type sessionContextKey struct{}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func GeneratePassword() (string, error) {
	buffer := make([]byte, 18)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func randomToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	if input.Username == "" || input.Password == "" {
		writeError(w, http.StatusBadRequest, errors.New("missing credentials"))
		return
	}
	user, err := store.GetUserByUsername(r.Context(), s.db, input.Username)
	if err != nil {
		if err == sql.ErrNoRows {
			s.auditAs(input.Username, "login", "", "denied")
			writeError(w, http.StatusUnauthorized, errors.New("invalid credentials"))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)) != nil {
		s.auditAs(input.Username, "login", "", "denied")
		writeError(w, http.StatusUnauthorized, errors.New("invalid credentials"))
		return
	}
	token, err := randomToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.sessions.add(token, sessionEntry{Username: user.Username, CSRF: csrf, Expires: time.Now().Add(sessionTTL)})
	s.setSessionCookie(w, r, token)
	s.auditAs(user.Username, "login", "", "success")
	writeJSON(w, http.StatusOK, SessionInfo{Username: user.Username, CSRF: csrf})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if entry, ok := s.sessions.get(cookie.Value); ok {
			s.auditAs(entry.Username, "logout", "", "success")
		}
		s.sessions.remove(cookie.Value)
	}
	s.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	session, ok := currentSession(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	writeJSON(w, http.StatusOK, SessionInfo{Username: session.Username, CSRF: session.CSRF})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   requestIsSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestIsSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func requestIsSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func currentSession(ctx context.Context) (SessionInfo, bool) {
	session, ok := ctx.Value(sessionContextKey{}).(SessionInfo)
	return session, ok
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, errors.New("unauthorized"))
			return
		}
		entry, ok := s.sessions.get(cookie.Value)
		if !ok {
			writeError(w, http.StatusUnauthorized, errors.New("unauthorized"))
			return
		}
		session := SessionInfo{Username: entry.Username, CSRF: entry.CSRF}
		ctx := context.WithValue(r.Context(), sessionContextKey{}, session)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			token := r.Header.Get("X-CSRF-Token")
			session, _ := currentSession(r.Context())
			if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(session.CSRF)) != 1 {
				writeError(w, http.StatusForbidden, errors.New("invalid csrf token"))
				return
			}
		}
		next(w, r)
	})
}
