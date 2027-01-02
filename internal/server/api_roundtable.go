// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/cloud"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// participant is one selectable seat in a Roundtable or Debate:
//   - "local:<modelId>" (a local CoffeeTalk model)
//   - "assistant:<assistantId>" (a saved CoffeeTalk assistant)
//   - "cloud:<provider>" (Claude, ChatGPT, or Gemini)
type participant struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"` // local, assistant, cloud
	Label            string `json:"label"`
	Sublabel         string `json:"sublabel,omitempty"`
	Paid             bool   `json:"paid"`
	BlockedByPrivate bool   `json:"blockedByPrivate,omitempty"`
	// Internal fields used during execution (omitted from JSON).
	modelID  string
	provider string
	system   string
}

func (s *Server) listParticipants(u *store.User) ([]participant, *store.CloudConfig, error) {
	cfg, err := s.St.GetCloudConfig(u.ID)
	if err != nil {
		return nil, nil, err
	}
	out := []participant{}
	// Local models first (private and free).
	mods, _ := s.St.ListModels()
	defID := s.St.GetSetting("models.default", "")
	for _, m := range mods {
		if m.ID == defID {
			out = append([]participant{{
				ID:       "local:" + m.ID,
				Kind:     "local",
				Label:    "CoffeeTalk · " + m.Name,
				Sublabel: "Local · free",
				modelID:  m.ID,
			}}, out...)
		} else {
			out = append(out, participant{
				ID:       "local:" + m.ID,
				Kind:     "local",
				Label:    "CoffeeTalk · " + m.Name,
				Sublabel: "Local · free",
				modelID:  m.ID,
			})
		}
	}
	// Saved assistants with instructions.
	if assts, err := s.St.ListAssistants(u.ID); err == nil {
		for _, a := range assts {
			if a.Locked {
				continue
			}
			mid := a.Model
			if mid == "" {
				mid = defID
			}
			if mid == "" && len(mods) > 0 {
				mid = mods[0].ID
			}
			if mid == "" {
				continue
			}
			label := strings.TrimSpace(a.Emoji + " " + a.Name)
			out = append(out, participant{
				ID:       "assistant:" + a.ID,
				Kind:     "assistant",
				Label:    label,
				Sublabel: "Local assistant · free",
				modelID:  mid,
				system:   a.Instructions,
			})
		}
	}
	// Configured cloud providers.
	for _, id := range cloud.Providers {
		pc := cfg.Providers[id]
		if pc.APIKey == "" || pc.Model == "" {
			continue
		}
		sub := pc.ModelName
		if sub == "" {
			sub = pc.Model
		}
		out = append(out, participant{
			ID:               "cloud:" + id,
			Kind:             "cloud",
			Label:            cloud.ProviderName(id),
			Sublabel:         sub,
			Paid:             true,
			BlockedByPrivate: cfg.PrivateMode,
			provider:         id,
			modelID:          pc.Model,
		})
	}
	return out, cfg, nil
}

func (s *Server) handleRoundtableParticipants(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, cfg, err := s.listParticipants(u)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	month := cloud.CurrentMonth(time.Now())
	usage, _ := s.St.GetCloudUsage(u.ID, month)
	prices, limits := cfg.Prices(), cfg.Limits()
	writeJSON(w, http.StatusOK, map[string]any{
		"participants": list,
		"privateMode":  cfg.PrivateMode,
		"nearLimit":    usage.NearLimit(limits, prices),
		"refusal":      usage.Refusal(limits, prices),
		"debateSides":  cloud.DebateSides,
	})
}

