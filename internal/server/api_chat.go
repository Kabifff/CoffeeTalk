// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/store"
)

func (s *Server) handleListChats(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListChats(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type chatInput struct {
	Title        *string         `json:"title"`
	Model        *string         `json:"model"`
	AssistantID  *string         `json:"assistantId"`
	SystemPrompt *string         `json:"systemPrompt"`
	Params       json.RawMessage `json:"params"`
	Pinned       *bool           `json:"pinned"`
}

func (s *Server) handleCreateChat(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in chatInput
	_ = readJSON(r, &in)
	title, model, aid, prompt, params := "", "", "", "", "{}"
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
	}
	if in.Model != nil {
		model = *in.Model
	}
	if in.SystemPrompt != nil {
		prompt = *in.SystemPrompt
	}
	if len(in.Params) > 0 && json.Valid(in.Params) {
		params = string(in.Params)
	}
	if in.AssistantID != nil && *in.AssistantID != "" {
		if a, err := s.St.GetAssistant(u.ID, *in.AssistantID); err == nil {
			aid = a.ID
			if prompt == "" {
				prompt = a.Instructions
			}
			if model == "" {
				model = a.Model
			}
			if params == "{}" && a.Params != "" {
				params = a.Params
			}
			if title == "" {
				title = strings.TrimSpace(a.Emoji + " " + a.Name)
			}
		}
	}
	c, err := s.St.CreateChat(u.ID, title, model, aid, prompt, params)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) chatFor(w http.ResponseWriter, r *http.Request, u *store.User, need int) *store.Chat {
	c, err := s.St.GetChat(u.ID, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "chat not found")
		return nil
	}
	if c.Access < need {
		msg := "you can read this chat but not add to it"
		if need == store.IsOwner {
			msg = "only the person who started this chat can do that"
		}
		writeErr(w, http.StatusForbidden, msg)
		return nil
	}
	return c
}

func (s *Server) handleGetChat(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanRead)
	if c == nil {
		return
	}
	msgs, err := s.St.Messages(c.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chat": c, "messages": msgs})
}

func (s *Server) handleUpdateChat(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	var in chatInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		c.Title = strings.TrimSpace(*in.Title)
	}
	if in.Model != nil {
		c.Model = *in.Model
	}
	if in.SystemPrompt != nil {
		c.SystemPrompt = *in.SystemPrompt
	}
	if len(in.Params) > 0 && json.Valid(in.Params) {
		c.Params = string(in.Params)
	}
	if in.Pinned != nil && c.Access == store.IsOwner {
		c.Pinned = *in.Pinned
	}
	if err := s.St.UpdateChat(c); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteChat(w http.ResponseWriter, r *http.Request, u *store.User) {
	if c := s.chatFor(w, r, u, store.IsOwner); c == nil {
		return
	}
	_ = s.St.DeleteChat(u.ID, r.PathValue("id"))
	ok(w)
}

func (s *Server) handleTruncate(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	var in struct {
		FromID int64 `json:"fromId"`
	}
	if err := readJSON(r, &in); err != nil || in.FromID <= 0 {
		writeErr(w, http.StatusBadRequest, "which message?")
		return
	}
	_ = s.St.TruncateFrom(c.ID, in.FromID)
	ok(w)
}

func (s *Server) handleGetShares(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.IsOwner)
	if c == nil {
		return
	}
	list, _ := s.St.ChatShares(c.ID)
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleSetShares(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.IsOwner)
	if c == nil {
		return
	}
	var in []store.Share
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.St.SetChatShares(c.ID, u.ID, in); err != nil {
		writeErr(w, http.StatusBadRequest, "couldn't save sharing")
		return
	}
	list, _ := s.St.ChatShares(c.ID)
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, u *store.User) {
	hits, err := s.St.Search(u.ID, r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, hits)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanRead)
	if c == nil {
		return
	}
	msgs, _ := s.St.Messages(c.ID)
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+safeName(c.Title)+`.json"`)
		writeJSON(w, http.StatusOK, map[string]any{"chat": c, "messages": msgs})
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", c.Title)
	for _, m := range msgs {
		who := "You"
		if m.Role == "assistant" {
			who = "Assistant"
			if m.Model != "" {
				who += " (" + m.Model + ")"
			}
		} else if m.Author != "" {
			who = m.Author
		}
		fmt.Fprintf(&b, "**%s** — %s\n\n%s\n\n---\n\n", who, time.Unix(m.CreatedAt, 0).Format("2006-01-02 15:04"), m.Content)
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+safeName(c.Title)+`.md"`)
	_, _ = w.Write([]byte(b.String()))
}

