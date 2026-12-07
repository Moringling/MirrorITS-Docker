package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"hub.itstudio.club/backend/internal/store"
)

var pageSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func validatePageSlug(slug string) error {
	if !pageSlugPattern.MatchString(slug) {
		return errors.New("invalid page")
	}
	return nil
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if err := validatePageSlug(slug); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	page, err := store.GetSitePage(r.Context(), s.db, slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) updatePage(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if err := validatePageSlug(slug); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var input struct {
		Content string `json:"content"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	page, err := store.UpsertSitePage(r.Context(), s.db, slug, strings.TrimSpace(input.Content))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "page_update", slug, "success")
	writeJSON(w, http.StatusOK, page)
}
