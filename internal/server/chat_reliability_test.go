// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestStreamChatCompletion(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  string
		want error
	}{
		{"done marker", "data: [DONE]\n\n", nil},
		{"finish reason", "data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\n", nil},
		{"early EOF", "", io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n", tc.end)
			}))
			defer engine.Close()

			var reply strings.Builder
			_, err := streamChat(context.Background(), engine.URL, nil, func(kind, text string) {
				if kind == "delta" {
					reply.WriteString(text)
				}
			})
			if !errors.Is(err, tc.want) || reply.String() != "hello" {
				t.Fatalf("reply = %q, error = %v; want hello and %v", reply.String(), err, tc.want)
			}
		})
	}
}

func TestAskResultsKeepPendingAndRecentAnswers(t *testing.T) {
	var asks askResults
	pending, _ := asks.begin("pending")
	recent, _ := asks.begin("recent")
	recent.finish(http.StatusOK, "answer")
	expired, _ := asks.begin("expired")
	expired.finishedAt = time.Now().Add(-16 * time.Minute)
	close(expired.done)

	asks.begin("another")
	if retry, fresh := asks.begin("pending"); fresh || retry != pending {
		t.Fatal("retry replaced the pending question")
	}
	if asks.get("recent") != recent || asks.get("expired") != nil {
		t.Fatal("completed answers should expire 15 minutes after completion")
	}
}

// Two chats with different models: a message in the second waits for the reply in the first, which
// is written to the end, and so does loading a model from the menu.
func TestReplyGoesOnWhileAnotherModelIsWanted(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	first := h.addModel(t)
	for _, id := range []string{"second", "third"} {
		p := filepath.Join(h.dir, id+".gguf")
		os.WriteFile(p, []byte("GGUF fake model"), 0o644)
		if err := h.st.SaveModel(&store.Model{ID: id, Name: id, Source: "file", Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	var a, b store.Chat
	admin.do("POST", "/api/chats", map[string]string{"model": first}, &a)
	admin.do("POST", "/api/chats", map[string]string{"model": "second"}, &b)

	var wg sync.WaitGroup
	defer wg.Wait()
	writing := make(chan struct{})
	var once sync.Once
	var answerA, answerB []event
	wg.Go(func() {
		answerA = admin.stream(a.ID, map[string]any{"content": "talk slowly"}, func(e event) {
			if e.Type == "delta" {
				once.Do(func() { close(writing) })
			}
		})
	})
	<-writing
	wg.Go(func() { answerB = admin.stream(b.ID, map[string]any{"content": "hello"}, nil) })
	// It loads after the replies, or gives way to the second chat if it got in before it.
	wg.Go(func() { admin.do("POST", "/api/models/third/load", nil, nil) })
	wg.Wait()
	for what, got := range map[string][]event{"THE END": answerA, "hello": answerB} {
		if len(got) == 0 {
			t.Fatalf("no reply with %q", what)
		}
		last := got[len(got)-1]
		if last.Type != "done" || last.Message == nil || !strings.Contains(last.Message.Content, what) {
			t.Errorf("the reply with %q ended with %+v", what, last)
		}
	}
	waited := false
	for _, e := range answerB {
		waited = waited || strings.HasPrefix(e.Text, "Waiting for another reply")
	}
	if !waited {
		t.Error("the second chat didn't say what it was waiting for")
	}
}