// askParticipant runs one stateless prompt against a local model, local assistant, or cloud provider.
func (s *Server) askParticipant(ctx context.Context, u *store.User, p participant, system, prompt string, maxTokens int) (string, *cloud.Tokens, error) {
	if p.system != "" {
		if system != "" {
			system = strings.TrimSpace(p.system + "\n\n" + system)
		} else {
			system = p.system
		}
	}
	if p.Kind == "cloud" {
		if maxTokens > 2048 {
			maxTokens = 2048
		}
		rep, _, err := s.askCloud(ctx, u, p.provider, p.modelID, []cloud.Turn{{Role: "user", Content: prompt}}, system, maxTokens)
		return rep.Text, rep.Tokens, err
	}
	mod, err := s.St.GetModel(p.modelID)
	if err != nil {
		return "", nil, errors.New("that local model isn't installed anymore")
	}
	runner, err := s.Eng.EnsureReply(ctx, mod)
	if err != nil {
		return "", nil, err
	}
	defer s.Eng.Use(runner)()

	if p.Kind == "local" {
		if lp := s.localPersonaPrompt(u); lp != "" {
			if system != "" {
				system = strings.TrimSpace(system + "\n\n" + lp)
			} else {
				system = lp
			}
		}
	}
	msgs := []map[string]any{}
	if strings.TrimSpace(system) != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": system})
	}
	msgs = append(msgs, map[string]any{"role": "user", "content": prompt})
	body := map[string]any{
		"model":                mod.ID,
		"messages":             msgs,
		"stream":               true,
		"timings_per_token":    false,
		"chat_template_kwargs": quickThinking,
	}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	var out strings.Builder
	res, err := streamChat(ctx, runner.Base(), body, func(kind, text string) {
		s.Eng.Touch(mod.ID)
		if kind == "delta" {
			out.WriteString(text)
		}
	})
	if err != nil {
		s.recordLocalUsage(u, 0, 0, false)
		return "", nil, err
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		s.recordLocalUsage(u, int64(res.prompt), int64(res.tokens), false)
		return "", nil, errors.New(mod.Name + " sent an empty reply.")
	}
	inTok := int64(res.prompt)
	outTok := int64(res.tokens)
	s.recordLocalUsage(u, inTok, outTok, true)
	return text, &cloud.Tokens{Input: &inTok, Output: &outTok}, nil
}

