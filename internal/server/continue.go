// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// How full a conversation is, and going on with a reply that was cut off.
//
// The whole chat goes to the model with every question, and has to fit in the model's memory for the
// conversation (its context) together with the reply. Each reply keeps how much was used, and whether
// the engine had to stop it part-way. "Continue" sends the chat again, ending with the unfinished
// reply: llama-server then writes on from its last word instead of starting a new turn.

// tooLongError is the engine refusing a conversation that doesn't fit in the model's memory.
type tooLongError struct {
	message    string // the engine's own words, for other apps using the APIs
	used, size int
}

func (e *tooLongError) Error() string { return e.message }

// plain says it for the chat.
func (e *tooLongError) plain() string {
	if e.used <= e.size {
		return fmt.Sprintf("This chat has filled the model's memory (%d tokens), so there's no room to write more. Start a new chat, or give the model more memory for conversations in its settings.", e.size)
	}
	return fmt.Sprintf("This conversation no longer fits in the model's memory: it needs %d tokens and there's room for %d. Start a new chat, or give the model more memory for the conversation in its settings.", e.used, e.size)
}

// measure notes on a reply how full the conversation is after what the engine just wrote.
func measure(am *store.Message, res streamResult, r *engine.Runner) {
	if res.prompt > 0 {
		am.CtxUsed, am.CtxSize = res.prompt+res.tokens, r.Context
	}
}

// cutReason says why the engine stopped a reply part-way, or "" if it was finished.
func cutReason(res streamResult, body map[string]any) string {
	if !res.cut {
		return ""
	}
	if limit, ok := body["max_tokens"].(float64); ok && limit > 0 && res.tokens >= int(limit) {
		return store.CutLimit
	}
	return store.CutFull
}

// cutReply is a chat's last message, if it's a reply that was cut off.
func (s *Server) cutReply(chatID string) ([]store.Message, error) {
	history, err := s.St.Messages(chatID)
	if err != nil {
		return nil, fmt.Errorf("couldn't read the chat: %w", err)
	}
	if n := len(history); n == 0 || history[n-1].Role != "assistant" || history[n-1].Cut == "" || history[n-1].Content == "" {
		return nil, errors.New("the last reply in this chat wasn't cut off")
	}
	return history, nil
}

// continueReply writes on from where the chat's last reply was cut off, in the same message.
func (s *Server) continueReply(ctx context.Context, c *store.Chat, mod *store.Model, o replyOpts, emit func(event)) (*store.Message, error) {
	history, err := s.cutReply(c.ID)
	if err != nil {
		return nil, err
	}
	last := history[len(history)-1]
	am := &last
	emit(event{Type: "status", Text: "Waking up " + mod.Name + "…"})
	runner, err := s.ensureShowing(ctx, mod, emit)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("Stopped before " + mod.Name + " finished loading.")
		}
		return nil, err
	}
	defer s.Eng.Use(runner)()

	// The question with what the reply was based on, then the reply so far as the last message.
	body := s.buildRequest(c, mod, fitTranscripts(ctx, runner, history[:len(history)-1]), false, false)
	msgs, _ := body["messages"].([]map[string]any)
	msgs = s.withMemory(msgs, c, o.User, runner)
	if am.Cut != store.CutFull || !fromWeb(am.Sources) { // notes from many pages leave no room either
		withSources(msgs, am.Sources)
	}
	if am.Cut != store.CutFull { // no room for them again when that's why it stopped
		msgs = append(msgs, toolMessages(am.Parts)...)
	}
	body["messages"] = append(msgs, map[string]any{"role": "assistant", "content": am.Content})
	// The thinking is done, and a JSON shape would have to start over from its first bracket.
	body["chat_template_kwargs"] = quickThinking
	delete(body, "response_format")

	// Every page starts this reply over with the words it already had, then sees it grow.
	emit(event{Type: "start", Message: am})
	if am.Reasoning != "" {
		emit(event{Type: "reasoning", Text: am.Reasoning})
	}
	for _, p := range am.Parts {
		if p.Type == "tool" && p.Tool != nil {
			emit(event{Type: "tool", Tool: p.Tool})
		}
	}
	emit(event{Type: "delta", Text: am.Content})

	var content strings.Builder
	content.WriteString(am.Content)
	var guard loopGuard
	streamCtx, end := context.WithCancel(ctx)
	defer end()
	looped := false
	res, err := streamChat(streamCtx, runner.Base(), body, func(kind, text string) {
		s.Eng.Touch(mod.ID)
		if looped || kind == "reasoning" {
			return
		}
		content.WriteString(text)
		emit(event{Type: "delta", Text: text})
		if cut, ok := guard.looping(content.String()); ok {
			cutTo(&content, cut)
			looped = true
			end()
		}
	})
	added := content.Len() > len(am.Content)
	cut := am.Cut
	switch {
	case ctx.Err() != nil:
		// Stopped by the person: keep what was added. It can be continued again.
		err = nil
	case looped:
		content.WriteString(loopNote)
		emit(event{Type: "delta", Text: loopNote})
		cut, err = "", nil
	case err == nil:
		cut = cutReason(res, body)
		if cut != "" && !added {
			err = &tooLongError{used: res.prompt, size: runner.Context}
		}
	}
	measure(am, res, runner)
	var full *tooLongError
	if errors.As(err, &full) {
		am.CtxUsed, am.CtxSize, cut = full.used, full.size, store.CutFull
		err = errors.New(full.plain())
	}
	am.Cut = cut
	am.Tokens += res.tokens
	if res.tps > 0 {
		am.TPS = res.tps
	}
	if cut == "" && err == nil && !looped && fromWeb(am.Sources) {
		list := sourceList(content.String(), am.Sources) // a report ends with its web pages
		content.WriteString(list)
		emit(event{Type: "delta", Text: list})
	}
	setReplyText(am, content.String())
	if saveErr := s.St.UpdateMessage(am); saveErr != nil {
		Logf("saving a reply: %v", saveErr)
		if err == nil {
			err = saveErr
		}
	}
	if err != nil {
		return am, err
	}
	emit(event{Type: "done", Message: am, Text: c.Title})
	return am, nil
}

// setReplyText replaces a reply's words, in its parts too when it used tools.
func setReplyText(am *store.Message, text string) {
	added, grown := strings.CutPrefix(text, am.Content)
	am.Content = text
	if len(am.Parts) == 0 {
		return
	}
	if last := &am.Parts[len(am.Parts)-1]; last.Type == "text" {
		if grown {
			last.Text += added
		} else {
			last.Text = text
		}
	}
}

// toolMessages gives the model back what its tools found for a reply, as when it was first written.
func toolMessages(parts []store.Part) []map[string]any {
	var out []map[string]any
	for _, p := range parts {
		if p.Type != "tool" || p.Tool == nil {
			continue
		}
		t := p.Tool
		out = append(out,
			map[string]any{"role": "assistant", "content": "", "tool_calls": []map[string]any{
				{"id": t.ID, "type": "function", "function": map[string]any{"name": t.Name, "arguments": t.Args}}}},
			map[string]any{"role": "tool", "tool_call_id": t.ID, "content": toolResultForModel(t)})
	}
	return out
}
