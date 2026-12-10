package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// ImageRequestCount is one aggregated (repository, reference, day) counter
// produced by the access-log ingester.
type ImageRequestCount struct {
	Repository      string
	Reference       string
	Date            string
	Count           int64
	LastRequestedAt string
}

// ImageRequestStat is the aggregated result returned to the admin UI.
type ImageRequestStat struct {
	// ID is the internal identity used for grouping.
	ID              string `json:"-"`
	Repository      string `json:"repository"`
	Source          string `json:"source"`
	Reference       string `json:"reference"`
	Count           int64  `json:"count"`
	LastRequestedAt string `json:"lastRequestedAt"`
}

type ImageRequestStatsTotals struct {
	Requests     int64
	Repositories int
	References   int
}

// AccessLogCursor remembers how far a log file has been processed.
type AccessLogCursor struct {
	Path   string
	Inode  int64
	Offset int64
}

func GetAccessLogCursor(ctx context.Context, db *sql.DB, path string) (AccessLogCursor, bool, error) {
	cursor := AccessLogCursor{Path: path}
	err := db.QueryRowContext(ctx, `
		SELECT inode, offset
		FROM access_log_state
		WHERE path = ?`, path).Scan(&cursor.Inode, &cursor.Offset)
	if err == sql.ErrNoRows {
		return cursor, false, nil
	}
	if err != nil {
		return AccessLogCursor{}, false, err
	}
	return cursor, true, nil
}

// RecordImageRequestStats atomically applies a batch of counters and moves the
// log cursor. Keeping both in one transaction prevents double counting when the
// process stops between reading the log and saving the results.
func RecordImageRequestStats(ctx context.Context, db *sql.DB, items []ImageRequestCount, cursor AccessLogCursor) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if len(items) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO image_request_stats (repository, reference, stat_date, request_count, last_requested_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(repository, reference, stat_date) DO UPDATE SET
				request_count = image_request_stats.request_count + excluded.request_count,
				last_requested_at = CASE
					WHEN excluded.last_requested_at > image_request_stats.last_requested_at
						THEN excluded.last_requested_at
					ELSE image_request_stats.last_requested_at
				END`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, item := range items {
			if _, err := stmt.ExecContext(ctx,
				item.Repository, item.Reference, item.Date, item.Count, item.LastRequestedAt); err != nil {
				return err
			}
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access_log_state (path, inode, offset, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			inode = excluded.inode,
			offset = excluded.offset,
			updated_at = excluded.updated_at`,
		cursor.Path, cursor.Inode, cursor.Offset, now); err != nil {
		return err
	}
	return tx.Commit()
}

func imageRequestFilter(since, search string) (string, []any) {
	where := " WHERE 1 = 1"
	args := make([]any, 0, 3)
	if since != "" {
		where += " AND stat_date >= ?"
		args = append(args, since)
	}
	if search != "" {
		like := "%" + search + "%"
		where += " AND (repository LIKE ? OR reference LIKE ?)"
		args = append(args, like, like)
	}
	return where, args
}

func AggregateImageRequestStats(ctx context.Context, db *sql.DB, since, search string, limit int) ([]ImageRequestStat, error) {
	where, args := imageRequestFilter(since, search)
	query := `
		SELECT repository, reference, SUM(request_count) AS request_count, MAX(last_requested_at)
		FROM image_request_stats` + where + `
		GROUP BY repository, reference
		ORDER BY request_count DESC, repository ASC, reference ASC`
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ImageRequestStat, 0)
	for rows.Next() {
		var item ImageRequestStat
		if err := rows.Scan(&item.ID, &item.Reference, &item.Count, &item.LastRequestedAt); err != nil {
			return nil, err
		}
		item.Repository = item.ID
		if source, repo, ok := strings.Cut(item.ID, "~"); ok {
			item.Source = source
			item.Repository = repo
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func GetImageRequestStatsTotals(ctx context.Context, db *sql.DB, since, search string) (ImageRequestStatsTotals, error) {
	where, args := imageRequestFilter(since, search)
	var totals ImageRequestStatsTotals
	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(request_count), 0),
		       COUNT(DISTINCT repository),
		       COUNT(DISTINCT reference)
		FROM image_request_stats`+where, args...).Scan(
		&totals.Requests, &totals.Repositories, &totals.References)
	return totals, err
}
