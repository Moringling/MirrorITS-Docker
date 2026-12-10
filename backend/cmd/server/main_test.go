package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"hub.itstudio.club/backend/internal/client"
	"hub.itstudio.club/backend/internal/source"
)

func fakeUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	return addr
}

func imageUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	config := []byte("config-data")
	layer := []byte("layer-data")
	configDigest := sha256.Sum256(config)
	layerDigest := sha256.Sum256(layer)
	configHex := "sha256:" + hex.EncodeToString(configDigest[:])
	layerHex := "sha256:" + hex.EncodeToString(layerDigest[:])
	manifest := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json",` +
		`"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":"` + configHex + `","size":` + strconv.Itoa(len(config)) + `},` +
		`"layers":[{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":"` + layerHex + `","size":` + strconv.Itoa(len(layer)) + `}]}`)
	manifestDigest := sha256.Sum256(manifest)
	manifestHeader := "sha256:" + hex.EncodeToString(manifestDigest[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v2/":
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/v2/library/nginx/manifests/latest":
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			w.Header().Set("Docker-Content-Digest", manifestHeader)
			w.Header().Set("Content-Length", strconv.Itoa(len(manifest)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(manifest)
			}
		case r.URL.Path == "/v2/library/nginx/blobs/"+configHex:
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Docker-Content-Digest", configHex)
			w.Header().Set("Content-Length", strconv.Itoa(len(config)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(config)
			}
		case r.URL.Path == "/v2/library/nginx/blobs/"+layerHex:
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Docker-Content-Digest", layerHex)
			w.Header().Set("Content-Length", strconv.Itoa(len(layer)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(layer)
			}
		case r.URL.Path == "/v2/library/nginx/tags/list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"name":"library/nginx","tags":["latest"]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCacheImageThroughSourceProxy(t *testing.T) {
	upstream := imageUpstream(t)
	public := true
	set, err := source.NewSet([]*source.Source{{
		ID: "docker", Name: "Docker Hub", Host: "hub.test", Default: true,
		RemoteURL: upstream.URL, TTL: "168h",
		StorageRoot: filepath.Join(t.TempDir(), "docker"),
		Listen:      freeAddress(t), AdminURL: upstream.URL, Public: &public,
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	registries := startRegistries(ctx, set)
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		registries.shutdown(shutdown)
	}()
	item := set.Sources[0]
	waitForRegistry(t, item.Listen)

	registry := client.NewRegistryClient("http://" + item.Listen)
	if err := registry.CacheImage(context.Background(), "library/nginx", "latest", nil); err != nil {
		t.Fatal(err)
	}
	repos, err := registry.ListRepositories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0] != "library/nginx" {
		t.Fatalf("unexpected catalog: %v", repos)
	}
	tags, err := registry.ListTags(context.Background(), "library/nginx")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "latest" {
		t.Fatalf("unexpected tags: %v", tags)
	}
}

func waitForRegistry(t *testing.T, listen string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err := http.Get("http://" + listen + "/v2/")
		if err == nil && response.StatusCode == http.StatusOK {
			_ = response.Body.Close()
			return
		}
		if err == nil {
			_ = response.Body.Close()
		}
		if time.Now().After(deadline) {
			t.Fatalf("registry %s did not start: %v", listen, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStartMultipleRegistries(t *testing.T) {
	upstream := fakeUpstream(t)
	public := true
	set, err := source.NewSet([]*source.Source{
		{
			ID: "docker", Name: "Docker Hub", Host: "hub.test", Default: true,
			RemoteURL: upstream.URL, TTL: "168h",
			StorageRoot: filepath.Join(t.TempDir(), "docker"),
			Listen:      freeAddress(t), AdminURL: upstream.URL, Public: &public,
		},
		{
			ID: "ghcr", Name: "GHCR", Host: "ghcr.hub.test",
			RemoteURL: upstream.URL, TTL: "168h",
			StorageRoot: filepath.Join(t.TempDir(), "ghcr"),
			Listen:      freeAddress(t), AdminURL: upstream.URL, Public: &public,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	registries := startRegistries(ctx, set)
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		registries.shutdown(shutdown)
	}()

	for _, item := range set.Sources {
		waitForRegistry(t, item.Listen)
	}
}
