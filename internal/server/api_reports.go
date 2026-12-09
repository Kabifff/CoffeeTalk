// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/report"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// recoverPanics keeps one broken request from taking CoffeeTalk down, and notes it as a crash.
func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil || v == http.ErrAbortHandler {
				if v != nil {
					panic(v)
				}
				return
			}
			stack := string(debug.Stack())
			log.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, v)
			if s.Reports != nil {
				s.Reports.Crash(fmt.Sprintf("panic: %v (%s %s)", v, r.Method, routeOf(r.URL.Path)), stack)
			}
			writeErr(w, http.StatusInternalServerError, "something went wrong inside CoffeeTalk")
		}()
		next.ServeHTTP(w, r)
	})
}

// routeOf hides IDs in a path, so reports don't carry them.
func routeOf(p string) string {
	parts := strings.Split(p, "/")
	for i, x := range parts {
		if len(x) >= 12 {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}

func (s *Server) reportsOn(next func(http.ResponseWriter, *http.Request, *store.User)) func(http.ResponseWriter, *http.Request, *store.User) {
	return func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if s.Reports == nil {
			writeErr(w, http.StatusServiceUnavailable, "reports aren't available here")
			return
		}
		next(w, r, u)
	}
}

type reportSummary struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	Time    string `json:"time"`
}

func (s *Server) handleReports(w http.ResponseWriter, r *http.Request, u *store.User) {
	list := []reportSummary{}
	for _, p := range s.Reports.Pending() {
		list = append(list, reportSummary{p.ID, p.Kind, p.Summary, p.Time})
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": s.Reports.Mode(), "pending": list, "email": report.Email})
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request, u *store.User) {
	rep, ok := s.Reports.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "that report is gone")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep, "text": report.Text(rep)})
}

func (s *Server) handleSendReport(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := r.PathValue("id")
	rep, ok := s.Reports.Get(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "that report is gone")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if err := s.Reports.Send(ctx, id); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"sent": false, "error": err.Error(), "mailto": report.MailtoURL(rep)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}

func (s *Server) handleDiscardReport(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.Reports.Discard(r.PathValue("id"))
	ok(w)
}

func (s *Server) handleReportMode(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &in); err != nil || s.Reports.SetMode(in.Mode) != nil {
		writeErr(w, http.StatusBadRequest, "choose ask, auto or off")
		return
	}
	if in.Mode == "auto" { // send what's waiting
		go func() {
			for _, p := range s.Reports.Pending() {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				_ = s.Reports.Send(ctx, p.ID)
				cancel()
			}
		}()
	}
	if in.Mode == "off" {
		for _, p := range s.Reports.Pending() {
			s.Reports.Discard(p.ID)
		}
	}
	ok(w)
}

// handlePageCrash notes an error in the interface itself (sent by the page).
func (s *Server) handlePageCrash(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Summary string `json:"summary"`
		Details string `json:"details"`
	}
	if err := readJSON(r, &in); err != nil || strings.TrimSpace(in.Summary) == "" {
		writeErr(w, http.StatusBadRequest, "what went wrong?")
		return
	}
	if len(in.Details) > 20000 {
		in.Details = in.Details[:20000]
	}
	s.Reports.Crash("Page error: "+in.Summary, in.Details+"\n\nBrowser: "+r.UserAgent())
	ok(w)
}

// handleBugReport previews or sends a bug report someone wrote. If the report service can't be
// reached, the answer includes an email draft instead.
func (s *Server) handleBugReport(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		What       string `json:"what"`
		Steps      string `json:"steps"`
		Contact    string `json:"contact"`
		IncludeLog bool   `json:"includeLog"`
		Preview    bool   `json:"preview"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	what := strings.TrimSpace(in.What)
	if what == "" {
		writeErr(w, http.StatusBadRequest, "Say what went wrong first")
		return
	}
	details := what
	if st := strings.TrimSpace(in.Steps); st != "" {
		details += "\n\nExpected / how to make it happen:\n" + st
	}
	rep := report.Report{Summary: strings.SplitN(what, "\n", 2)[0], Details: details, Contact: in.Contact, Kind: "bug"}
	if in.IncludeLog && u.IsAdmin { // the log can mention other accounts, so only admins can attach it
		rep.Log = s.Reports.Log.String()
	}
	if in.Preview {
		p := s.Reports.Preview(rep)
		writeJSON(w, http.StatusOK, map[string]any{"text": report.Text(p)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	sent, err := s.Reports.SendBug(ctx, rep)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"sent": false, "error": err.Error(), "mailto": report.MailtoURL(sent)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true, "id": sent.ID})
}
