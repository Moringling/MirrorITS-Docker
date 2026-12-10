package stats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"hub.itstudio.club/backend/internal/store"
)

func TestIngestSeparatesSourcesByHost(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "mirror.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.MigrateDir(db, "../../../migrations"); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "access.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"hub.test", "ghcr.hub.test"} {
		line, _ := json.Marshal(map[string]any{
			"time":   "2026-12-05T10:00:00+00:00",
			"host":   host,
			"method": "GET",
			"uri":    "/v2/library/nginx/manifests/latest",
			"status": 200,
		})
		if _, err := file.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	resolve := func(host string) string {
		switch host {
		case "ghcr.hub.test":
			return "ghcr"
		default:
			return "docker"
		}
	}
	result, err := IngestFile(t.Context(), db, path, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if result.Requests != 2 {
		t.Fatalf("requests = %d", result.Requests)
	}
	items, err := store.AggregateImageRequestStats(t.Context(), db, "", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("want two sources, got %+v", items)
	}
	sources := map[string]bool{}
	for _, item := range items {
		sources[item.Source] = true
		if item.Repository != "library/nginx" {
			t.Fatalf("unexpected display repository: %+v", item)
		}
	}
	if !sources["docker"] || !sources["ghcr"] {
		t.Fatalf("sources not separated: %+v", items)
	}
}
