package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAuditPagination(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "mirror.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := MigrateDir(db, "../../../migrations"); err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 25; index++ {
		if err := InsertAudit(context.Background(), db, "admin", "test", "target", "success"); err != nil {
			t.Fatal(err)
		}
	}

	first, err := ListAudit(context.Background(), db, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 25 || first.TotalPages != 3 || len(first.Items) != 10 {
		t.Fatalf("unexpected first page: %+v", first)
	}
	if first.Items[0].ID != 25 || first.Items[9].ID != 16 {
		t.Fatalf("audit order is incorrect: %+v", first.Items)
	}
	last, err := ListAudit(context.Background(), db, 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(last.Items) != 5 || last.Items[4].ID != 1 {
		t.Fatalf("unexpected last page: %+v", last)
	}
	clamped, err := ListAudit(context.Background(), db, 999, 10)
	if err != nil {
		t.Fatal(err)
	}
	if clamped.Page != 3 || len(clamped.Items) != 5 {
		t.Fatalf("out-of-range page was not clamped: %+v", clamped)
	}
}
