package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hub.itstudio.club/backend/internal/store"
)

type announcementInput struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
	Pinned    bool   `json:"pinned"`
	Date      string `json:"date"`
}

func (s *Server) adminAnnouncements(w http.ResponseWriter, r *http.Request) {
	items, err := store.ListAnnouncements(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcements": items, "total": len(items)})
}

func (s *Server) createAnnouncement(w http.ResponseWriter, r *http.Request) {
	input, err := decodeAnnouncementInput(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	item, err := store.CreateAnnouncement(r.Context(), s.db, store.Announcement{
		Title: input.Title, Body: input.Body, Published: input.Published,
		Pinned: input.Pinned, Date: input.Date,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "announcement_create", fmt.Sprintf("announcement/%d", item.ID), "success")
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) updateAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	input, err := decodeAnnouncementInput(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	item, err := store.UpdateAnnouncement(r.Context(), s.db, id, store.Announcement{
		Title: input.Title, Body: input.Body, Published: input.Published,
		Pinned: input.Pinned, Date: input.Date,
	})
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, errors.New("announcement not found"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "announcement_update", fmt.Sprintf("announcement/%d", item.ID), "success")
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = store.DeleteAnnouncement(r.Context(), s.db, id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, errors.New("announcement not found"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "announcement_delete", fmt.Sprintf("announcement/%d", id), "success")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func decodeAnnouncementInput(w http.ResponseWriter, r *http.Request) (announcementInput, error) {
	var input announcementInput
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		return input, errors.New("invalid request")
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	input.Date = strings.TrimSpace(input.Date)
	if input.Title == "" {
		return input, errors.New("title is required")
	}
	if input.Published && input.Body == "" {
		return input, errors.New("published announcements need a body")
	}
	if input.Date != "" {
		parsed, err := time.Parse(time.RFC3339, input.Date)
		if err != nil {
			return input, errors.New("date must be RFC3339")
		}
		input.Date = parsed.UTC().Format(time.RFC3339)
	}
	return input, nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
