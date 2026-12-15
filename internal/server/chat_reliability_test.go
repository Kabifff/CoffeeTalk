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
	"strings"
	"testing"
	"time"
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