func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		out = "chat"
	}
	return out
}

// --- sending a message and streaming the reply ---

type sendInput struct {
	Content    string   `json:"content"`
	Images     []string `json:"images"`
	Regenerate bool     `json:"regenerate"`
	Model      string   `json:"model"`
	Voice      bool     `json:"voice"` // spoken conversation: keep answers short and plain
}

// event is one Server-Sent Event sent to the interface while a reply streams.
type event struct {
	Type    string         `json:"type"` // status, user, start, delta, reasoning, done, error
	Text    string         `json:"text,omitempty"`
	Message *store.Message `json:"message,omitempty"`
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	var in sendInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	modelID := in.Model
	if modelID == "" {
		modelID = c.Model
	}
	if modelID == "" {
		modelID = s.St.GetSetting("models.default", "")
	}
	if modelID == "" {
		if list, _ := s.St.ListModels(); len(list) > 0 {
			modelID = list[0].ID
		}
	}
	mod, err := s.St.GetModel(modelID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "pick a model first (or download one from the Models page)")
		return
	}
	if c.Model != mod.ID {
		c.Model = mod.ID
		_ = s.St.UpdateChat(c)
	}
	if !in.Regenerate && strings.TrimSpace(in.Content) == "" && len(in.Images) == 0 {
		writeErr(w, http.StatusBadRequest, "type a message first")
		return
	}
	for _, img := range in.Images {
		if !strings.HasPrefix(img, "data:image/") {
			writeErr(w, http.StatusBadRequest, "attachments must be pictures")
			return
		}
	}

	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(e event) {
		b, _ := json.Marshal(e)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
	}

	if !in.Regenerate {
		um := &store.Message{ChatID: c.ID, UserID: u.ID, Author: u.DisplayName, Role: "user", Content: in.Content, Images: in.Images}
		if err := s.St.AddMessage(um); err != nil {
			send(event{Type: "error", Text: err.Error()})
			return
		}
		send(event{Type: "user", Message: um})
	}
	if _, err := s.replyTo(r.Context(), c, mod, in.Voice, send); err != nil {
		send(event{Type: "error", Text: err.Error()})
		return
	}
}

// replyTo writes the model's answer to the chat's newest message, reporting each piece through emit.
// voiceMode asks for short, plain answers that sound natural read aloud.
func (s *Server) replyTo(ctx context.Context, c *store.Chat, mod *store.Model, voiceMode bool, emit func(event)) (*store.Message, error) {
	history, _ := s.St.Messages(c.ID)
	if len(history) == 0 || history[len(history)-1].Role != "user" {
		return nil, errors.New("there's no message to answer")
	}
	emit(event{Type: "status", Text: "Waking up " + mod.Name + "…"})
	runner, err := s.Eng.Ensure(ctx, mod)
	if err != nil {
		return nil, err
	}
	body := s.buildRequest(c, mod, history, voiceMode)
	am := &store.Message{ChatID: c.ID, Role: "assistant", Model: mod.ID}
	if err := s.St.AddMessage(am); err != nil {
		return nil, err
	}
	emit(event{Type: "start", Message: am})
	var content, reasoning strings.Builder
	tokens, tps, err := streamChat(ctx, runner.Base(), body, func(kind, text string) {
		if kind == "reasoning" {
			reasoning.WriteString(text)
		} else {
			content.WriteString(text)
		}
		emit(event{Type: kind, Text: text})
		s.Eng.Touch(mod.ID)
	})
	am.Content, am.Reasoning, am.Tokens, am.TPS = content.String(), reasoning.String(), tokens, tps
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		am.Content += "\n\n*(stopped)*"
		err = nil
	}
	_ = s.St.UpdateMessage(am)
	if err != nil {
		return am, err
	}
	if c.Title == "New chat" {
		c.Title = titleFrom(history)
		_ = s.St.UpdateChat(c)
	}
	emit(event{Type: "done", Message: am, Text: c.Title})
	return am, nil
}

// titleFrom makes a short title from the first thing the person asked.
func titleFrom(history []store.Message) string {
	for _, m := range history {
		if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
			words := strings.Fields(m.Content)
			if len(words) > 7 {
				words = words[:7]
			}
			t := strings.Join(words, " ")
			if len([]rune(t)) > 60 {
				t = string([]rune(t)[:60])
			}
			return strings.TrimRight(t, ".,:;!?")
		}
	}
	return "New chat"
}

