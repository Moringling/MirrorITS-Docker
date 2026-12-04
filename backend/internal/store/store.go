package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf(
		"file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)",
		path,
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func Migrate(db *sql.DB, file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	for _, stmt := range strings.Split(string(b), ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" || strings.HasPrefix(stmt, "--") {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt, err)
		}
	}
	return nil
}

// MigrateDir applies every .sql file in lexical order. Migrations are expected
// to be idempotent because this runs on every startup.
func MigrateDir(db *sql.DB, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	for _, name := range files {
		if err := Migrate(db, filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("migrate %s: %w", name, err)
		}
	}
	return nil
}

type Announcement struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
	Pinned    bool   `json:"pinned"`
	Date      string `json:"date"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func ListPublishedAnnouncements(ctx context.Context, db *sql.DB) ([]Announcement, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, title, body, published, pinned,
		       COALESCE(published_at, created_at), created_at, updated_at
		FROM announcements
		WHERE published = 1
		ORDER BY pinned DESC, COALESCE(published_at, created_at) DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	announcements := make([]Announcement, 0)
	for rows.Next() {
		var item Announcement
		var published, pinned int
		if err := rows.Scan(
			&item.ID, &item.Title, &item.Body, &published, &pinned,
			&item.Date, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.Published = published != 0
		item.Pinned = pinned != 0
		announcements = append(announcements, item)
	}
	return announcements, rows.Err()
}

type Repository struct {
	ID        int64
	Name      string
	Upstream  string
	CreatedAt string
}

func DeleteRepository(ctx context.Context, db *sql.DB, name string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM repositories WHERE name = ?`, name); err != nil {
		return err
	}

	return tx.Commit()
}
