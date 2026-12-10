package stats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"hub.itstudio.club/backend/internal/store"
)

func TestIngestFile(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "mirror.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.MigrateDir(db, "../../../migrations"); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "access.log")
	write := func(file *os.File, lines ...map[string]any) {
		t.Helper()
		for _, line := range lines {
			data, err := json.Marshal(line)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write(append(data, '\n')); err != nil {
				t.Fatal(err)
			}
		}
	}
	entry := func(method, uri string, status int) map[string]any {
		return map[string]any{
			"time":   "2026-12-05T10:00:00+00:00",
			"method": method,
			"uri":    uri,
			"status": status,
		}
	}

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	write(file,
		entry("GET", "/v2/library/nginx/manifests/latest", 200),
		entry("GET", "/v2/library/nginx/manifests/latest", 200),
		entry("HEAD", "/v2/library/nginx/manifests/latest", 200),
		entry("GET", "/v2/library/nginx/manifests/sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 200),
		entry("GET", "/v2/library/nginx/manifests/sha256-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 200),
		entry("GET", "/v2/library/nginx/manifests/1.25", 404),
		entry("GET", "/v2/bitnami/redis/manifests/7", 200),
		entry("GET", "/api/v1/repositories", 200),
	)
	if _, err := file.WriteString("not-json\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	result, err := IngestFile(t.Context(), db, path, func(string) string { return "docker" })
	if err != nil {
		t.Fatal(err)
	}
	if result.Requests != 4 {
		t.Fatalf("requests = %d, want 4 (%+v)", result.Requests, result)
	}
	items, err := store.AggregateImageRequestStats(t.Context(), db, "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("stats = %+v", items)
	}
	if items[0].Repository != "library/nginx" || items[0].Reference != "latest" || items[0].Count != 3 {
		t.Fatalf("unexpected nginx stats: %+v", items[0])
	}

	// Re-reading an unchanged file must not duplicate counts.
	result, err = IngestFile(t.Context(), db, path, func(string) string { return "docker" })
	if err != nil {
		t.Fatal(err)
	}
	if result.Requests != 0 {
		t.Fatalf("second ingest requests = %d, want 0", result.Requests)
	}

	// A partial final line is left until the newline arrives.
	file, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	partial := entry("GET", "/v2/library/nginx/manifests/stable", 200)
	data, _ := json.Marshal(partial)
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if _, err := IngestFile(t.Context(), db, path, func(string) string { return "docker" }); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	result, err = IngestFile(t.Context(), db, path, func(string) string { return "docker" })
	if err != nil {
		t.Fatal(err)
	}
	if result.Requests != 1 {
		t.Fatalf("after newline requests = %d, want 1", result.Requests)
	}

	// A rotated log: the unread tail of the old file and the new file are both
	// imported in the same run.
	old, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	write(old, entry("GET", "/v2/library/nginx/manifests/1.27", 200))
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	fresh, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	write(fresh, entry("GET", "/v2/bitnami/redis/manifests/7", 200))
	if err := fresh.Close(); err != nil {
		t.Fatal(err)
	}
	result, err = IngestFile(t.Context(), db, path, func(string) string { return "docker" })
	if err != nil {
		t.Fatal(err)
	}
	if result.Requests != 2 {
		t.Fatalf("rotation requests = %d, want 2", result.Requests)
	}

	totals, err := store.GetImageRequestStatsTotals(t.Context(), db, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if totals.Requests != 7 {
		t.Fatalf("total requests = %d, want 7", totals.Requests)
	}
}
