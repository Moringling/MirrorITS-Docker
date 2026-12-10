package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"hub.itstudio.club/backend/internal/source"
	"hub.itstudio.club/backend/internal/store"
)

func fakeRegistry(t *testing.T, tag string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/_catalog":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"repositories":["library/nginx"]}`))
		case "/v2/library/nginx/tags/list":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "library/nginx", "tags": []string{tag}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestMultiSourceRepositoriesAreIsolated(t *testing.T) {
	dockerReg := fakeRegistry(t, "docker-tag")
	ghcrReg := fakeRegistry(t, "ghcr-tag")
	public := true
	set, err := source.NewSet([]*source.Source{
		{
			ID: "docker", Name: "Docker Hub", Host: "hub.test", Default: true,
			RemoteURL: "https://registry-1.docker.io", TTL: "168h",
			StorageRoot: t.TempDir(), Listen: "127.0.0.1:15001", AdminURL: dockerReg.URL, Public: &public,
		},
		{
			ID: "ghcr", Name: "GHCR", Host: "ghcr.hub.test",
			RemoteURL: "https://ghcr.io", TTL: "168h",
			StorageRoot: t.TempDir(), Listen: "127.0.0.1:15002", AdminURL: ghcrReg.URL, Public: &public,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(t.TempDir(), "mirror.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.MigrateDir(db, "../../../migrations"); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(set, db, t.TempDir())
	handler := srv.Handler()

	rec := call(handler, http.MethodGet, "/api/v1/repositories", nil, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []repositoryItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("want two repositories, got %+v", list.Items)
	}
	seen := map[string]string{}
	for _, item := range list.Items {
		seen[item.ID] = item.Host
	}
	if seen["docker~library/nginx"] != "hub.test" || seen["ghcr~library/nginx"] != "ghcr.hub.test" {
		t.Fatalf("unexpected sources: %+v", list.Items)
	}

	dockerDetail := call(handler, http.MethodGet, "/api/v1/repositories/library/nginx", nil, nil, "")
	if dockerDetail.Code != http.StatusOK || !strings.Contains(dockerDetail.Body.String(), "docker-tag") {
		t.Fatalf("legacy detail: %d %s", dockerDetail.Code, dockerDetail.Body.String())
	}
	ghcrDetail := call(handler, http.MethodGet, "/api/v1/repositories/ghcr~library/nginx", nil, nil, "")
	if ghcrDetail.Code != http.StatusOK || !strings.Contains(ghcrDetail.Body.String(), "ghcr-tag") {
		t.Fatalf("ghcr detail: %d %s", ghcrDetail.Code, ghcrDetail.Body.String())
	}
}
