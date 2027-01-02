// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBuildAndParseProviders(t *testing.T) {
	c := NewClient()

	// Claude request & response + cached token accounting
	call, err := c.BuildRequest(Request{
		Provider: ProviderClaude, Model: "claude-sonnet-4-5", Key: "sk-ant-test",
		System: "Be brief", Turns: []Turn{{Role: "user", Content: "Hi"}}, MaxTokens: 512,
	})
	if err != nil {
		t.Fatalf("claude build: %v", err)
	}
	if call.Headers["x-api-key"] != "sk-ant-test" || call.Headers["anthropic-version"] != "2023-06-01" {
		t.Fatalf("bad claude headers: %v", call.Headers)
	}
	claudeResp := []byte(`{"content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"Hello!"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"cache_creation_input_tokens":5,"cache_read_input_tokens":20,"output_tokens":7}}`)
	text, err := ParseResponse(ProviderClaude, claudeResp)
	if err != nil || text != "Hello!" {
		t.Fatalf("claude parse = %q, %v", text, err)
	}
	tok := ParseTokens(ProviderClaude, claudeResp)
	if tok == nil || *tok.Input != 35 || *tok.Output != 7 {
		t.Fatalf("claude tokens = %+v", tok)
	}

	// ChatGPT Responses API (must set store: false)
	call, err = c.BuildRequest(Request{
		Provider: ProviderChatGPT, Model: "gpt-4o-mini", Key: "sk-openai-test",
		System: "Be brief", Turns: []Turn{{Role: "user", Content: "Hi"}},
	})
	if err != nil {
		t.Fatalf("chatgpt build: %v", err)
	}
	if !strings.Contains(string(call.Body), `"store":false`) {
		t.Fatalf("expected store:false in openai body: %s", call.Body)
	}
	gptResp := []byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"Hey there"}]}],"usage":{"input_tokens":12,"output_tokens":4}}`)
	text, err = ParseResponse(ProviderChatGPT, gptResp)
	if err != nil || text != "Hey there" {
		t.Fatalf("gpt parse = %q, %v", text, err)
	}

	// Gemini skips thought parts from spoken text, includes thoughtsTokenCount in output billing
	gemResp := []byte(`{"candidates":[{"content":{"parts":[{"text":"hidden plan","thought":true},{"text":"Visible answer"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":15,"candidatesTokenCount":9,"thoughtsTokenCount":50}}`)
	text, err = ParseResponse(ProviderGemini, gemResp)
	if err != nil || text != "Visible answer" {
		t.Fatalf("gemini parse = %q, %v", text, err)
	}
	tok = ParseTokens(ProviderGemini, gemResp)
	if tok == nil || *tok.Input != 15 || *tok.Output != 59 {
		t.Fatalf("gemini tokens = %+v", tok)
	}
}

func TestRequestStringRedactsKey(t *testing.T) {
	r := Request{Provider: ProviderClaude, Model: "claude-3-5", Key: "super-secret-key"}
	if strings.Contains(r.String(), "super-secret-key") {
		t.Fatalf("key leaked into String(): %s", r.String())
	}
}

func TestRedirectsBlockedAndRetryWorks(t *testing.T) {
	// Redirect must be refused so keys cannot leak.
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.invalid/", http.StatusFound)
	}))
	defer redir.Close()
	c := NewClient()
	c.BaseURLs = map[string]string{ProviderChatGPT: redir.URL}
	if _, err := c.ListModels(context.Background(), ProviderChatGPT, "k"); err == nil {
		t.Fatal("expected redirect to fail")
	}

	// Single retry on 429 succeeds on second try.
	var hits atomic.Int32
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"slow down"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": "gpt-4o-mini"},
				{"id": "text-embedding-3-small"},
				{"id": "whisper-1"},
			},
		})
	}))
	defer flaky.Close()
	c.BaseURLs[ProviderChatGPT] = flaky.URL
	c.Wait = func(context.Context, time.Duration) error { return nil }
	models, err := c.ListModels(context.Background(), ProviderChatGPT, "k")
	if err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if hits.Load() != 2 || len(models) != 1 || models[0].ID != "gpt-4o-mini" {
		t.Fatalf("unexpected retry result: hits=%d models=%+v", hits.Load(), models)
	}
}

func TestUsageLimitsAndCost(t *testing.T) {
	u := NewUsageMonth("2026-12")
	in, out := int64(500_000), int64(250_000)
	for range 8 {
		u = u.Started(ProviderClaude)
	}
	u = u.Finished(ProviderClaude, &Tokens{Input: &in, Output: &out}, true)
	prices := map[string]Price{ProviderClaude: {Input: 3.0, Output: 15.0}}
	// Cost = 0.5*3 + 0.25*15 = 1.5 + 3.75 = $5.25
	cost, ok := u.EstimatedCost(prices)
	if !ok || cost < 5.24 || cost > 5.26 {
		t.Fatalf("cost = %.4f ok=%v", cost, ok)
	}
	limits := Limits{Requests: 10, Dollars: 10.0}
	if !u.NearLimit(limits, prices) {
		t.Fatal("expected NearLimit at 8/10 requests")
	}
	if msg := u.Refusal(limits, prices); msg != "" {
		t.Fatalf("unexpected refusal: %s", msg)
	}
	limits.Dollars = 5.0
	if msg := u.Refusal(limits, prices); !strings.Contains(msg, "$5.00") {
		t.Fatalf("expected dollar refusal, got %q", msg)
	}
}

