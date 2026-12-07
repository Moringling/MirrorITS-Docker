package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hub.itstudio.club/backend/internal/store"
)

var tagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
var imageNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$`)

func validateTag(tag string) error {
	if !tagPattern.MatchString(tag) {
		return errors.New("invalid tag")
	}
	return nil
}

func normalizeCategory(value string) (string, error) {
	category := strings.TrimSpace(value)
	if category == "" {
		return "docker", nil
	}
	if category != "docker" && category != "k8s" && category != "other" {
		return "", errors.New("invalid category")
	}
	return category, nil
}

func normalizeWebsite(value string) (string, error) {
	website := strings.TrimSpace(value)
	if website == "" {
		return "", nil
	}
	parsed, err := url.Parse(website)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("website must be an http(s) URL")
	}
	return website, nil
}

// normalizeImageName turns common Docker Hub input into the repository path
// used by the local registry. Official images such as "nginx" become
// "library/nginx".
func normalizeImageName(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	for _, prefix := range []string{"https://", "http://", "docker.io/", "index.docker.io/", "registry-1.docker.io/"} {
		name = strings.TrimPrefix(name, prefix)
	}
	name = strings.Trim(name, "/")
	if name == "" {
		return "", errors.New("image name is required")
	}
	if !strings.Contains(name, "/") {
		name = "library/" + name
	}
	if len(name) > 255 || !imageNamePattern.MatchString(name) {
		return "", errors.New("invalid repository name")
	}
	return name, nil
}

type repositorySummary struct {
	Name      string                   `json:"name"`
	Metadata  store.RepositoryMetadata `json:"metadata"`
	FileCount int                      `json:"fileCount"`
}

type repositoryDetail struct {
	Name     string                   `json:"name"`
	Tags     []string                 `json:"tags"`
	Metadata store.RepositoryMetadata `json:"metadata"`
	Files    []store.RepositoryFile   `json:"files"`
}

func defaultRepositoryMetadata(name string) store.RepositoryMetadata {
	return store.RepositoryMetadata{Name: name, Category: "docker", Visible: true}
}

func (s *Server) adminListRepositories(w http.ResponseWriter, r *http.Request) {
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
	counts, err := store.CountRepositoryFiles(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	items := make([]repositorySummary, 0, len(repos))
	for _, name := range repos {
		meta, ok := metadata[name]
		if !ok {
			meta = defaultRepositoryMetadata(name)
		}
		meta.Readme = ""
		items = append(items, repositorySummary{Name: name, Metadata: meta, FileCount: counts[name]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"repositories": items, "total": len(items)})
}

func (s *Server) adminGetRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tags, err := s.reg.ListTags(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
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
	writeJSON(w, http.StatusOK, repositoryDetail{Name: name, Tags: tags, Metadata: metadata, Files: files})
}

func (s *Server) adminUpdateRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var input struct {
		Description string `json:"description"`
		Readme      string `json:"readme"`
		Category    string `json:"category"`
		Website     string `json:"website"`
		Visible     bool   `json:"visible"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	category, err := normalizeCategory(input.Category)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	website, err := normalizeWebsite(input.Website)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	item := store.RepositoryMetadata{
		Name:        name,
		Description: strings.TrimSpace(input.Description),
		Readme:      input.Readme,
		Category:    category,
		Website:     website,
		Visible:     input.Visible,
	}
	if err := store.UpsertRepositoryMetadata(r.Context(), s.db, item); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	saved, _, err := store.GetRepositoryMetadata(r.Context(), s.db, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "repository_update", name, "success")
	writeJSON(w, http.StatusOK, saved)
}

type createRepositoryInput struct {
	Name        string  `json:"name"`
	Tag         string  `json:"tag"`
	Description *string `json:"description"`
	Readme      *string `json:"readme"`
	Category    *string `json:"category"`
	Website     *string `json:"website"`
	Visible     *bool   `json:"visible"`
}

