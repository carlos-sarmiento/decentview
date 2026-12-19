// Package server exposes the HTTP API and serves the embedded frontend.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/carlos-sarmiento/decentview/internal/parser"
	"github.com/carlos-sarmiento/decentview/internal/store"
)

// maxUpload bounds a single shot payload. Real shot files are 30-60 KB
// (Tcl or JSON), so 2 MiB leaves ample room for very long shots.
const maxUpload = 2 << 20

// errNotAShot is the only parse error clients see; details are logged.
const errNotAShot = "payload is not a recognizable Decent shot file"

const maxBulkDelete = 500

type Server struct {
	store   *store.Store
	log     *slog.Logger
	mux     *http.ServeMux
	hosts   *HostAllowlist
	handler http.Handler
}

// New builds the handler. frontend is the embedded SPA filesystem; pass
// nil to serve API only (tests). hosts restricts accepted Host headers;
// nil accepts any host.
func New(st *store.Store, logger *slog.Logger, frontend fs.FS, hosts *HostAllowlist) *Server {
	s := &Server{store: st, log: logger, mux: http.NewServeMux(), hosts: hosts}
	s.handler = s.guard(s.mux)

	for _, route := range s.routes() {
		s.mux.HandleFunc(route.pattern, route.handler)
	}
	// The public OpenAPI document: exact path, GET/HEAD only. It is
	// registered without a method so other methods answer 405 here instead
	// of falling through to the SPA.
	s.mux.HandleFunc(openAPIPath, handleOpenAPI)

	if frontend != nil {
		s.mux.Handle("/", spaHandler(frontend))
	}
	return s
}

type route struct {
	pattern string
	handler http.HandlerFunc
}

// routes is the API surface; every pattern must be in openapi.json.
func (s *Server) routes() []route {
	return []route{
		// Visualizer-compatible ingest: the DE1 app POSTs multipart with a
		// "file" part and expects {"id": ...} back. Basic-auth headers are
		// accepted and ignored.
		{"POST /api/shots/upload", s.handleUpload},
		{"GET /api/shots", s.handleList},
		{"DELETE /api/shots", s.handleBulkDelete},
		{"GET /api/shots/{id}", s.handleGet},
		{"DELETE /api/shots/{id}", s.handleDelete},
		{"GET /api/uploads", s.handleUploadLog},
		{"GET /api/uploads/{id}/payload", s.handleUploadPayload},
		{"GET /api/filters", s.handleFilters},
		{"GET /api/analytics", s.handleAnalytics},
		{"GET /api/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			io.WriteString(w, "ok")
		}},
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.handler.ServeHTTP(w, r)
	s.log.Info("request", "method", r.Method, "path", r.URL.Path, "dur", time.Since(start).Round(time.Millisecond))
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.log.Error("encoding response", "err", err)
	}
}

func (s *Server) writeErr(w http.ResponseWriter, status int, msg string) {
	s.writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)

	var raw []byte
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		f, _, err := r.FormFile("file")
		if err != nil {
			if s.tooLarge(w, err) {
				return
			}
			s.log.Warn("bad multipart upload", "err", err)
			s.writeErr(w, http.StatusBadRequest, "multipart upload must contain a 'file' part")
			return
		}
		defer f.Close()
		raw, err = io.ReadAll(f)
		if err != nil {
			s.log.Warn("reading upload file part", "err", err)
			s.writeErr(w, http.StatusBadRequest, "reading upload failed")
			return
		}
	default:
		// Also accept the shot document as a raw body — convenient for
		// curl backfills without -F.
		var err error
		raw, err = io.ReadAll(r.Body)
		if err != nil {
			if s.tooLarge(w, err) {
				return
			}
			s.log.Warn("reading upload body", "err", err)
			s.writeErr(w, http.StatusBadRequest, "reading upload failed")
			return
		}
	}

	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	// Payloads carry the tablet's settings (owner name, Bluetooth
	// addresses, Decent account login), so only their hash and size are
	// logged; the audit table keeps a redacted copy for a limited time.
	s.log.Info("upload received", "hash", hash, "bytes", len(raw))
	audit := func(outcome, detail string, shotID *int64) {
		if err := s.store.RecordUpload(r.Context(), hash, raw, outcome, detail, shotID); err != nil {
			s.log.Error("recording upload audit", "err", err)
		}
	}

	shot, err := parser.Parse(raw)
	if err != nil {
		s.log.Warn("rejected upload", "hash", hash, "err", err, "bytes", len(raw))
		audit(store.UploadRejected, errNotAShot, nil)
		s.writeErr(w, http.StatusUnprocessableEntity, errNotAShot)
		return
	}

	id, err := s.store.Insert(r.Context(), shot, raw)
	if errors.Is(err, store.ErrDuplicate) {
		audit(store.UploadDuplicate, shot.ProfileTitle, nil)
		s.writeJSON(w, http.StatusOK, map[string]any{"id": nil, "duplicate": true})
		return
	}
	if err != nil {
		s.log.Error("inserting shot", "err", err)
		audit(store.UploadError, "storing shot failed", nil)
		s.writeErr(w, http.StatusInternalServerError, "storing shot failed")
		return
	}
	audit(store.UploadImported, shot.ProfileTitle, &id)
	s.log.Info("shot ingested", "id", id, "profile", shot.ProfileTitle, "clock", shot.Clock)
	s.writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// tooLarge answers 413 when err comes from the upload size limit.
