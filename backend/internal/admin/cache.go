package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type CacheJob struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Reference  string `json:"reference"`
	State      string `json:"state"`
	Message    string `json:"message"`
	Error      string `json:"error"`
	DoneBytes  int64  `json:"doneBytes"`
	TotalBytes int64  `json:"totalBytes"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
}

func (s *Server) startCache(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := validateRepoName(name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var input struct {
		Tag string `json:"tag"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	_ = json.NewDecoder(r.Body).Decode(&input)
	tag := strings.TrimSpace(input.Tag)
	if tag == "" {
		tag = "latest"
	}
	if err := validateTag(tag); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	job, err := s.enqueueCache(name, tag)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "cache_start", name+":"+tag, "submitted")
	writeJSON(w, http.StatusAccepted, job)
}

// enqueueCache registers a cache job and starts fetching the image in the
// background. It is shared by the cache endpoint and the "add image" endpoint.
func (s *Server) enqueueCache(name, tag string) (CacheJob, error) {
	id, err := randomToken()
	if err != nil {
		return CacheJob{}, err
	}
	job := &CacheJob{
		ID:        id,
		Name:      name,
		Reference: tag,
		State:     "queued",
		Message:   "queued",
		StartedAt: time.Now().UnixMilli(),
	}
	s.cacheMu.Lock()
	s.cacheJobs[id] = job
	s.cacheMu.Unlock()

	go s.runCacheJob(id, name, tag)
	return s.cacheSnapshot(id), nil
}

func (s *Server) runCacheJob(id, name, tag string) {
	s.updateCacheJob(id, func(job *CacheJob) {
		job.State = "running"
		job.Message = "fetching manifest"
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	err := s.reg.CacheImage(ctx, name, tag, func(done, total int64, message string) {
		s.updateCacheJob(id, func(job *CacheJob) {
			job.DoneBytes = done
			job.TotalBytes = total
			job.Message = message
		})
	})
	s.updateCacheJob(id, func(job *CacheJob) {
		job.FinishedAt = time.Now().UnixMilli()
		if err != nil {
			job.State = "failed"
			job.Error = err.Error()
			job.Message = "failed"
			return
		}
		job.State = "success"
		job.Message = "complete"
		if job.TotalBytes > 0 {
			job.DoneBytes = job.TotalBytes
		}
	})
}

func (s *Server) cacheJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	job, ok := s.cacheSnapshotOK(id)
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("cache job not found"))
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) updateCacheJob(id string, update func(*CacheJob)) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if job, ok := s.cacheJobs[id]; ok {
		update(job)
	}
}

func (s *Server) cacheSnapshot(id string) CacheJob {
	job, _ := s.cacheSnapshotOK(id)
	return job
}

func (s *Server) cacheSnapshotOK(id string) (CacheJob, bool) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	job, ok := s.cacheJobs[id]
	if !ok {
		return CacheJob{}, false
	}
	return *job, true
}
