package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"hub.itstudio.club/backend/internal/client"
	"hub.itstudio.club/backend/internal/source"
	"hub.itstudio.club/backend/internal/store"
)

type Server struct {
	sources   *source.Set
	clients   map[string]*client.RegistryClient
	db        *sql.DB
	uploadDir string
	sessions  *sessionStore
	cacheMu   sync.Mutex
	cacheJobs map[string]*CacheJob
}

func NewServer(sources *source.Set, db *sql.DB, uploadDir string) *Server {
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	clients := make(map[string]*client.RegistryClient, len(sources.Sources))
	for _, item := range sources.Sources {
		clients[item.ID] = client.NewRegistryClient(item.InternalURL())
	}
	return &Server{
		sources:   sources,
		clients:   clients,
		db:        db,
		uploadDir: uploadDir,
		sessions:  newSessionStore(),
		cacheJobs: make(map[string]*CacheJob),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/sources", s.listSources)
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

	mux.HandleFunc("GET /api/v1/admin/sources", s.withAuth(s.adminSources))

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

func contextWithSourceTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 15*time.Second)
}

func (s *Server) client(sourceID string) (*client.RegistryClient, *source.Source, error) {
	item := s.sources.ByID(sourceID)
	if item == nil {
		return nil, nil, errors.New("unknown source")
	}
	reg, ok := s.clients[sourceID]
	if !ok {
		return nil, nil, errors.New("source is not configured")
	}
	return reg, item, nil
}

func (s *Server) resolveRepo(r *http.Request) (*source.Source, string, string, error) {
	key := r.PathValue("name")
	item, repo, err := s.sources.ParseKey(key)
	if err != nil {
		return nil, "", "", err
	}
	if err := validateRepoName(repo); err != nil {
		return nil, "", "", err
	}
	return item, repo, item.Key(repo), nil
}

func (s *Server) resolvePublicRepo(r *http.Request) (*source.Source, string, string, error) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
		return nil, "", "", err
	}
	if !item.PublicEnabled() {
		return nil, "", "", errors.New("repository not found")
	}
	return item, repo, key, nil
}

func (s *Server) sourceID(value string) (*source.Source, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		if s.sources.Default == nil {
			return nil, errors.New("no default source configured")
		}
		return s.sources.Default, nil
	}
	item := s.sources.ByID(value)
	if item == nil {
		return nil, errors.New("unknown source")
	}
	return item, nil
}

type sourceError struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

type repositoryItem struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
	Host       string `json:"host"`
	Name       string `json:"name"`
	PullName   string `json:"pullName"`

	Description string `json:"description"`
	Category    string `json:"category"`
	Website     string `json:"website"`
	Visible     bool   `json:"visible"`
	HasReadme   bool   `json:"hasReadme"`
	FileCount   int    `json:"fileCount,omitempty"`
}

type listedSource struct {
	item  *source.Source
	repos []string
	err   error
}

func (s *Server) collectRepositories(ctx context.Context, publicOnly, withFileCount bool) ([]repositoryItem, []sourceError, error) {
	metadata, err := store.ListRepositoryMetadata(ctx, s.db)
	if err != nil {
		return nil, nil, err
	}
	counts := map[string]int{}
	if withFileCount {
		counts, err = store.CountRepositoryFiles(ctx, s.db)
		if err != nil {
			return nil, nil, err
		}
	}

	selected := make([]*source.Source, 0, len(s.sources.Sources))
	for _, item := range s.sources.Sources {
		if publicOnly && !item.PublicEnabled() {
			continue
		}
		selected = append(selected, item)
	}

	results := make([]listedSource, len(selected))
	var wg sync.WaitGroup
	for i, item := range selected {
		wg.Add(1)
		go func(i int, item *source.Source) {
			defer wg.Done()
			reg, _, err := s.client(item.ID)
			if err != nil {
				results[i] = listedSource{item: item, err: err}
				return
			}
			repos, err := reg.ListRepositories(ctx)
			results[i] = listedSource{item: item, repos: repos, err: err}
		}(i, item)
	}
	wg.Wait()

	items := make([]repositoryItem, 0)
	errs := make([]sourceError, 0)
	for _, result := range results {
		if result.err != nil {
			errs = append(errs, sourceError{Source: result.item.ID, Error: result.err.Error()})
			continue
		}
		sort.Strings(result.repos)
		for _, repo := range result.repos {
			key := result.item.Key(repo)
			meta, ok := metadata[key]
			if !ok {
				meta = defaultRepositoryMetadata(result.item, repo)
			}
			items = append(items, repositoryItem{
				ID:          key,
				Source:      result.item.ID,
				SourceName:  result.item.Name,
				Host:        result.item.Host,
				Name:        repo,
				PullName:    repo,
				Description: meta.Description,
				Category:    meta.Category,
				Website:     meta.Website,
				Visible:     meta.Visible,
				HasReadme:   meta.Readme != "",
				FileCount:   counts[key],
			})
		}
	}
	return items, errs, nil
}

