package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hub.itstudio.club/backend/internal/source"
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

// normalizeImageName turns user input into the upstream repository path for a
// specific source. Docker Hub official images such as "nginx" become
// "library/nginx"; other sources keep the path as entered.
func normalizeImageName(item *source.Source, raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	for _, prefix := range []string{"https://", "http://"} {
		name = strings.TrimPrefix(name, prefix)
	}
	prefixes := []string{item.Host + "/", item.ID + "/"}
	if item.ID == "docker" {
		prefixes = append(prefixes, "docker.io/", "index.docker.io/", "registry-1.docker.io/")
	}
	if parsed, err := url.Parse(item.RemoteURL); err == nil && parsed.Host != "" {
		prefixes = append(prefixes, parsed.Host+"/")
	}
	for _, prefix := range prefixes {
		prefix = strings.ToLower(prefix)
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimPrefix(name, prefix)
			break
		}
	}
	name = strings.Trim(name, "/")
	if name == "" {
		return "", errors.New("image name is required")
	}
	if item.ID == "docker" && !strings.Contains(name, "/") {
		name = "library/" + name
	}
	if len(name) > 255 || !imageNamePattern.MatchString(name) {
		return "", errors.New("invalid repository name")
	}
	return name, nil
}

func inferSourceID(raw string, sources *source.Set) string {
	name := strings.TrimSpace(strings.ToLower(raw))
	for _, prefix := range []string{"https://", "http://"} {
		name = strings.TrimPrefix(name, prefix)
	}
	first, _, found := strings.Cut(name, "/")
	if !found {
		return ""
	}
	host := first
	if value, _, err := net.SplitHostPort(first); err == nil {
		host = value
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if item := sources.ByID(first); item != nil {
		return item.ID
	}
	if item := sources.ByHost(host); item != nil {
		return item.ID
	}
	for _, item := range sources.Sources {
		if parsed, err := url.Parse(item.RemoteURL); err == nil && parsed.Host != "" {
			remoteHost := strings.TrimSuffix(strings.ToLower(parsed.Host), ".")
			if remoteHost == host {
				return item.ID
			}
		}
	}
	return ""
}

type repositorySummary struct {
	repositoryItem
	Metadata store.RepositoryMetadata `json:"metadata"`
}

type repositoryDetail struct {
	ID         string                   `json:"id"`
	Source     string                   `json:"source"`
	SourceName string                   `json:"sourceName"`
	Host       string                   `json:"host"`
	Name       string                   `json:"name"`
	PullName   string                   `json:"pullName"`
	Tags       []string                 `json:"tags"`
	Metadata   store.RepositoryMetadata `json:"metadata"`
	Files      []store.RepositoryFile   `json:"files"`
}

func defaultRepositoryMetadata(item *source.Source, repo string) store.RepositoryMetadata {
	return store.RepositoryMetadata{
		ID:       item.Key(repo),
		Name:     repo,
		Source:   item.ID,
		Category: "docker",
		Visible:  true,
	}
}

func (s *Server) adminListRepositories(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := contextWithSourceTimeout(r)
	defer cancel()
	items, sourceErrors, err := s.collectRepositories(ctx, false, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	metadata, err := store.ListRepositoryMetadata(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	summaries := make([]repositorySummary, 0, len(items))
	legacy := make([]repositorySummary, 0)
	for _, item := range items {
		meta, ok := metadata[item.ID]
		if !ok {
			meta = store.RepositoryMetadata{
				ID:       item.ID,
				Name:     item.Name,
				Source:   item.Source,
				Category: "docker",
				Visible:  true,
			}
		}
		meta.Readme = ""
		summary := repositorySummary{repositoryItem: item, Metadata: meta}
		summaries = append(summaries, summary)
		if item.Source == s.sources.Default.ID {
			legacy = append(legacy, summary)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        summaries,
		"repositories": legacy,
		"errors":       sourceErrors,
		"total":        len(summaries),
	})
}

func (s *Server) adminGetRepository(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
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
		writeError(w, http.StatusBadGateway, err)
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
	writeJSON(w, http.StatusOK, repositoryDetail{
		ID:         key,
		Source:     item.ID,
		SourceName: item.Name,
		Host:       item.Host,
		Name:       repo,
		PullName:   repo,
		Tags:       tags,
		Metadata:   metadata,
		Files:      files,
	})
}

func (s *Server) adminUpdateRepository(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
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
	metadata := store.RepositoryMetadata{
		ID:          key,
		Name:        repo,
		Source:      item.ID,
		Description: strings.TrimSpace(input.Description),
		Readme:      input.Readme,
		Category:    category,
		Website:     website,
		Visible:     input.Visible,
	}
	if err := store.UpsertRepositoryMetadata(r.Context(), s.db, metadata); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	saved, _, err := store.GetRepositoryMetadata(r.Context(), s.db, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "repository_update", key, "success")
	writeJSON(w, http.StatusOK, saved)
}

type createRepositoryInput struct {
	Source      string  `json:"source"`
	Name        string  `json:"name"`
	Tag         string  `json:"tag"`
	Description *string `json:"description"`
	Readme      *string `json:"readme"`
	Category    *string `json:"category"`
	Website     *string `json:"website"`
	Visible     *bool   `json:"visible"`
}

// createRepository adds an upstream image to the mirror. It stores the image
// metadata and asks the source's pull-through registry to cache the requested
// tag in the background.
func (s *Server) createRepository(w http.ResponseWriter, r *http.Request) {
	var input createRepositoryInput
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	rawName := strings.TrimSpace(input.Name)
	sourceID := input.Source
	if parsed, repo, err := s.sources.ParseKey(rawName); err == nil && strings.Contains(rawName, "~") {
		if sourceID == "" {
			sourceID = parsed.ID
		}
		rawName = repo
	}
	if sourceID == "" {
		sourceID = inferSourceID(rawName, s.sources)
	}
	item, err := s.sourceID(sourceID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	repo, err := normalizeImageName(item, rawName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	key := item.Key(repo)
	tag := strings.TrimSpace(input.Tag)
	if tag == "" {
		tag = "latest"
	}
	if err := validateTag(tag); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	itemMetadata, _, err := store.GetRepositoryMetadata(r.Context(), s.db, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if input.Description != nil {
		itemMetadata.Description = strings.TrimSpace(*input.Description)
	}
	if input.Readme != nil {
		itemMetadata.Readme = *input.Readme
	}
	if input.Category != nil {
		itemMetadata.Category, err = normalizeCategory(*input.Category)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if input.Website != nil {
		itemMetadata.Website, err = normalizeWebsite(*input.Website)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if input.Visible != nil {
		itemMetadata.Visible = *input.Visible
	}
	itemMetadata.ID = key
	itemMetadata.Name = repo
	itemMetadata.Source = item.ID
	if err := store.UpsertRepositoryMetadata(r.Context(), s.db, itemMetadata); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	job, err := s.enqueueCache(item, repo, tag)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	saved, _, err := store.GetRepositoryMetadata(r.Context(), s.db, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "repository_create", key, "submitted")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id":       key,
		"source":   item.ID,
		"name":     repo,
		"tag":      tag,
		"metadata": saved,
		"job":      job,
	})
}

func (s *Server) adminCreateTag(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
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
	sourceTag := strings.TrimSpace(input.Source)
	target := strings.TrimSpace(input.Target)
	if sourceTag == "" || target == "" {
		writeError(w, http.StatusBadRequest, errors.New("source and target tags are required"))
		return
	}
	if err := validateTag(sourceTag); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := validateTag(target); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if sourceTag == target {
		writeError(w, http.StatusBadRequest, errors.New("source and target tags must differ"))
		return
	}
	reg, _, err := s.client(item.ID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if err := reg.CopyTag(r.Context(), repo, sourceTag, target); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.audit(r, "tag_create", key+":"+target, "success")
	tags, err := reg.ListTags(r.Context(), repo)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": key, "source": item.ID, "name": repo, "tags": tags,
	})
}

func (s *Server) adminDeleteTag(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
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
	reg, _, err := s.client(item.ID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	digest, err := reg.DeleteManifest(r.Context(), repo, tag)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.audit(r, "tag_delete", key+":"+tag, "success")
	writeJSON(w, http.StatusOK, map[string]any{
		"id": key, "source": item.ID, "name": repo, "tag": tag, "digest": digest,
	})
}

func (s *Server) repositoryUploadDir(item *source.Source, repo string) string {
	if item != nil && s.sources.Default != nil && item.ID != s.sources.Default.ID {
		return filepath.Join(s.uploadDir, filepath.FromSlash(item.ID), filepath.FromSlash(repo))
	}
	return filepath.Join(s.uploadDir, filepath.FromSlash(repo))
}

func (s *Server) repositoryFilePath(item *source.Source, repo, filename string) string {
	return filepath.Join(s.repositoryUploadDir(item, repo), filepath.Base(filename))
}

func (s *Server) adminUploadFile(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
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
	dir := s.repositoryUploadDir(item, repo)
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
	metadata, err := store.InsertRepositoryFile(r.Context(), s.db, store.RepositoryFile{
		Repository:   key,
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
	s.audit(r, "file_upload", key+"/"+originalName, "success")
	writeJSON(w, http.StatusCreated, metadata)
}

func (s *Server) adminDeleteFile(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolveRepo(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id, err := queryID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	file, err := store.DeleteRepositoryFile(r.Context(), s.db, key, id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, errors.New("file not found"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	_ = os.Remove(s.repositoryFilePath(item, repo, file.Filename))
	s.audit(r, "file_delete", key+"/"+file.OriginalName, "success")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": file.ID})
}

func (s *Server) publicRepositoryFile(w http.ResponseWriter, r *http.Request) {
	item, repo, key, err := s.resolvePublicRepo(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id, err := queryID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	file, err := store.GetRepositoryFile(r.Context(), s.db, key, id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, errors.New("file not found"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	path := s.repositoryFilePath(item, repo, file.Filename)
	target, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, errors.New("file not found"))
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer target.Close()
	stat, err := target.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": file.OriginalName})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", disposition)
	http.ServeContent(w, r, file.OriginalName, stat.ModTime(), target)
}

func queryID(r *http.Request, key string) (int64, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