func TestChooseRoute(t *testing.T) {
	// Private mode always blocks cloud and uses local.
	r := ChooseRoute("hello", RouteSituation{
		Preferred: ProviderClaude, HasLocal: true, ReadyCloud: []string{ProviderClaude}, Online: true, PrivateOnly: true,
	})
	if r.Kind != RouteLocal || r.Reason != "Private mode is on" {
		t.Fatalf("private mode route = %+v", r)
	}

	// Keyword "privately" refuses when no local model exists (never leaks to cloud).
	r = ChooseRoute("privately summarize my medical note", RouteSituation{
		HasLocal: false, ReadyCloud: []string{ProviderClaude}, Online: true,
	})
	if r.Kind != RouteNobody {
		t.Fatalf("expected refusal when private requested without local: %+v", r)
	}

	// "how do offline maps work" is NOT a private trigger (middle of sentence).
	if WantsPrivate("how do offline maps work") {
		t.Fatal("middle-of-sentence offline should not trigger private")
	}

	// Compare trigger selects Everyone when >1 ready & under budget.
	r = ChooseRoute("compare answers on fusion power", RouteSituation{
		HasLocal: true, ReadyCloud: []string{ProviderGemini}, Online: true,
	})
	if r.Kind != RouteEveryone {
		t.Fatalf("expected RouteEveryone, got %+v", r)
	}

	// Over budget falls back to local with fallback=true.
	r = ChooseRoute("tell me a joke", RouteSituation{
		Preferred: ProviderClaude, HasLocal: true, ReadyCloud: []string{ProviderClaude}, Online: true, OverBudget: true,
	})
	if r.Kind != RouteLocal || !r.Fallback {
		t.Fatalf("expected local fallback, got %+v", r)
	}
}

func TestPromptsAndCloudModelID(t *testing.T) {
	p, m, ok := ParseCloudModel(FormatCloudModel(ProviderGemini, "gemini-2.5-flash"))
	if !ok || p != ProviderGemini || m != "gemini-2.5-flash" {
		t.Fatalf("ParseCloudModel failed: %v %v %v", p, m, ok)
	}
	cmp := ComparePrompt("Why is the sky blue?", []RoundtableAnswer{{Name: "Local", Text: "Rayleigh scattering."}, {Name: "Claude", Text: "Short wavelengths scatter more."}})
	if !strings.Contains(cmp, `"""`) || !strings.Contains(cmp, "Local answered:") {
		t.Fatalf("unexpected compare prompt: %s", cmp)
	}
	turn := DebateTurnPrompt("Remote work", DebateSide(1), []Statement{{Speaker: "A", Side: "in favor", Text: "No commute."}})
	if !strings.Contains(turn, "against") || !strings.Contains(turn, "No commute.") {
		t.Fatalf("unexpected debate turn: %s", turn)
	}
}

func TestTrimTurnsAndLocalUsage(t *testing.T) {
	turns := []Turn{
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "reply1"},
		{Role: "user", Content: "second"},
		{Role: "assistant", Content: "reply2"},
		{Role: "user", Content: "latest"},
	}
	if got := TrimTurns(turns, 0, 24000); len(got) != 1 || got[0].Content != "latest" {
		t.Fatalf("maxPrior=0 got %+v", got)
	}
	if got := TrimTurns(turns, 2, 24000); len(got) != 3 || got[0].Content != "second" || got[2].Content != "latest" {
		t.Fatalf("maxPrior=2 got %+v", got)
	}
	// Character cap drops older turns while preserving latest.
	longTurns := []Turn{
		{Role: "user", Content: strings.Repeat("a", 15000)},
		{Role: "assistant", Content: strings.Repeat("b", 15000)},
		{Role: "user", Content: "final question"},
	}
	if got := TrimTurns(longTurns, 12, 20000); len(got) != 2 || got[0].Role != "assistant" || got[1].Content != "final question" {
		t.Fatalf("char cap got %+v", got)
	}

	// Local usage never counts toward PaidRequests, and unreported answers are tracked.
	u := NewUsageMonth("2026-12").Started("local").Finished("local", nil, true)
	u = u.Started(ProviderClaude).Finished(ProviderClaude, nil, true)
	if u.PaidRequests() != 1 || u.LocalUse().Answered() != 1 || u.UnreportedTotal() != 1 {
		t.Fatalf("unexpected usage summary: paid=%d local=%+v unreported=%d", u.PaidRequests(), u.LocalUse(), u.UnreportedTotal())
	}
}
