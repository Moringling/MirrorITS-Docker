package store

import (
	"context"
	"database/sql"
	"time"
)

type AuditEntry struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Action   string `json:"action"`
	Target   string `json:"target"`
	Result   string `json:"result"`
	Created  int64  `json:"created"`
}

func InsertAudit(ctx context.Context, db *sql.DB, username, action, target, result string) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO audit (username, action, target, result, created)
		VALUES (?, ?, ?, ?, ?)`,
		username, action, target, result, time.Now().UnixMilli())
	return err
}

type AuditPage struct {
	Items      []AuditEntry `json:"items"`
	Page       int          `json:"page"`
	PageSize   int          `json:"pageSize"`
	Total      int          `json:"total"`
	TotalPages int          `json:"totalPages"`
}

func ListAudit(ctx context.Context, db *sql.DB, page, pageSize int) (AuditPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	result := AuditPage{Items: make([]AuditEntry, 0), Page: page, PageSize: pageSize, TotalPages: 1}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit`).Scan(&result.Total); err != nil {
		return result, err
	}
	result.TotalPages = max(1, (result.Total+pageSize-1)/pageSize)
	if page > result.TotalPages {
		page = result.TotalPages
		result.Page = page
	}
	offset := (page - 1) * pageSize
	rows, err := db.QueryContext(ctx, `
		SELECT id, username, action, target, result, created
		FROM audit
		ORDER BY id DESC
		LIMIT ? OFFSET ?`, pageSize, offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item AuditEntry
		if err := rows.Scan(&item.ID, &item.Username, &item.Action, &item.Target, &item.Result, &item.Created); err != nil {
			return result, err
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}
