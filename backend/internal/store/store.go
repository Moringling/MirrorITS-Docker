package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	return listAnnouncements(ctx, db, `
		SELECT id, title, body, published, pinned,
		       COALESCE(published_at, created_at), created_at, updated_at
		FROM announcements
		WHERE published = 1
		ORDER BY pinned DESC, COALESCE(published_at, created_at) DESC, id DESC`)
}

func ListAnnouncements(ctx context.Context, db *sql.DB) ([]Announcement, error) {
	return listAnnouncements(ctx, db, `
		SELECT id, title, body, published, pinned,
		       COALESCE(published_at, ''), created_at, updated_at
		FROM announcements
		ORDER BY pinned DESC, COALESCE(published_at, created_at) DESC, id DESC`)
}

func listAnnouncements(ctx context.Context, db *sql.DB, query string) ([]Announcement, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	announcements := make([]Announcement, 0)
	for rows.Next() {
		item, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		announcements = append(announcements, item)
	}
	return announcements, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAnnouncement(row rowScanner) (Announcement, error) {
	var item Announcement
	var published, pinned int
	if err := row.Scan(
		&item.ID, &item.Title, &item.Body, &published, &pinned,
		&item.Date, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return item, err
	}
	item.Published = published != 0
	item.Pinned = pinned != 0
	return item, nil
}

func GetAnnouncement(ctx context.Context, db *sql.DB, id int64) (Announcement, error) {
	return scanAnnouncement(db.QueryRowContext(ctx, `
		SELECT id, title, body, published, pinned,
		       COALESCE(published_at, ''), created_at, updated_at
		FROM announcements
		WHERE id = ?`, id))
}

func CreateAnnouncement(ctx context.Context, db *sql.DB, item Announcement) (Announcement, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	date := announcementDate(item.Date, item.Published, now)
	result, err := db.ExecContext(ctx, `
		INSERT INTO announcements (title, body, published, pinned, published_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		item.Title, item.Body, boolInt(item.Published), boolInt(item.Pinned), nullableString(date), now, now)
	if err != nil {
		return Announcement{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Announcement{}, err
	}
	return GetAnnouncement(ctx, db, id)
}

func UpdateAnnouncement(ctx context.Context, db *sql.DB, id int64, item Announcement) (Announcement, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	date := announcementDate(item.Date, item.Published, now)
	result, err := db.ExecContext(ctx, `
		UPDATE announcements
		SET title = ?, body = ?, published = ?, pinned = ?, published_at = ?, updated_at = ?
		WHERE id = ?`,
		item.Title, item.Body, boolInt(item.Published), boolInt(item.Pinned), nullableString(date), now, id)
	if err != nil {
		return Announcement{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Announcement{}, err
	}
	if affected == 0 {
		return Announcement{}, sql.ErrNoRows
	}
	return GetAnnouncement(ctx, db, id)
}

func DeleteAnnouncement(ctx context.Context, db *sql.DB, id int64) error {
	result, err := db.ExecContext(ctx, `DELETE FROM announcements WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func announcementDate(value string, published bool, fallback string) string {
	if value != "" {
		return value
	}
	if published {
		return fallback
	}
	return ""
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

type RepositoryMetadata struct {
	// ID is the internal identity: "<source>~<repository>".
	ID          string `json:"id"`
	Name        string `json:"name"`
	Source      string `json:"source"`
	Description string `json:"description"`
	Readme      string `json:"readme"`
	Category    string `json:"category"`
	Website     string `json:"website"`
	Visible     bool   `json:"visible"`
	UpdatedAt   string `json:"updatedAt"`
}

func metadataFromKey(id string) RepositoryMetadata {
	item := RepositoryMetadata{ID: id, Name: id, Category: "docker", Visible: true}
	if source, repo, ok := strings.Cut(id, "~"); ok {
		item.Source = source
		item.Name = repo
	}
	return item
}

func ListRepositoryMetadata(ctx context.Context, db *sql.DB) (map[string]RepositoryMetadata, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name, description, readme, category, website, visible, updated_at
		FROM repository_metadata`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make(map[string]RepositoryMetadata)
	for rows.Next() {
		item, err := scanRepositoryMetadata(rows)
		if err != nil {
			return nil, err
		}
		items[item.ID] = item
	}
	return items, rows.Err()
}

func GetRepositoryMetadata(ctx context.Context, db *sql.DB, id string) (RepositoryMetadata, bool, error) {
	item, err := scanRepositoryMetadata(db.QueryRowContext(ctx, `
		SELECT name, description, readme, category, website, visible, updated_at
		FROM repository_metadata
		WHERE name = ?`, id))
	if err == sql.ErrNoRows {
		return metadataFromKey(id), false, nil
	}
	if err != nil {
		return RepositoryMetadata{}, false, err
	}
	return item, true, nil
}

func scanRepositoryMetadata(row rowScanner) (RepositoryMetadata, error) {
	var item RepositoryMetadata
	var visible int
	if err := row.Scan(&item.ID, &item.Description, &item.Readme, &item.Category, &item.Website, &visible, &item.UpdatedAt); err != nil {
		return item, err
	}
	parsed := metadataFromKey(item.ID)
	item.Name = parsed.Name
	item.Source = parsed.Source
	item.Visible = visible != 0
	return item, nil
}

func UpsertRepositoryMetadata(ctx context.Context, db *sql.DB, item RepositoryMetadata) error {
	if item.ID == "" {
		if item.Source != "" {
			item.ID = item.Source + "~" + item.Name
		} else {
			item.ID = item.Name
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.ExecContext(ctx, `
		INSERT INTO repository_metadata (name, description, readme, category, website, visible, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			description = excluded.description,
			readme = excluded.readme,
			category = excluded.category,
			website = excluded.website,
			visible = excluded.visible,
			updated_at = excluded.updated_at`,
		item.ID, item.Description, item.Readme, item.Category, item.Website, boolInt(item.Visible), now, now)
	return err
}

func DeleteRepositoryMetadata(ctx context.Context, db *sql.DB, id string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM repository_metadata WHERE name = ?`, id)
	return err
}

type RepositoryFile struct {
	ID           int64  `json:"id"`
	Repository   string `json:"repository"`
	Filename     string `json:"filename"`
	OriginalName string `json:"originalName"`
	ContentType  string `json:"contentType"`
	SizeBytes    int64  `json:"sizeBytes"`
	CreatedAt    string `json:"createdAt"`
}

func ListRepositoryFiles(ctx context.Context, db *sql.DB, name string) ([]RepositoryFile, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, repository, filename, original_name, content_type, size_bytes, created_at
		FROM repository_files
		WHERE repository = ?
		ORDER BY id DESC`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]RepositoryFile, 0)
	for rows.Next() {
		item, err := scanRepositoryFile(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func CountRepositoryFiles(ctx context.Context, db *sql.DB) (map[string]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT repository, COUNT(*) FROM repository_files GROUP BY repository`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			return nil, err
		}
		counts[name] = count
	}
	return counts, rows.Err()
}

func GetRepositoryFile(ctx context.Context, db *sql.DB, name string, id int64) (RepositoryFile, error) {
	return scanRepositoryFile(db.QueryRowContext(ctx, `
		SELECT id, repository, filename, original_name, content_type, size_bytes, created_at
		FROM repository_files
		WHERE repository = ? AND id = ?`, name, id))
}

func InsertRepositoryFile(ctx context.Context, db *sql.DB, item RepositoryFile) (RepositoryFile, error) {
	result, err := db.ExecContext(ctx, `
		INSERT INTO repository_files (repository, filename, original_name, content_type, size_bytes, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		item.Repository, item.Filename, item.OriginalName, item.ContentType, item.SizeBytes, item.CreatedAt)
	if err != nil {
		return RepositoryFile{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return RepositoryFile{}, err
	}
	return GetRepositoryFile(ctx, db, item.Repository, id)
}

func DeleteRepositoryFile(ctx context.Context, db *sql.DB, name string, id int64) (RepositoryFile, error) {
	item, err := GetRepositoryFile(ctx, db, name, id)
	if err != nil {
		return RepositoryFile{}, err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM repository_files WHERE repository = ? AND id = ?`, name, id); err != nil {
		return RepositoryFile{}, err
	}
	return item, nil
}

func DeleteRepositoryFiles(ctx context.Context, db *sql.DB, name string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM repository_files WHERE repository = ?`, name)
	return err
}

func scanRepositoryFile(row rowScanner) (RepositoryFile, error) {
	var item RepositoryFile
	err := row.Scan(&item.ID, &item.Repository, &item.Filename, &item.OriginalName, &item.ContentType, &item.SizeBytes, &item.CreatedAt)
	return item, err
}

type User struct {
	ID           int64
	Username     string
	PasswordHash string
}

func GetUserByUsername(ctx context.Context, db *sql.DB, username string) (User, error) {
	var user User
	err := db.QueryRowContext(ctx, `
		SELECT id, username, password_hash
		FROM users
		WHERE username = ?`, username).Scan(&user.ID, &user.Username, &user.PasswordHash)
	return user, err
}

func UpsertUser(ctx context.Context, db *sql.DB, username, passwordHash string) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO users (username, password_hash)
		VALUES (?, ?)
		ON CONFLICT(username) DO UPDATE SET password_hash = excluded.password_hash`,
		username, passwordHash)
	return err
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
