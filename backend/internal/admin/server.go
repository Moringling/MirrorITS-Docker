package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"hub.itstudio.club/backend/internal/client"
	"hub.itstudio.club/backend/internal/store"
)

type Server struct {
	reg         *client.RegistryClient
	db          *sql.DB
	storageRoot string
	uploadDir   string
	sessions    *sessionStore
	cacheMu     sync.Mutex
	cacheJobs   map[string]*CacheJob
}

func NewServer(reg *client.RegistryClient, db *sql.DB, storageRoot, uploadDir string) *Server {
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	return &Server{
		reg:         reg,
		db:          db,
		storageRoot: storageRoot,
		uploadDir:   uploadDir,
		sessions:    newSessionStore(),
		cacheJobs:   make(map[string]*CacheJob),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/repositories", s.listRepositories)
	mux.HandleFunc("GET /api/v1/repositories/{name...}", s.getRepository)
	mux.HandleFunc("GET /api/v1/files/{name...}", s.publicRepositoryFile)
	mux.HandleFunc("GET /api/v1/announcements", s.listAnnouncements)
	mux.HandleFunc("GET /api/v1/pages/{slug}", s.getPage)
	mux.HandleFunc("GET /api/v1/healthz", s.healthz)

	mux.HandleFunc("POST /api/v1/admin/login", s.login)
	mux.HandleFunc("POST /api/v1/admin/logout", s.logout)
	mux.HandleFunc("GET /api/v1/admin/session", s.withAuth(s.session))

	mux.HandleFunc("GET /api/v1/admin/pages/{slug}", s.withAuth(s.getPage))
	mux.HandleFunc("PUT /api/v1/admin/pages/{slug}", s.withAdmin(s.updatePage))

	mux.HandleFunc("GET /api/v1/admin/announcements", s.withAuth(s.adminAnnouncements))
	mux.HandleFunc("POST /api/v1/admin/announcements", s.withAdmin(s.createAnnouncement))
	mux.HandleFunc("PUT /api/v1/admin/announcements/{id}", s.withAdmin(s.updateAnnouncement))
	mux.HandleFunc("DELETE /api/v1/admin/announcements/{id}", s.withAdmin(s.deleteAnnouncement))

	mux.HandleFunc("GET /api/v1/admin/repositories", s.withAuth(s.adminListRepositories))
	mux.HandleFunc("POST /api/v1/admin/repositories", s.withAdmin(s.createRepository))
	mux.HandleFunc("GET /api/v1/admin/repositories/{name...}", s.withAuth(s.adminGetRepository))
	mux.HandleFunc("PUT /api/v1/admin/repositories/{name...}", s.withAdmin(s.adminUpdateRepository))
	mux.HandleFunc("DELETE /api/v1/admin/repositories/{name...}", s.withAdmin(s.deleteRepository))
	mux.HandleFunc("POST /api/v1/admin/files/{name...}", s.withAdmin(s.adminUploadFile))
	mux.HandleFunc("DELETE /api/v1/admin/files/{name...}", s.withAdmin(s.adminDeleteFile))
	mux.HandleFunc("POST /api/v1/admin/tags/{name...}", s.withAdmin(s.adminCreateTag))
	mux.HandleFunc("DELETE /api/v1/admin/tags/{name...}", s.withAdmin(s.adminDeleteTag))
	mux.HandleFunc("POST /api/v1/admin/cache/{name...}", s.withAdmin(s.startCache))
	mux.HandleFunc("GET /api/v1/admin/cache-jobs/{id}", s.withAuth(s.cacheJob))
	mux.HandleFunc("GET /api/v1/admin/stats", s.withAuth(s.adminStats))
	mux.HandleFunc("GET /api/v1/admin/audit", s.withAuth(s.adminAudit))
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

type publicRepositoryDetail struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Website     string `json:"website"`
	Visible     bool   `json:"visible"`
	HasReadme   bool   `json:"hasReadme"`
}

func (s *Server) listRepositories(w http.ResponseWriter, r *http.Request) {
	repos, err := s.reg.ListRepositories(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	metadata, err := store.ListRepositoryMetadata(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	details := make([]publicRepositoryDetail, 0, len(repos))
	for _, name := range repos {
		meta, ok := metadata[name]
		if !ok {
			meta = defaultRepositoryMetadata(name)
		}
		details = append(details, publicRepositoryDetail{
			Name:        name,
			Description: meta.Description,
			Category:    meta.Category,
			Website:     meta.Website,
			Visible:     meta.Visible,
			HasReadme:   meta.Readme != "",
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"repositories": repos,
		"details":      details,
		"total":        len(repos),
	})
}

func (s *Server) getRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tags, err := s.reg.ListTags(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	metadata, _, err := store.GetRepositoryMetadata(r.Context(), s.db, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	files, err := store.ListRepositoryFiles(r.Context(), s.db, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":     name,
		"tags":     tags,
		"metadata": metadata,
		"files":    files,
	})
}

func (s *Server) deleteRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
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
	if err := store.DeleteRepositoryFiles(r.Context(), s.db, name); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.DeleteRepositoryMetadata(r.Context(), s.db, name); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_ = os.RemoveAll(filepath.Join(s.uploadDir, filepath.FromSlash(name)))
	s.audit(r, "repository_delete", name, "success")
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
