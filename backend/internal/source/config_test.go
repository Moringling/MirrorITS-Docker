package source

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadSources(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.yml")
	data := `
version: 1
sources:
  - id: docker
    name: Docker Hub
    host: hub.test
    default: true
    remoteurl: https://registry-1.docker.io
    ttl: 12h
    storage_root: /tmp/docker
    listen: 127.0.0.1:5001
  - id: ghcr
    name: GHCR
    host: ghcr.hub.test
    remoteurl: https://ghcr.io
    username: $TEST_GHCR_USER
    storage_root: /tmp/ghcr
    listen: 127.0.0.1:5002
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_GHCR_USER", "robot")
	set, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if set.Default == nil || set.Default.ID != "docker" {
		t.Fatalf("unexpected default: %+v", set.Default)
	}
	ghcr := set.ByID("ghcr")
	if ghcr == nil || ghcr.Username != "robot" {
		t.Fatalf("unexpected ghcr: %+v", ghcr)
	}
	if set.ByHost("GHCR.HUB.TEST:443") != ghcr {
		t.Fatalf("host lookup failed")
	}
	if ghcr.TTLDuration() != 168*time.Hour {
		t.Fatalf("default ttl = %s", ghcr.TTLDuration())
	}
	if ghcr.InternalURL() != "http://127.0.0.1:5002" {
		t.Fatalf("internal url = %q", ghcr.InternalURL())
	}

	item, repo, err := set.ParseKey("ghcr~owner/image")
	if err != nil || item != ghcr || repo != "owner/image" {
		t.Fatalf("parse key: %v %v %q", err, item, repo)
	}
	item, repo, err = set.ParseKey("library/nginx")
	if err != nil || item != set.Default || repo != "library/nginx" {
		t.Fatalf("legacy key: %v %v %q", err, item, repo)
	}
	if _, _, err := set.ParseKey("missing~owner/image"); err == nil {
		t.Fatal("unknown source should fail")
	}
}

func TestExampleConfigIsValid(t *testing.T) {
	set, err := Load("../../sources.example.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Sources) != 5 || set.Default == nil || set.Default.ID != "docker" {
		t.Fatalf("unexpected example config: %+v", set.Sources)
	}
}

func TestNewSetRejectsDuplicateHost(t *testing.T) {
	_, err := NewSet([]*Source{
		{ID: "a", Host: "same.test", RemoteURL: "https://a", StorageRoot: "/tmp/a", Listen: "127.0.0.1:1"},
		{ID: "b", Host: "same.test", RemoteURL: "https://b", StorageRoot: "/tmp/b", Listen: "127.0.0.1:2"},
	})
	if err == nil {
		t.Fatal("duplicate host should fail")
	}
}
