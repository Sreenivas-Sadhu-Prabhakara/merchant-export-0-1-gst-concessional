package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/merchant-export-0-1-gst-concessional/internal/concession"
)

// maxBodyBytes caps every request body. An order with a few hundred lines is
// well inside it.
const maxBodyBytes = 2 << 20

// Server wires the local interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address. Nothing is fetched from or sent to anywhere else.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time // the clock, read at every request; tests replace it
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/record", s.handleRecord)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("GET /letter", s.handleLetter)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

type stateResponse struct {
	Today    concession.Date     `json:"today"`
	AsOf     concession.Date     `json:"asOf"`
	DataFile string              `json:"dataFile"`
	Settings concession.Settings `json:"settings"`
	concession.Snapshot
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := concession.DateOf(s.now())
	asOf := today
	if raw := r.URL.Query().Get("asOf"); strings.TrimSpace(raw) != "" {
		d, err := concession.ParseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		asOf = d
	}
	out := stateResponse{Today: today, AsOf: asOf, DataFile: s.store.Path()}
	s.store.Read(func(b *concession.Book) {
		out.Settings = b.Settings
		out.Snapshot = b.Snapshot(asOf)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request) {
	var req concession.Request
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved concession.Entry
	if err := s.store.Write(func(b *concession.Book) error {
		var err error
		saved, err = b.Record(req, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsResponse struct {
	Settings concession.Settings `json:"settings"`
	Stale    []string            `json:"stale"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Exporter    concession.Party `json:"exporter"`
		Council     string           `json:"council"`
		RCMC        string           `json:"rcmc"`
		RCMCValidTo string           `json:"rcmcValidTo"`
		WarnDays    string           `json:"warnDays"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	next := concession.Settings{Council: strings.TrimSpace(in.Council), RCMC: strings.TrimSpace(in.RCMC),
		Exporter: concession.Party{Name: strings.TrimSpace(in.Exporter.Name), Address: strings.TrimSpace(in.Exporter.Address)}}
	var err error
	if strings.TrimSpace(in.Exporter.GSTIN) != "" {
		if next.Exporter.GSTIN, err = concession.ValidateGSTIN(in.Exporter.GSTIN, "exporter's"); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if next.RCMCValidTo, err = concession.ParseDate(in.RCMCValidTo); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("RCMC valid to: %w", err))
		return
	}
	next.WarnDays, err = strconv.Atoi(strings.TrimSpace(in.WarnDays))
	if err != nil || next.WarnDays < 1 || next.WarnDays > 89 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the warning window %q must be a whole number of days from 1 to 89", in.WarnDays))
		return
	}
	var out settingsResponse
	if err := s.store.Write(func(b *concession.Book) error {
		b.Settings = next
		out.Settings = b.Settings
		// Orders keep the details they were placed under; say which ones now differ.
		out.Stale = b.Snapshot(concession.DateOf(s.now())).Stale
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLetter(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ref, err := strconv.Atoi(q.Get("ref"))
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("which entry? the link is missing its ref"))
		return
	}
	var letter concession.Letter
	s.store.Read(func(b *concession.Book) {
		letter, err = b.Prepare(q.Get("doc"), ref, q.Get("supplier"), concession.DateOf(s.now()))
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	var buf bytes.Buffer
	if err := letter.Render(&buf); err != nil {
		http.Error(w, "could not lay out the letter: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