func resolveParticipants(all []participant, wanted []string) []participant {
	byID := map[string]participant{}
	for _, p := range all {
		byID[p.ID] = p
	}
	if len(wanted) == 0 {
		// Default: all non-blocked participants (local + ready cloud when Private Mode is off).
		var out []participant
		for _, p := range all {
			if !p.BlockedByPrivate && p.Kind != "assistant" {
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			for _, p := range all {
				if !p.BlockedByPrivate {
					out = append(out, p)
				}
			}
		}
		return out
	}
	seen := map[string]bool{}
	var out []participant
	for _, id := range wanted {
		if seen[id] {
			continue
		}
		if p, ok := byID[id]; ok {
			seen[id] = true
			out = append(out, p)
		}
	}
	return out
}

// sseWriter safely writes JSON SSE frames from concurrent goroutines.
type sseWriter struct {
	mu           sync.Mutex
	w            http.ResponseWriter
	rc           *http.ResponseController
	ctx          context.Context
	disconnected bool
}

func newSSEWriter(w http.ResponseWriter, r *http.Request) *sseWriter {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	return &sseWriter{w: w, rc: http.NewResponseController(w), ctx: r.Context()}
}

func (e *sseWriter) send(v any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.disconnected || e.ctx.Err() != nil {
		return
	}
	_ = e.rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
	b, _ := json.Marshal(v)
	_, err := fmt.Fprintf(e.w, "data: %s\n\n", b)
	e.disconnected = err != nil || e.rc.Flush() != nil
	_ = e.rc.SetWriteDeadline(time.Time{})
}

func (s *Server) handleRoundtable(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Question     string   `json:"question"`
		Participants []string `json:"participants"`
		Voice        bool     `json:"voice"`
		Whisper      bool     `json:"whisper"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	q := strings.TrimSpace(in.Question)
	if q == "" {
		writeErr(w, http.StatusBadRequest, "Ask a question first.")
		return
	}
	all, cfg, err := s.listParticipants(u)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	chosen := resolveParticipants(all, in.Participants)
	if len(chosen) == 0 {
		writeErr(w, http.StatusBadRequest, "Pick at least one model or cloud provider.")
		return
	}

	system := ""
	if in.Voice {
		system = voicePrompt
	}
	if in.Whisper {
		system = strings.TrimSpace(system + "\n\n" + cloud.WhisperPrompt)
	}

	sse := newSSEWriter(w, r)
	sse.send(map[string]any{"type": "start", "question": q, "participants": chosen})

	var wg sync.WaitGroup
	// Serialize local models (single GPU/engine slot) while cloud providers run in parallel!
	var localMu sync.Mutex
	for _, p := range chosen {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			if p.BlockedByPrivate {
				sse.send(map[string]any{
					"type":  "error",
					"id":    p.ID,
					"label": p.Label,
					"text":  "Private mode is on, so " + p.Label + " was skipped.",
				})
				return
			}
			if p.Kind != "cloud" {
				localMu.Lock()
				defer localMu.Unlock()
			}
			text, tok, err := s.askParticipant(r.Context(), u, p, system, q, cfg.ReplyTokens)
			if err != nil {
				sse.send(map[string]any{
					"type":  "error",
					"id":    p.ID,
					"label": p.Label,
					"text":  err.Error(),
				})
				return
			}
			sse.send(map[string]any{
				"type":   "answer",
				"id":     p.ID,
				"label":  p.Label,
				"paid":   p.Paid,
				"text":   text,
				"tokens": tok,
			})
		}()
	}
	wg.Wait()
	sse.send(map[string]any{"type": "done"})
}

func (s *Server) handleRoundtableCompare(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Question string                   `json:"question"`
		Judge    string                   `json:"judge"`
		Answers  []cloud.RoundtableAnswer `json:"answers"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Answers) < 2 {
		writeErr(w, http.StatusBadRequest, "Need at least two finished answers to compare.")
		return
	}
	all, cfg, err := s.listParticipants(u)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	chosen := resolveParticipants(all, []string{in.Judge})
	if len(chosen) == 0 {
		// Fall back to first non-blocked participant.
		chosen = resolveParticipants(all, nil)
	}
	if len(chosen) == 0 {
		writeErr(w, http.StatusBadRequest, "No model or cloud provider is ready to compare answers.")
		return
	}
	judge := chosen[0]
	if judge.BlockedByPrivate {
		writeErr(w, http.StatusForbidden, "Private mode is on, so "+judge.Label+" can't be used to compare answers.")
		return
	}
	prompt := cloud.ComparePrompt(strings.TrimSpace(in.Question), in.Answers)
	text, tok, err := s.askParticipant(r.Context(), u, judge, cloud.CompareSystem, prompt, cfg.ReplyTokens)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"judge":  judge.ID,
		"label":  judge.Label,
		"text":   text,
		"tokens": tok,
	})
}

