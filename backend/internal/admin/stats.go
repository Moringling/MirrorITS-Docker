package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hub.itstudio.club/backend/internal/store"
)

const statsRowLimit = 2000

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request) {
	days := 7
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 3650 {
			writeError(w, http.StatusBadRequest, errors.New("days must be an integer between 0 and 3650"))
			return
		}
		days = value
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(search) > 200 {
		search = search[:200]
	}

	now := time.Now().UTC()
	since := ""
	if days > 0 {
		since = now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	}
	items, err := store.AggregateImageRequestStats(r.Context(), s.db, since, search, statsRowLimit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	totals, err := store.GetImageRequestStatsTotals(r.Context(), s.db, since, search)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":        items,
		"total":        len(items),
		"requests":     totals.Requests,
		"repositories": totals.Repositories,
		"references":   totals.References,
		"from":         since,
		"to":           now.Format("2006-01-02"),
		"truncated":    len(items) >= statsRowLimit,
	})
}
