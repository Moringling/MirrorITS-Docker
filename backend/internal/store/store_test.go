package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestListPublishedAnnouncements(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "mirror.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := MigrateDir(db, "../../../migrations"); err != nil {
		t.Fatal(err)
	}

	insert := `INSERT INTO announcements (title, body, published, pinned, published_at)
		VALUES (?, ?, ?, ?, ?)`
	for _, row := range []struct {
		title     string
		body      string
		published int
		pinned    int
		date      any
	}{
		{"older", "older body", 1, 0, "2026-11-01T00:00:00Z"},
		{"newer", "newer body", 1, 0, "2026-12-01T00:00:00Z"},
		{"pinned", "pinned body", 1, 1, "2025-01-01T00:00:00Z"},
		{"draft", "draft body", 0, 1, "2027-01-01T00:00:00Z"},
		{"fallback", "fallback body", 1, 0, nil},
	} {
		if _, err := db.Exec(insert, row.title, row.body, row.published, row.pinned, row.date); err != nil {
			t.Fatal(err)
		}
	}

	items, err := ListPublishedAnnouncements(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Fatalf("want 4 published announcements, got %d", len(items))
	}
	if items[0].Title != "pinned" {
		t.Fatalf("pinned announcement should be first, got %q", items[0].Title)
	}
	if items[1].Title != "fallback" || items[2].Title != "newer" {
		t.Fatalf("announcements should be ordered by publication time: %q, %q", items[1].Title, items[2].Title)
	}
	if items[1].Date == "" {
		t.Fatal("missing publication date should fall back to created_at")
	}
	for _, item := range items {
		if item.Title == "draft" {
			t.Fatal("draft must not be returned")
		}
	}
}
