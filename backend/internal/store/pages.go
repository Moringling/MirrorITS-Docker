package store

import (
	"context"
	"database/sql"
	"time"
)

type SitePage struct {
	Slug      string `json:"slug"`
	Content   string `json:"content"`
	UpdatedAt string `json:"updatedAt"`
}

func GetSitePage(ctx context.Context, db *sql.DB, slug string) (SitePage, error) {
	var page SitePage
	err := db.QueryRowContext(ctx, `
		SELECT slug, content, updated_at
		FROM site_pages
		WHERE slug = ?`, slug).Scan(&page.Slug, &page.Content, &page.UpdatedAt)
	if err == sql.ErrNoRows {
		return SitePage{Slug: slug}, nil
	}
	return page, err
}

func UpsertSitePage(ctx context.Context, db *sql.DB, slug, content string) (SitePage, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.ExecContext(ctx, `
		INSERT INTO site_pages (slug, content, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(slug) DO UPDATE SET
			content = excluded.content,
			updated_at = excluded.updated_at`,
		slug, content, now)
	if err != nil {
		return SitePage{}, err
	}
	return GetSitePage(ctx, db, slug)
}