// allowed generation settings a chat can pass to the engine.
var allowedParams = map[string]bool{"temperature": true, "top_p": true, "top_k": true, "min_p": true, "max_tokens": true,
	"repeat_penalty": true, "presence_penalty": true, "frequency_penalty": true, "seed": true, "stop": true}

// voicePrompt is added when someone is talking out loud with Kaffeprat.
const voicePrompt = "The person is talking with you out loud, and your reply will be read aloud. Answer naturally in a few short sentences, like a friendly conversation. Don't use markdown, lists, tables, code blocks, links or emoji unless they ask for them."

func (s *Server) buildRequest(c *store.Chat, mod *store.Model, history []store.Message, voiceMode bool) map[string]any {
	var msgs []map[string]any
	prompt := c.SystemPrompt
	if prompt == "" {
		prompt = s.St.GetSetting("chat.systemPrompt", "")
	}
	if voiceMode {
		prompt = strings.TrimSpace(prompt + "\n\n" + voicePrompt)
	}
	if prompt != "" {
		prompt = strings.ReplaceAll(prompt, "{{date}}", time.Now().Format("Monday, January 2, 2006"))
		msgs = append(msgs, map[string]any{"role": "system", "content": prompt})
	}
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		if m.Role == "assistant" && strings.TrimSpace(m.Content) == "" {
			continue
		}
		if m.Role == "user" && len(m.Images) > 0 && mod.MMProj != "" {
			parts := []map[string]any{}
			for _, img := range m.Images {
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": img}})
			}
			if m.Content != "" {
				parts = append(parts, map[string]any{"type": "text", "text": m.Content})
			}
			msgs = append(msgs, map[string]any{"role": "user", "content": parts})
			continue
		}
		msgs = append(msgs, map[string]any{"role": m.Role, "content": m.Content})
	}
	body := map[string]any{"model": mod.ID, "messages": msgs, "stream": true, "timings_per_token": false}
	var p map[string]any
	if json.Unmarshal([]byte(c.Params), &p) == nil {
		for k, v := range p {
			if allowedParams[k] {
				body[k] = v
			}
		}
	}
	return body
}

// streamChat sends a streaming chat request to llama-server and reports each piece of text.
func streamChat(ctx context.Context, base string, body map[string]any, emit func(kind, text string)) (tokens int, tps float64, err error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("the engine didn't answer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4000))
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(msg, &e) == nil && e.Error.Message != "" {
			return 0, 0, errors.New(e.Error.Message)
		}
		return 0, 0, fmt.Errorf("the engine answered %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 8<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
			Timings *struct {
				PredictedN   int     `json:"predicted_n"`
				PredictedPer float64 `json:"predicted_per_second"`
			} `json:"timings"`
			Usage *struct {
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Error != nil {
			return tokens, tps, errors.New(chunk.Error.Message)
		}
		for _, ch := range chunk.Choices {
			if ch.Delta.ReasoningContent != "" {
				emit("reasoning", ch.Delta.ReasoningContent)
			}
			if ch.Delta.Content != "" {
				emit("delta", ch.Delta.Content)
			}
		}
		if chunk.Timings != nil {
			tokens, tps = chunk.Timings.PredictedN, chunk.Timings.PredictedPer
		}
		if chunk.Usage != nil && tokens == 0 {
			tokens = chunk.Usage.CompletionTokens
		}
	}
	if err := sc.Err(); err != nil {
		return tokens, tps, err
	}
	return tokens, tps, nil
}

// --- assistants ---

func (s *Server) handleListAssistants(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListAssistants(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleSaveAssistant(w http.ResponseWriter, r *http.Request, u *store.User) {
	var a store.Assistant
	if err := readJSON(r, &a); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.ID = r.PathValue("id")
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		writeErr(w, http.StatusBadRequest, "give the assistant a name")
		return
	}
	if a.Params != "" && !json.Valid([]byte(a.Params)) {
		a.Params = "{}"
	}
	if err := s.St.SaveAssistant(u.ID, &a); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAssistant(w http.ResponseWriter, r *http.Request, u *store.User) {
	_ = s.St.DeleteAssistant(u.ID, r.PathValue("id"))
	ok(w)
}
