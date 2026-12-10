package admin

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"hub.itstudio.club/backend/internal/store"
)

func TestAdminStats(t *testing.T) {
	srv, handler := testServer(t)
	_, cookie := loginForTest(t, handler)

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	items := []store.ImageRequestCount{
		{Repository: "docker~library/nginx", Reference: "latest", Date: today, Count: 3, LastRequestedAt: now.Format(time.RFC3339)},
		{Repository: "docker~library/nginx", Reference: "stable", Date: yesterday, Count: 2, LastRequestedAt: now.Add(-time.Hour).Format(time.RFC3339)},
	}
	if err := store.RecordImageRequestStats(t.Context(), srv.db, items, store.AccessLogCursor{
		Path: "test.log", Inode: 1, Offset: 1,
	}); err != nil {
		t.Fatal(err)
	}

	rec := call(handler, http.MethodGet, "/api/v1/admin/stats?days=7&q=nginx", nil, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Stats        []store.ImageRequestStat `json:"stats"`
		Total        int                      `json:"total"`
		Requests     int64                    `json:"requests"`
		Repositories int                      `json:"repositories"`
		References   int                      `json:"references"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 2 || body.Requests != 5 || body.Repositories != 1 || body.References != 2 {
		t.Fatalf("unexpected stats response: %+v", body)
	}
	if body.Stats[0].Repository != "library/nginx" {
		t.Fatalf("unexpected stats rows: %+v", body.Stats)
	}

	invalid := call(handler, http.MethodGet, "/api/v1/admin/stats?days=bad", nil, cookie, "")
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid days should be rejected: %d %s", invalid.Code, invalid.Body.String())
	}
}