func (s *Server) listSources(w http.ResponseWriter, _ *http.Request) {
	items := make([]map[string]any, 0, len(s.sources.Sources))
	for _, item := range s.sources.PublicSources() {
		items = append(items, map[string]any{
			"id":      item.ID,
			"name":    item.Name,
			"host":    item.Host,
			"default": item == s.sources.Default,
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"sources": items, "total": len(items)})
}

func (s *Server) adminSources(w http.ResponseWriter, _ *http.Request) {
	items := make([]map[string]any, 0, len(s.sources.Sources))
	for _, item := range s.sources.Sources {
		items = append(items, map[string]any{
			"id":             item.ID,
			"name":           item.Name,
			"host":           item.Host,
			"default":        item == s.sources.Default,
			"public":         item.PublicEnabled(),
			"remoteurl":      item.RemoteURL,
			"listen":         item.Listen,
			"hasCredentials": item.Username != "" || item.CredentialHelper != "",
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"sources": items, "total": len(items)})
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
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	items, sourceErrors, err := s.collectRepositories(ctx, true, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	legacyRepos, legacyDetails := legacyRepositoryFields(items, s.sources.Default)
	publicErrors := make([]sourceError, 0, len(sourceErrors))
	for _, item := range sourceErrors {
		publicErrors = append(publicErrors, sourceError{Source: item.Source, Error: "unavailable"})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        items,
		"repositories": legacyRepos,
		"details":      legacyDetails,
		"sources":      s.publicSourceViews(),
		"errors":       publicErrors,
		"total":        len(items),
	})
}

func (s *Server) publicSourceViews() []map[string]any {
	items := make([]map[string]any, 0, len(s.sources.Sources))
	for _, item := range s.sources.PublicSources() {
		items = append(items, map[string]any{
			"id":      item.ID,
			"name":    item.Name,
			"host":    item.Host,
			"default": item == s.sources.Default,
		})
	}
	return items
}

func legacyRepositoryFields(items []repositoryItem, defaultSource *source.Source) ([]string, []publicRepositoryDetail) {
	if defaultSource == nil {
		return []string{}, []publicRepositoryDetail{}
	}
	repos := make([]string, 0)
	details := make([]publicRepositoryDetail, 0)
	for _, item := range items {
		if item.Source != defaultSource.ID {
			continue
		}
		repos = append(repos, item.Name)
		details = append(details, publicRepositoryDetail{
			Name:        item.Name,
			Description: item.Description,
			Category:    item.Category,
			Website:     item.Website,
			Visible:     item.Visible,
			HasReadme:   item.HasReadme,
		})
	}
	return repos, details
}

func (s *Server) getRepository(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolvePublicRepo(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reg, _, err := s.client(item.ID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	tags, err := reg.ListTags(r.Context(), repo)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	metadata, _, err := store.GetRepositoryMetadata(r.Context(), s.db, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	files, err := store.ListRepositoryFiles(r.Context(), s.db, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         key,
		"source":     item.ID,
		"sourceName": item.Name,
		"host":       item.Host,
		"name":       repo,
		"pullName":   repo,
		"tags":       tags,
		"metadata":   metadata,
		"files":      files,
	})
}

func (s *Server) deleteRepository(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	repoPath := filepath.Join(item.StorageRoot, "docker", "registry", "v2", "repositories", filepath.FromSlash(repo))
	if err := os.RemoveAll(repoPath); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.DeleteRepositoryMetadata(r.Context(), s.db, key); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.DeleteRepositoryFiles(r.Context(), s.db, key); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_ = os.RemoveAll(s.repositoryUploadDir(item, repo))
	s.audit(r, "repository_delete", key, "success")
	writeJSON(w, http.StatusOK, map[string]any{"evicted": repo, "id": key, "source": item.ID})
}

func validateRepoName(name string) error {
	if name == "" || strings.Contains(name, "..") || filepath.IsAbs(name) {
		return errors.New("invalid repository name")
	}
	if strings.Contains(name, "~") {
		return errors.New("invalid repository name")
	}
	if strings.Contains(name, "\\") {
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
