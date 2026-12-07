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
	if wantsBrief(r) {
		writeJSON(w, http.StatusOK, s.briefChats(r, u, list))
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
	s.syncChat(c.ID, originOf(r), false, nil)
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
	if wantsBrief(r) {
		writeJSON(w, http.StatusOK, s.briefConversation(r, u, c, msgs))
		return
	}
	out := map[string]any{"chat": c, "messages": msgs}
	if lr := s.hub.liveFor(c.ID, u.ID); lr != nil {
		out["live"] = lr // a reply being written right now, on this or another device
	}
	writeJSON(w, http.StatusOK, out)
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
	s.syncChat(c.ID, originOf(r), false, nil)
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteChat(w http.ResponseWriter, r *http.Request, u *store.User) {
	if c := s.chatFor(w, r, u, store.IsOwner); c == nil {
		return
	}
	readers := s.readers(r.PathValue("id"))
	_ = s.St.DeleteChat(u.ID, r.PathValue("id"))
	s.syncChat(r.PathValue("id"), originOf(r), true, readers)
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
	s.syncChat(c.ID, originOf(r), false, nil)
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
	before := s.readers(c.ID)
	if err := s.St.SetChatShares(c.ID, u.ID, in); err != nil {
		writeErr(w, http.StatusBadRequest, "couldn't save sharing")
		return
	}
	// Everyone who could read it before or can now: their lists change.
	everyone := append(before, s.readers(c.ID)...)
	s.syncChat(c.ID, originOf(r), false, everyone)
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
	Tools      *bool    `json:"tools"` // let the model use MCP tools (default: yes, if there are any)
}

// Every message and reply is also passed live to the person's other devices (see sync.go).

// event is one Server-Sent Event sent to the interface while a reply streams.
type event struct {
	Type    string         `json:"type"` // status, user, start, delta, reasoning, tool, done, error
	Text    string         `json:"text,omitempty"`
	Message *store.Message `json:"message,omitempty"`
	Tool    *store.ToolUse `json:"tool,omitempty"`
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.mover.Busy() {
		writeErr(w, http.StatusServiceUnavailable, "Kaffeprat is moving its data folder. Try again in a few minutes.")
		return
	}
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
		s.syncMessage(um, originOf(r))
	}
	useTools := in.Tools == nil || *in.Tools
	s.replying.Add(1)
	s.lastChat.Store(time.Now().Unix())
	defer func() { s.replying.Add(-1); s.lastChat.Store(time.Now().Unix()) }()
	if _, err := s.replyTo(r.Context(), c, mod, replyOpts{Voice: in.Voice, Tools: useTools, User: u, Origin: originOf(r)}, send); err != nil {
		send(event{Type: "error", Text: err.Error()})
		return
	}
}

// replyOpts says how to answer: Voice asks for short, plain answers that sound natural read aloud,
// and Tools lets the model use the MCP tools User may use.
type replyOpts struct {
	Voice  bool
	Tools  bool
	User   *store.User
	Origin string // the page that asked, which shows the reply itself (other devices see it live)
}

// maxToolRounds is how many times in a row a model may call tools before it has to answer.
const maxToolRounds = 8

// replyTo writes the model's answer to the chat's newest message, reporting each piece through emit
// and, live, to every other device that can read the chat. It carries on if the one that asked goes
// away (see jobs.go); only Stop or Kaffeprat closing ends it early.
func (s *Server) replyTo(ctx context.Context, c *store.Chat, mod *store.Model, o replyOpts, emit func(event)) (*store.Message, error) {
	ctx, done := s.jobs.start(c.ID, ctx)
	defer done()
	lw := s.startLive(c, o.Origin)
	am, err := s.writeReply(ctx, c, mod, o, func(e event) { emit(e); lw.add(e) })
	lw.finish(err)
	return am, err
}

