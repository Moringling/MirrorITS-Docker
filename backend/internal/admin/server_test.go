package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"hub.itstudio.club/backend/internal/source"
	"hub.itstudio.club/backend/internal/store"
)

func testSources(t *testing.T) *source.Set {
	t.Helper()
	public := true
	set, err := source.NewSet([]*source.Source{{
		ID:          "docker",
		Name:        "Docker Hub",
		Host:        "hub.test",
		Default:     true,
		RemoteURL:   "https://registry-1.docker.io",
		TTL:         "168h",
		StorageRoot: t.TempDir(),
		Listen:      "127.0.0.1:0",
		AdminURL:    "http://127.0.0.1:1",
		Public:      &public,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func testServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "mirror.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.MigrateDir(db, "../../../migrations"); err != nil {
		t.Fatal(err)
	}
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertUser(t.Context(), db, "admin", hash); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(testSources(t), db, t.TempDir())
	return srv, srv.Handler()
}

func call(handler http.Handler, method, path string, body any, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAdminSessionAndAnnouncements(t *testing.T) {
	_, handler := testServer(t)
	login := call(handler, http.MethodPost, "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "correct horse battery staple",
	}, nil, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	var session SessionInfo
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.Username != "admin" || session.CSRF == "" {
		t.Fatalf("unexpected session: %+v", session)
	}
	cookies := login.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login did not set a session cookie")
	}
	cookie := cookies[0]

	check := call(handler, http.MethodGet, "/api/v1/admin/session", nil, cookie, "")
	if check.Code != http.StatusOK {
		t.Fatalf("session: %d %s", check.Code, check.Body.String())
	}

	withoutCSRF := call(handler, http.MethodPost, "/api/v1/admin/announcements", map[string]any{
		"title": "维护通知", "body": "今晚维护", "published": true,
	}, cookie, "")
	if withoutCSRF.Code != http.StatusForbidden {
		t.Fatalf("missing csrf should be forbidden: %d", withoutCSRF.Code)
	}

	create := call(handler, http.MethodPost, "/api/v1/admin/announcements", map[string]any{
		"title": "维护通知", "body": "今晚维护", "published": true, "pinned": true,
	}, cookie, session.CSRF)
	if create.Code != http.StatusCreated {
		t.Fatalf("create announcement: %d %s", create.Code, create.Body.String())
	}
	public := call(handler, http.MethodGet, "/api/v1/announcements", nil, nil, "")
	if public.Code != http.StatusOK || !strings.Contains(public.Body.String(), "维护通知") {
		t.Fatalf("published announcement missing: %d %s", public.Code, public.Body.String())
	}
}

func TestAdminRepositoryMetadata(t *testing.T) {
	_, handler := testServer(t)
	login := call(handler, http.MethodPost, "/api/v1/admin/login", map[string]string{
		"username": "admin",
		"password": "correct horse battery staple",
	}, nil, "")
	var session SessionInfo
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	cookie := login.Result().Cookies()[0]

	update := call(handler, http.MethodPut, "/api/v1/admin/repositories/library/nginx", map[string]any{
		"description": "fast web server",
		"readme":      "# Nginx\n\nREADME",
		"category":    "docker",
		"website":     "https://nginx.org/",
		"visible":     true,
	}, cookie, session.CSRF)
	if update.Code != http.StatusOK {
		t.Fatalf("update metadata: %d %s", update.Code, update.Body.String())
	}
	if !strings.Contains(update.Body.String(), "fast web server") {
		t.Fatalf("unexpected metadata: %s", update.Body.String())
	}
}
