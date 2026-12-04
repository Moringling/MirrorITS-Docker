package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"hub.itstudio.club/backend/internal/client"
	"hub.itstudio.club/backend/internal/store"
)

type Server struct {
	reg         *client.RegistryClient
	db          *sql.DB
	storageRoot string
}

func NewServer(reg *client.RegistryClient, db *sql.DB, storageRoot string) *Server {
	return &Server{reg: reg, db: db, storageRoot: storageRoot}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/repositories", s.listRepositories)
	mux.HandleFunc("GET /api/v1/repositories/{name...}", s.getRepository)
	mux.HandleFunc("DELETE /api/v1/repositories/{name...}", s.deleteRepository)
	mux.HandleFunc("GET /api/v1/announcements", s.listAnnouncements)
	mux.HandleFunc("GET /api/v1/healthz", s.healthz)
	return mux
}

func (s *Server) listAnnouncements(w http.ResponseWriter, r *http.Request) {
	announcements, err := store.ListPublishedAnnouncements(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"announcements": announcements,
		"total":         len(announcements),
	})
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) listRepositories(w http.ResponseWriter, r *http.Request) {
	repos, err := s.reg.ListRepositories(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"repositories": repos, "total": len(repos)})
}

func (s *Server) getRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, errors.New("missing name"))
		return
	}
	tags, err := s.reg.ListTags(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "tags": tags})
}

func (s *Server) deleteRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, errors.New("mssing name"))
		return
	}
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	repoPath := filepath.Join(s.storageRoot, "docker", "registry", "v2", "repositories", filepath.FromSlash(name))
	if err := os.RemoveAll(repoPath); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.DeleteRepository(r.Context(), s.db, name); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"evicted": name})
}

func validateRepoName(name string) error {
	if name == "" || strings.Contains(name, "..") || filepath.IsAbs(name) {
		return errors.New("invalid repository name")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