func (s *Server) writeReply(ctx context.Context, c *store.Chat, mod *store.Model, o replyOpts, emit func(event)) (*store.Message, error) {
	history, _ := s.St.Messages(c.ID)
	if len(history) == 0 || history[len(history)-1].Role != "user" {
		return nil, errors.New("there's no message to answer")
	}
	emit(event{Type: "status", Text: "Waking up " + mod.Name + "…"})
	runner, err := s.Eng.Ensure(ctx, mod)
	if err != nil {
		return nil, err
	}
	tools := s.toolsFor(ctx, o, emit)
	body := s.buildRequest(c, mod, history, o.Voice, len(tools) > 0)
	base, _ := body["messages"].([]map[string]any)
	am := &store.Message{ChatID: c.ID, Role: "assistant", Model: mod.ID}
	if err := s.St.AddMessage(am); err != nil {
		return nil, err
	}
	emit(event{Type: "start", Message: am})

	var content, reasoning, segment strings.Builder
	var parts []store.Part
	var extra []map[string]any
	var tokens int
	var tps float64
	usedTools := false
	for round := 0; ; round++ {
		body["messages"] = append(append([]map[string]any{}, base...), extra...)
		delete(body, "tools")
		if len(tools) > 0 && round < maxToolRounds {
			body["tools"] = toolDefs(tools)
		}
		res, err := streamChat(ctx, runner.Base(), body, func(kind, text string) {
			if kind == "reasoning" {
				reasoning.WriteString(text)
			} else {
				content.WriteString(text)
				segment.WriteString(text)
			}
			emit(event{Type: kind, Text: text})
			s.Eng.Touch(mod.ID)
		})
		tokens += res.tokens
		if res.tps > 0 {
			tps = res.tps
		}
		if err != nil && body["tools"] != nil && content.Len() == 0 && len(res.calls) == 0 && ctx.Err() == nil {
			// This model (or its chat template) can't use tools: answer without them.
			emit(event{Type: "status", Text: mod.Name + " can't use tools, so it's answering without them."})
			tools = nil
			continue
		}
		if err != nil {
			if !errors.Is(ctx.Err(), context.Canceled) {
				s.finishReply(am, &content, &reasoning, &segment, &parts, usedTools, tokens, tps)
				return am, err
			}
			content.WriteString("\n\n*(stopped)*")
			segment.WriteString("\n\n*(stopped)*")
			break
		}
		if len(res.calls) == 0 || body["tools"] == nil {
			break
		}
		// The model asked for tools: run them (asking first where needed), then let it continue.
		usedTools = true
		if t := segment.String(); t != "" {
			parts = append(parts, store.Part{Type: "text", Text: t})
		}
		calls := make([]map[string]any, 0, len(res.calls))
		for _, tc := range res.calls {
			calls = append(calls, map[string]any{"id": tc.ID, "type": "function", "function": map[string]any{"name": tc.Name, "arguments": tc.Args}})
		}
		extra = append(extra, map[string]any{"role": "assistant", "content": segment.String(), "tool_calls": calls})
		segment.Reset()
		for _, tc := range res.calls {
			tu := &store.ToolUse{ID: tc.ID, Name: tc.Name, Args: tc.Args, Status: "running"}
			parts = append(parts, store.Part{Type: "tool", Tool: tu})
			s.runTool(ctx, c, o, tools, tu, emit)
			extra = append(extra, map[string]any{"role": "tool", "tool_call_id": tu.ID, "content": toolResultForModel(tu)})
			am.Parts, am.Content = parts, content.String()
			_ = s.St.UpdateMessage(am)
			if ctx.Err() != nil {
				s.finishReply(am, &content, &reasoning, &segment, &parts, usedTools, tokens, tps)
				return am, nil
			}
		}
	}
	s.finishReply(am, &content, &reasoning, &segment, &parts, usedTools, tokens, tps)
	if c.Title == "New chat" {
		c.Title = titleFrom(history)
		_ = s.St.UpdateChat(c)
	}
	emit(event{Type: "done", Message: am, Text: c.Title})
	return am, nil
}

