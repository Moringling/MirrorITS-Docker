package admin

import (
	"encoding/json"
	"net/http"
	"testing"

	"hub.itstudio.club/backend/internal/source"
	"hub.itstudio.club/backend/internal/store"
)

func loginForTest(t *testing.T, handler http.Handler) (SessionInfo, *http.Cookie) {
	t.Helper()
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
	return session, login.Result().Cookies()[0]
}

func TestNormalizeImageName(t *testing.T) {
	sources := testSources(t)
	docker := sources.ByID("docker")
	valid := map[string]string{
		"nginx":                    "library/nginx",
		"docker.io/library/nginx":  "library/nginx",
		"index.docker.io/nginx":    "library/nginx",
		"https://docker.io/nginx/": "library/nginx",
		"bitnami/nginx":            "bitnami/nginx",
		"my__org/my_image":         "my__org/my_image",
	}
	for input, want := range valid {
		got, err := normalizeImageName(docker, input)
		if err != nil {
			t.Fatalf("normalize %q: %v", input, err)
		}
		if got != want {
			t.Fatalf("normalize %q = %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{"", "nginx:latest", "../nginx", "bad//name", "UPPER CASE"} {
		if _, err := normalizeImageName(docker, input); err == nil {
			t.Fatalf("normalize %q should fail", input)
		}
	}
}

func TestNormalizeNonDockerSource(t *testing.T) {
	public := true
	set, err := source.NewSet([]*source.Source{
		{ID: "docker", Host: "hub.test", Default: true, RemoteURL: "https://registry-1.docker.io", TTL: "168h", StorageRoot: "/tmp/docker", Listen: "127.0.0.1:1", Public: &public},
		{ID: "ghcr", Host: "ghcr.hub.test", RemoteURL: "https://ghcr.io", TTL: "168h", StorageRoot: "/tmp/ghcr", Listen: "127.0.0.1:2", Public: &public},
	})
	if err != nil {
		t.Fatal(err)
	}
	ghcr := set.ByID("ghcr")
	for input, want := range map[string]string{
		"ghcr.io/owner/image":         "owner/image",
		"https://ghcr.io/owner/image": "owner/image",
		"ghcr/owner/image":            "owner/image",
		"owner/image":                 "owner/image",
	} {
		got, err := normalizeImageName(ghcr, input)
		if err != nil || got != want {
			t.Fatalf("normalize %q = %q (%v), want %q", input, got, err, want)
		}
	}
}

func TestCreateRepository(t *testing.T) {
	srv, handler := testServer(t)
	session, cookie := loginForTest(t, handler)

	rec := call(handler, http.MethodPost, "/api/v1/admin/repositories", map[string]any{
		"name":        "nginx",
		"tag":         "latest",
		"description": "fast web server",
		"category":    "docker",
		"website":     "https://nginx.org/",
		"visible":     true,
	}, cookie, session.CSRF)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create repository: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		ID       string                   `json:"id"`
		Source   string                   `json:"source"`
		Name     string                   `json:"name"`
		Tag      string                   `json:"tag"`
		Metadata store.RepositoryMetadata `json:"metadata"`
		Job      CacheJob                 `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ID != "docker~library/nginx" || body.Source != "docker" || body.Name != "library/nginx" || body.Tag != "latest" {
		t.Fatalf("unexpected repository: %+v", body)
	}
	if body.Metadata.Description != "fast web server" || body.Metadata.Category != "docker" || !body.Metadata.Visible {
		t.Fatalf("unexpected metadata: %+v", body.Metadata)
	}
	if body.Job.ID == "" || body.Job.Source != "docker" || body.Job.Name != "library/nginx" || body.Job.Reference != "latest" {
		t.Fatalf("unexpected cache job: %+v", body.Job)
	}

	saved, ok, err := store.GetRepositoryMetadata(t.Context(), srv.db, "docker~library/nginx")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || saved.Description != "fast web server" {
		t.Fatalf("metadata was not saved: %+v (ok=%v)", saved, ok)
	}

	invalid := call(handler, http.MethodPost, "/api/v1/admin/repositories", map[string]any{
		"name": "../nginx", "tag": "latest",
	}, cookie, session.CSRF)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid repository name should be rejected: %d %s", invalid.Code, invalid.Body.String())
	}
}
