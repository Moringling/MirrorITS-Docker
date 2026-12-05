package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestCacheImageFetchesManifestAndBlobs(t *testing.T) {
	var mu sync.Mutex
	blobs := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v2/library/nginx/manifests/latest":
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = io.WriteString(w, `{
				"schemaVersion": 2,
				"config": {"digest": "sha256:config", "size": 4},
				"layers": [
					{"digest": "sha256:layer1", "size": 3},
					{"digest": "sha256:layer2", "size": 5}
				]
			}`)
		case strings.HasPrefix(r.URL.Path, "/v2/library/nginx/blobs/"):
			digest := strings.TrimPrefix(r.URL.Path, "/v2/library/nginx/blobs/")
			mu.Lock()
			blobs[digest] = true
			mu.Unlock()
			_, _ = io.WriteString(w, "data")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	registry := NewRegistryClient(server.URL)
	var done, total int64
	if err := registry.CacheImage(context.Background(), "library/nginx", "latest", func(d, t int64, _ string) {
		done, total = d, t
	}); err != nil {
		t.Fatal(err)
	}
	if total != 12 || done != 12 {
		t.Fatalf("unexpected progress: done=%d total=%d", done, total)
	}
	for _, digest := range []string{"sha256:config", "sha256:layer1", "sha256:layer2"} {
		if !blobs[digest] {
			t.Fatalf("blob %s was not fetched", digest)
		}
	}
}

func TestCopyTagPutsManifest(t *testing.T) {
	manifest := `{"schemaVersion":2,"config":{"digest":"sha256:config","size":1},"layers":[]}`
	var gotBody, gotType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/library/nginx/manifests/latest":
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = io.WriteString(w, manifest)
		case r.Method == http.MethodPut && r.URL.Path == "/v2/library/nginx/manifests/stable":
			body, _ := io.ReadAll(r.Body)
			gotBody = string(body)
			gotType = r.Header.Get("Content-Type")
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	registry := NewRegistryClient(server.URL)
	if err := registry.CopyTag(context.Background(), "library/nginx", "latest", "stable"); err != nil {
		t.Fatal(err)
	}
	if gotBody != manifest {
		t.Fatalf("manifest body mismatch: %s", gotBody)
	}
	if gotType != "application/vnd.oci.image.manifest.v1+json" {
		t.Fatalf("content type mismatch: %s", gotType)
	}
}

func TestManifestJSONShape(t *testing.T) {
	var manifest struct {
		Config manifestDescriptor `json:"config"`
	}
	if err := json.Unmarshal([]byte(`{"config":{"digest":"sha256:x","size":1}}`), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Config.Digest != "sha256:x" || manifest.Config.Size != 1 {
		t.Fatalf("unexpected descriptor: %+v", manifest.Config)
	}
}