// finishReply saves the reply as it stands.
func (s *Server) finishReply(am *store.Message, content, reasoning, segment *strings.Builder, parts *[]store.Part, usedTools bool, tokens int, tps float64) {
	if usedTools && segment.Len() > 0 {
		*parts = append(*parts, store.Part{Type: "text", Text: segment.String()})
		segment.Reset()
	}
	if usedTools {
		am.Parts = *parts
	}
	am.Content, am.Reasoning, am.Tokens, am.TPS = content.String(), reasoning.String(), tokens, tps
	_ = s.St.UpdateMessage(am)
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

func (s *Server) buildRequest(c *store.Chat, mod *store.Model, history []store.Message, voiceMode, withTools bool) map[string]any {
	var msgs []map[string]any
	prompt := c.SystemPrompt
	if prompt == "" {
		prompt = s.St.GetSetting("chat.systemPrompt", "")
	}
	if voiceMode {
		prompt = strings.TrimSpace(prompt + "\n\n" + voicePrompt)
	}
	if withTools {
		prompt = strings.TrimSpace(prompt + "\n\n" + "Today is {{date}}. You have tools; use them when they'd give a better or more current answer, and say briefly what you looked up.")
	}
	if prompt != "" {
		prompt = strings.ReplaceAll(prompt, "{{date}}", time.Now().Format("Monday, January 2, 2006"))
		msgs = append(msgs, map[string]any{"role": "system", "content": prompt})
	}
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		if m.Role == "assistant" && hasToolParts(m.Parts) {
			msgs = append(msgs, expandToolParts(m.Parts)...)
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

// toolCall is a tool the model asked to use.
type toolCall struct {
	ID, Name, Args string
}

// streamResult is what a streamed answer ended with besides its text.
type streamResult struct {
	tokens int
	tps    float64
	calls  []toolCall
}

// streamChat sends a streaming chat request to llama-server and reports each piece of text.
func streamChat(ctx context.Context, base string, body map[string]any, emit func(kind, text string)) (res streamResult, err error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return res, fmt.Errorf("the engine didn't answer: %w", err)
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
			return res, errors.New(e.Error.Message)
		}
		return res, fmt.Errorf("the engine answered %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	type partial struct {
		id, name string
		args     strings.Builder
	}
	var calls []*partial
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
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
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
			return res, errors.New(chunk.Error.Message)
		}
		for _, ch := range chunk.Choices {
			if ch.Delta.ReasoningContent != "" {
				emit("reasoning", ch.Delta.ReasoningContent)
			}
			if ch.Delta.Content != "" {
				emit("delta", ch.Delta.Content)
			}
			for _, tc := range ch.Delta.ToolCalls {
				for len(calls) <= tc.Index {
					calls = append(calls, &partial{})
				}
				p := calls[tc.Index]
				if tc.ID != "" {
					p.id = tc.ID
				}
				if tc.Function.Name != "" {
					p.name = tc.Function.Name
				}
				p.args.WriteString(tc.Function.Arguments)
			}
		}
		if chunk.Timings != nil {
			res.tokens, res.tps = chunk.Timings.PredictedN, chunk.Timings.PredictedPer
		}
		if chunk.Usage != nil && res.tokens == 0 {
			res.tokens = chunk.Usage.CompletionTokens
		}
	}
	for i, p := range calls {
		if p.name == "" {
			continue
		}
		id := p.id
		if id == "" {
			id = fmt.Sprintf("call_%d_%s", i, store.NewID()[:6])
		}
		args := strings.TrimSpace(p.args.String())
		if args == "" {
			args = "{}"
		}
		res.calls = append(res.calls, toolCall{ID: id, Name: p.name, Args: args})
	}
	if err := sc.Err(); err != nil {
		return res, err
	}
	return res, nil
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
	s.hub.send([]int64{u.ID}, syncEvent{Type: "assistants"})
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAssistant(w http.ResponseWriter, r *http.Request, u *store.User) {
	_ = s.St.DeleteAssistant(u.ID, r.PathValue("id"))
	s.hub.send([]int64{u.ID}, syncEvent{Type: "assistants"})
	ok(w)
}