func (s *Server) handleDebate(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Topic        string   `json:"topic"`
		Participants []string `json:"participants"`
		Rounds       int      `json:"rounds"`
		TokenCap     int64    `json:"tokenCap"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		writeErr(w, http.StatusBadRequest, "Give the debate a topic first.")
		return
	}
	if in.Rounds < 1 {
		in.Rounds = 2
	}
	if in.Rounds > 3 {
		in.Rounds = 3
	}
	if in.TokenCap < 2000 {
		in.TokenCap = 20_000
	}
	if in.TokenCap > 100_000 {
		in.TokenCap = 100_000
	}

	all, cfg, err := s.listParticipants(u)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	chosen := resolveParticipants(all, in.Participants)
	if len(chosen) > 4 {
		chosen = chosen[:4]
	}
	if len(chosen) < 2 {
		writeErr(w, http.StatusBadRequest, "Pick 2 to 4 models or cloud providers for a debate.")
		return
	}
	for _, p := range chosen {
		if p.BlockedByPrivate {
			writeErr(w, http.StatusForbidden, "Private mode is on, so "+p.Label+" can't join a debate.")
			return
		}
	}

	type seat struct {
		ID    string `json:"id"`
		Label string `json:"label"`
		Side  string `json:"side"`
		Paid  bool   `json:"paid"`
	}
	seats := make([]seat, len(chosen))
	for i, p := range chosen {
		seats[i] = seat{ID: p.ID, Label: p.Label, Side: cloud.DebateSide(i), Paid: p.Paid}
	}

	sse := newSSEWriter(w, r)
	sse.send(map[string]any{
		"type":          "start",
		"topic":         topic,
		"rounds":        in.Rounds,
		"tokenCap":      in.TokenCap,
		"totalRequests": len(chosen)*in.Rounds + 1,
		"seats":         seats,
	})

	var said []cloud.Statement
	var usedTokens int64
	stoppedReason := ""

	addTokens := func(tok *cloud.Tokens, prompt, reply string) {
		if tok != nil && (tok.Input != nil || tok.Output != nil) {
			if tok.Input != nil {
				usedTokens += *tok.Input
			}
			if tok.Output != nil {
				usedTokens += *tok.Output
			}
			return
		}
		usedTokens += int64(len(prompt)+len(reply)) / 4
	}

	for round := 1; round <= in.Rounds && stoppedReason == ""; round++ {
		for i, p := range chosen {
			if r.Context().Err() != nil {
				stoppedReason = "Stopped."
				break
			}
			if usedTokens >= in.TokenCap {
				stoppedReason = fmt.Sprintf("Reached the %d-token cap for this debate.", in.TokenCap)
				break
			}
			side := cloud.DebateSide(i)
			sse.send(map[string]any{
				"type":  "next",
				"round": round,
				"id":    p.ID,
				"label": p.Label,
				"side":  side,
			})
			sys := cloud.DebateSystem(side)
			prompt := cloud.DebateTurnPrompt(topic, side, said)
			text, tok, err := s.askParticipant(r.Context(), u, p, sys, prompt, cfg.ReplyTokens)
			if err != nil {
				stoppedReason = p.Label + ": " + err.Error()
				sse.send(map[string]any{"type": "error", "round": round, "id": p.ID, "label": p.Label, "side": side, "text": err.Error()})
				break
			}
			addTokens(tok, prompt, text)
			st := cloud.Statement{Speaker: p.Label, Side: side, Text: text}
			said = append(said, st)
			sse.send(map[string]any{
				"type":       "turn",
				"round":      round,
				"id":         p.ID,
				"label":      p.Label,
				"side":       side,
				"text":       text,
				"usedTokens": usedTokens,
			})
		}
	}

	// Final neutral summary by the first seat if at least 2 statements completed and within cap.
	if stoppedReason == "" && len(said) >= 2 && usedTokens < in.TokenCap && r.Context().Err() == nil {
		sse.send(map[string]any{
			"type":  "next",
			"id":    chosen[0].ID,
			"label": chosen[0].Label,
			"side":  "summary",
		})
		sumPrompt := cloud.DebateSummaryPrompt(topic, said)
		text, tok, err := s.askParticipant(r.Context(), u, chosen[0], cloud.DebateSummarySystem, sumPrompt, cfg.ReplyTokens)
		if err != nil {
			sse.send(map[string]any{"type": "error", "id": chosen[0].ID, "label": chosen[0].Label, "text": "Summary failed: " + err.Error()})
		} else {
			addTokens(tok, sumPrompt, text)
			sse.send(map[string]any{
				"type":       "summary",
				"id":         chosen[0].ID,
				"label":      chosen[0].Label,
				"text":       text,
				"usedTokens": usedTokens,
			})
		}
	} else if stoppedReason != "" {
		sse.send(map[string]any{"type": "stopped", "text": stoppedReason, "usedTokens": usedTokens})
	}
	sse.send(map[string]any{"type": "done", "usedTokens": usedTokens})
}
