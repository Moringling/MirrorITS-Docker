package admin

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"

	"hub.itstudio.club/backend/internal/store"
)

const auditPageSize = 20

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request) {
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			writeError(w, http.StatusBadRequest, errors.New("page must be a positive integer"))
			return
		}
		page = value
	}
	result, err := store.ListAudit(r.Context(), s.db, page, auditPageSize)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) audit(r *http.Request, action, target, result string) {
	session, _ := currentSession(r.Context())
	s.auditAs(session.Username, action, target, result)
}

func (s *Server) auditAs(username, action, target, result string) {
	if username == "" {
		username = "unknown"
	}
	if err := store.InsertAudit(context.Background(), s.db, username, action, target, result); err != nil {
		log.Printf("audit write failed: %v", err)
	}
}