func (s *Server) tooLarge(w http.ResponseWriter, err error) bool {
	var mbe *http.MaxBytesError
	if !errors.As(err, &mbe) {
		return false
	}
	s.writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload larger than %d bytes", maxUpload))
	return true
}

func (s *Server) handleUploadPayload(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, "invalid upload id")
		return
	}
	payload, err := s.store.UploadPayload(r.Context(), id)
	if err != nil {
		s.log.Error("loading upload payload", "id", id, "err", err)
		s.writeErr(w, http.StatusInternalServerError, "loading payload failed")
		return
	}
	if payload == nil {
		s.writeErr(w, http.StatusNotFound, "no payload recorded for this upload")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"upload-%d.shot\"", id))
	w.Write(payload)
}

func (s *Server) handleUploadLog(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	recs, err := s.store.ListUploads(r.Context(), limit)
	if err != nil {
		s.log.Error("listing uploads", "err", err)
		s.writeErr(w, http.StatusInternalServerError, "listing uploads failed")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"uploads": recs})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	atoi := func(k string) int {
		v, _ := strconv.Atoi(q.Get(k))
		return v
	}
	atol := func(k string) int64 {
		v, _ := strconv.ParseInt(q.Get(k), 10, 64)
		return v
	}
	f := store.ListFilter{
		Search:       q.Get("q"),
		ProfileTitle: q.Get("profile"),
		Bean:         q.Get("bean"),
		Grinder:      q.Get("grinder"),
		From:         atol("from"),
		To:           atol("to"),
		MinEnjoyment: atoi("min_enjoyment"),
		Sort:         q.Get("sort"),
		Desc:         q.Get("dir") != "asc",
		Limit:        atoi("limit"),
		Offset:       atoi("offset"),
	}
	shots, total, err := s.store.List(r.Context(), f)
	if err != nil {
		s.log.Error("listing shots", "err", err)
		s.writeErr(w, http.StatusInternalServerError, "listing shots failed")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"shots": shots, "total": total})
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, "invalid shot id")
		return
	}
	shot, err := s.store.Get(r.Context(), id)
	if err != nil {
		s.log.Error("getting shot", "id", id, "err", err)
		s.writeErr(w, http.StatusInternalServerError, "loading shot failed")
		return
	}
	if shot == nil {
		s.writeErr(w, http.StatusNotFound, "shot not found")
		return
	}
	s.writeJSON(w, http.StatusOK, shot)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.writeErr(w, http.StatusBadRequest, "invalid shot id")
		return
	}
	if err := s.store.Delete(r.Context(), id); err != nil {
		s.log.Error("deleting shot", "id", id, "err", err)
		s.writeErr(w, http.StatusInternalServerError, "deleting shot failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBulkDelete(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		IDs []int64 `json:"ids"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.writeErr(w, http.StatusBadRequest, "invalid bulk delete request")
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		s.writeErr(w, http.StatusBadRequest, "invalid bulk delete request")
		return
	}
	if len(req.IDs) == 0 {
		s.writeErr(w, http.StatusBadRequest, "bulk delete requires at least one shot id")
		return
	}
	if len(req.IDs) > maxBulkDelete {
		s.writeErr(w, http.StatusBadRequest, fmt.Sprintf("bulk delete is limited to %d shots", maxBulkDelete))
		return
	}
	seen := make(map[int64]struct{}, len(req.IDs))
	ids := make([]int64, 0, len(req.IDs))
	for _, id := range req.IDs {
		if id <= 0 {
			s.writeErr(w, http.StatusBadRequest, "shot ids must be positive integers")
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	deleted, err := s.store.DeleteMany(r.Context(), ids)
	if err != nil {
		s.log.Error("bulk deleting shots", "ids", ids, "err", err)
		s.writeErr(w, http.StatusInternalServerError, "deleting shots failed")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]int64{"deleted": deleted})
}

func (s *Server) handleFilters(w http.ResponseWriter, r *http.Request) {
	fo, err := s.store.FilterOptions(r.Context())
	if err != nil {
		s.log.Error("filter options", "err", err)
		s.writeErr(w, http.StatusInternalServerError, "loading filters failed")
		return
	}
	s.writeJSON(w, http.StatusOK, fo)
}

func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	a, err := s.store.Analytics(r.Context(), time.Now().Unix(), from, to, q.Get("bucket"))
	if err != nil {
		s.log.Error("analytics", "err", err)
		s.writeErr(w, http.StatusInternalServerError, "computing analytics failed")
		return
	}
	s.writeJSON(w, http.StatusOK, a)
}

// spaHandler serves static files, falling back to index.html for client
// routes so deep links into the SPA work.
func spaHandler(frontend fs.FS) http.Handler {
	fileServer := http.FileServerFS(frontend)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(frontend, path); err == nil {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		index, err := frontend.Open("index.html")
		if err != nil {
			http.Error(w, "frontend not built", http.StatusNotFound)
			return
		}
		defer index.Close()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.Copy(w, index)
	})
}