// createRepository adds a Docker Hub image to the mirror. It stores the image
// metadata and asks the pull-through registry to cache the requested tag in
// the background.
func (s *Server) createRepository(w http.ResponseWriter, r *http.Request) {
	var input createRepositoryInput
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	name, err := normalizeImageName(input.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tag := strings.TrimSpace(input.Tag)
	if tag == "" {
		tag = "latest"
	}
	if err := validateTag(tag); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	item, _, err := store.GetRepositoryMetadata(r.Context(), s.db, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if input.Description != nil {
		item.Description = strings.TrimSpace(*input.Description)
	}
	if input.Readme != nil {
		item.Readme = *input.Readme
	}
	if input.Category != nil {
		item.Category, err = normalizeCategory(*input.Category)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if input.Website != nil {
		item.Website, err = normalizeWebsite(*input.Website)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if input.Visible != nil {
		item.Visible = *input.Visible
	}
	item.Name = name
	if err := store.UpsertRepositoryMetadata(r.Context(), s.db, item); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	job, err := s.enqueueCache(name, tag)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	saved, _, err := store.GetRepositoryMetadata(r.Context(), s.db, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "repository_create", name, "submitted")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"name":     name,
		"tag":      tag,
		"metadata": saved,
		"job":      job,
	})
}

func (s *Server) adminCreateTag(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var input struct {
		Source string `json:"source"`
		Target string `json:"target"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	source := strings.TrimSpace(input.Source)
	target := strings.TrimSpace(input.Target)
	if source == "" || target == "" {
		writeError(w, http.StatusBadRequest, errors.New("source and target tags are required"))
		return
	}
	if err := validateTag(source); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := validateTag(target); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if source == target {
		writeError(w, http.StatusBadRequest, errors.New("source and target tags must differ"))
		return
	}
	if err := s.reg.CopyTag(r.Context(), name, source, target); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.audit(r, "tag_create", name+":"+target, "success")
	tags, err := s.reg.ListTags(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"name": name, "tags": tags})
}

func (s *Server) adminDeleteTag(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if tag == "" {
		writeError(w, http.StatusBadRequest, errors.New("missing tag"))
		return
	}
	if err := validateTag(tag); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	digest, err := s.reg.DeleteManifest(r.Context(), name, tag)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.audit(r, "tag_delete", name+":"+tag, "success")
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "tag": tag, "digest": digest})
}

func (s *Server) adminUploadFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 200<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("missing file"))
		return
	}
	defer file.Close()

	originalName := filepath.Base(header.Filename)
	if originalName == "" || originalName == "." {
		writeError(w, http.StatusBadRequest, errors.New("invalid filename"))
		return
	}
	token, err := randomToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	internalName := token + strings.ToLower(filepath.Ext(originalName))
	dir := filepath.Join(s.uploadDir, filepath.FromSlash(name))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	path := filepath.Join(dir, internalName)
	target, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	size, copyErr := io.Copy(target, file)
	closeErr := target.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(path)
		if copyErr != nil {
			writeError(w, http.StatusInternalServerError, copyErr)
		} else {
			writeError(w, http.StatusInternalServerError, closeErr)
		}
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(originalName))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	item, err := store.InsertRepositoryFile(r.Context(), s.db, store.RepositoryFile{
		Repository:   name,
		Filename:     internalName,
		OriginalName: originalName,
		ContentType:  contentType,
		SizeBytes:    size,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		_ = os.Remove(path)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "file_upload", name+"/"+originalName, "success")
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) adminDeleteFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id, err := queryID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	item, err := store.DeleteRepositoryFile(r.Context(), s.db, name, id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, errors.New("file not found"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_ = os.Remove(filepath.Join(s.uploadDir, filepath.FromSlash(name), filepath.Base(item.Filename)))
	s.audit(r, "file_delete", name+"/"+item.OriginalName, "success")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": item.ID})
}

func (s *Server) publicRepositoryFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id, err := queryID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	item, err := store.GetRepositoryFile(r.Context(), s.db, name, id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, errors.New("file not found"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	path := filepath.Join(s.uploadDir, filepath.FromSlash(name), filepath.Base(item.Filename))
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, errors.New("file not found"))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": item.OriginalName})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", item.ContentType)
	w.Header().Set("Content-Disposition", disposition)
	http.ServeContent(w, r, item.OriginalName, stat.ModTime(), file)
}

func queryID(r *http.Request, key string) (int64, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
