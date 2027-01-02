// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package cloud talks to optional bring-your-own-key cloud AI providers (Claude, ChatGPT, Gemini),
// tracks monthly token use and spending limits, builds Roundtable and Debate prompts, and chooses
// an assistant with fixed, explainable routing rules.
package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Provider IDs.
const (
	ProviderClaude  = "claude"
	ProviderChatGPT = "chatgpt"
	ProviderGemini  = "gemini"
)

// Providers lists every supported cloud provider in display order.
var Providers = []string{ProviderClaude, ProviderChatGPT, ProviderGemini}

// ProviderName returns the friendly display name for a provider ID.
func ProviderName(id string) string {
	switch id {
	case ProviderClaude:
		return "Claude"
	case ProviderChatGPT:
		return "ChatGPT"
	case ProviderGemini:
		return "Gemini"
	default:
		return id
	}
}

// ValidProvider reports whether id is a supported cloud provider.
func ValidProvider(id string) bool {
	return id == ProviderClaude || id == ProviderChatGPT || id == ProviderGemini
}

// CloudModelPrefix identifies a cloud provider model in CoffeeTalk's model IDs:
// "cloud:<provider>:<modelId>".
const CloudModelPrefix = "cloud:"

// ParseCloudModel splits a "cloud:<provider>:<model>" ID.
func ParseCloudModel(id string) (provider, model string, ok bool) {
	if !strings.HasPrefix(id, CloudModelPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(id, CloudModelPrefix)
	p, m, found := strings.Cut(rest, ":")
	if !found || !ValidProvider(p) || !validModelID.MatchString(m) {
		return "", "", false
	}
	return p, m, true
}

// FormatCloudModel builds a "cloud:<provider>:<model>" ID.
func FormatCloudModel(provider, model string) string {
	return CloudModelPrefix + provider + ":" + model
}

// Turn is one message in a conversation sent to a cloud provider.
type Turn struct {
	Role    string `json:"role"` // "user" or "assistant"
	Content string `json:"content"`
}

// DefaultContextChars is the maximum total character budget sent as prior context to cloud providers.
const DefaultContextChars = 24_000

// TrimTurns keeps the latest message plus at most maxPrior prior messages, trimming oldest prior
// turns until the total character count fits within maxChars (always preserving the latest turn).
func TrimTurns(turns []Turn, maxPrior, maxChars int) []Turn {
	if len(turns) <= 1 {
		return turns
	}
	if maxPrior < 0 {
		maxPrior = 0
	}
	latest := turns[len(turns)-1]
	if maxPrior == 0 {
		return []Turn{latest}
	}
	prior := turns[:len(turns)-1]
	if len(prior) > maxPrior {
		prior = prior[len(prior)-maxPrior:]
	}
	if maxChars <= 0 {
		maxChars = DefaultContextChars
	}
	total := len(latest.Content)
	start := len(prior)
	for i := len(prior) - 1; i >= 0; i-- {
		if total+len(prior[i].Content) > maxChars {
			break
		}
		total += len(prior[i].Content)
		start = i
	}
	out := make([]Turn, 0, len(prior)-start+1)
	out = append(out, prior[start:]...)
	out = append(out, latest)
	return out
}

// Request asks a cloud provider for one answer.
type Request struct {
	Provider  string
	Model     string
	Key       string
	Turns     []Turn
	System    string
	MaxTokens int
}

// String omits the API key so keys never appear in logs or crash reports.
func (r Request) String() string {
	return fmt.Sprintf("cloud.Request(%s, %s)", r.Provider, r.Model)
}

// Tokens holds token counts as reported by a provider. Nil means not reported.
type Tokens struct {
	Input  *int64 `json:"input,omitempty"`
	Output *int64 `json:"output,omitempty"`
}

// Reply is one answer from a cloud provider.
type Reply struct {
	Text   string  `json:"text"`
	Tokens *Tokens `json:"tokens,omitempty"`
}

// NoAnswerError is returned when a provider answered HTTP 200 but produced no usable text
// (for example hitting max_tokens during hidden reasoning or declining for safety). Tokens
// may still be populated because the provider billed for the attempt.
type NoAnswerError struct {
	Message string
	Tokens  *Tokens
}

func (e *NoAnswerError) Error() string { return e.Message }

// ModelInfo describes one chat model offered by a cloud provider.
type ModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var (
	validModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{1,120}$`)
	notForChat   = regexp.MustCompile(`(?i)embed|whisper|tts|dall-e|image|moderation|realtime|audio|transcribe|sora|babbage|davinci|veo|imagen|aqa`)
)

// Call is an outbound HTTP request built by Protocol.
type Call struct {
	URL     string
	Headers map[string]string
	Body    []byte
}

// Client talks to Claude, ChatGPT, and Gemini over HTTPS without following redirects.
type Client struct {
	HTTP *http.Client
	// BaseURLs optionally overrides provider endpoints for unit tests.
	BaseURLs map[string]string
	// Wait optionally overrides retry sleeping in unit tests.
	Wait func(ctx context.Context, d time.Duration) error
}

// NewClient returns a cloud HTTP client that never follows redirects (so API keys can never be forwarded).
func NewClient() *Client {
	return &Client{
		HTTP: &http.Client{
			Timeout: 95 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("redirects are not allowed")
			},
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return NewClient().HTTP
}

func (c *Client) baseURL(provider string) string {
	if c != nil && c.BaseURLs != nil && c.BaseURLs[provider] != "" {
		return strings.TrimRight(c.BaseURLs[provider], "/")
	}
	switch provider {
	case ProviderClaude:
		return "https://api.anthropic.com"
	case ProviderChatGPT:
		return "https://api.openai.com"
	case ProviderGemini:
		return "https://generativelanguage.googleapis.com"
	default:
		return ""
	}
}

// Headers returns the authentication headers for provider.
func Headers(provider, key string) (map[string]string, error) {
	switch provider {
	case ProviderClaude:
		return map[string]string{
			"x-api-key":         key,
			"anthropic-version": "2023-06-01",
		}, nil
	case ProviderChatGPT:
		return map[string]string{
			"Authorization": "Bearer " + key,
		}, nil
	case ProviderGemini:
		return map[string]string{
			"x-goog-api-key": key,
		}, nil
	default:
		return nil, fmt.Errorf("%s has no supported API", ProviderName(provider))
	}
}

// BuildRequest builds the provider-specific HTTP call for a chat turn.
func (c *Client) BuildRequest(r Request) (Call, error) {
	if !ValidProvider(r.Provider) {
		return Call{}, fmt.Errorf("%s has no supported API", ProviderName(r.Provider))
	}
	if !validModelID.MatchString(r.Model) {
		return Call{}, errors.New("that model ID doesn't look right")
	}
	if len(r.Turns) == 0 {
		return Call{}, errors.New("the question was empty")
	}
	maxTok := r.MaxTokens
	if maxTok <= 0 {
		maxTok = 1024
	}
	if maxTok < 256 {
		maxTok = 256
	}
	if maxTok > 8192 {
		maxTok = 8192
	}
	hdrs, err := Headers(r.Provider, r.Key)
	if err != nil {
		return Call{}, err
	}
	base := c.baseURL(r.Provider)
	var url string
	var payload map[string]any

	switch r.Provider {
	case ProviderClaude:
		url = base + "/v1/messages"
		msgs := make([]map[string]string, 0, len(r.Turns))
		for _, t := range r.Turns {
			msgs = append(msgs, map[string]string{"role": t.Role, "content": t.Content})
		}
		payload = map[string]any{
			"model":      r.Model,
			"max_tokens": maxTok,
			"messages":   msgs,
		}
		if strings.TrimSpace(r.System) != "" {
			payload["system"] = r.System
		}
	case ProviderChatGPT:
		url = base + "/v1/responses"
		msgs := make([]map[string]string, 0, len(r.Turns))
		for _, t := range r.Turns {
			msgs = append(msgs, map[string]string{"role": t.Role, "content": t.Content})
		}
		payload = map[string]any{
			"model":             r.Model,
			"max_output_tokens": maxTok,
			"input":             msgs,
			"store":             false,
		}
		if strings.TrimSpace(r.System) != "" {
			payload["instructions"] = r.System
		}
	case ProviderGemini:
		url = base + "/v1beta/models/" + r.Model + ":generateContent"
		contents := make([]map[string]any, 0, len(r.Turns))
		for _, t := range r.Turns {
			role := "user"
			if t.Role == "assistant" {
				role = "model"
			}
			contents = append(contents, map[string]any{
				"role":  role,
				"parts": []map[string]string{{"text": t.Content}},
			})
		}
		payload = map[string]any{
			"contents":         contents,
			"generationConfig": map[string]any{"maxOutputTokens": maxTok},
		}
		if strings.TrimSpace(r.System) != "" {
			payload["systemInstruction"] = map[string]any{
				"parts": []map[string]string{{"text": r.System}},
			}
		}
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return Call{}, err
	}
	return Call{URL: url, Headers: hdrs, Body: b}, nil
}

// BuildModelsCall builds the provider-specific model listing call (which also tests the API key for free).
func (c *Client) BuildModelsCall(provider, key string) (Call, error) {
	hdrs, err := Headers(provider, key)
	if err != nil {
		return Call{}, err
	}
	base := c.baseURL(provider)
	var url string
	switch provider {
	case ProviderClaude:
		url = base + "/v1/models?limit=100"
	case ProviderChatGPT:
		url = base + "/v1/models"
	case ProviderGemini:
		url = base + "/v1beta/models?pageSize=200"
	}
	return Call{URL: url, Headers: hdrs}, nil
}

// ParseResponse extracts the visible reply text (skipping hidden reasoning).
func ParseResponse(provider string, body []byte) (string, error) {
	name := ProviderName(provider)
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("%s sent an unreadable reply", name)
	}
	var text, reason string
	switch provider {
	case ProviderClaude:
		var b strings.Builder
		if arr, ok := raw["content"].([]any); ok {
			for _, item := range arr {
				m, _ := item.(map[string]any)
				if str(m["type"]) == "text" {
					b.WriteString(str(m["text"]))
				}
			}
		}
		text = b.String()
		reason = str(raw["stop_reason"])
	case ProviderChatGPT:
		var b strings.Builder
		if arr, ok := raw["output"].([]any); ok {
			for _, item := range arr {
				m, _ := item.(map[string]any)
				if str(m["type"]) != "message" {
					continue
				}
				if parts, ok := m["content"].([]any); ok {
					for _, p := range parts {
						pm, _ := p.(map[string]any)
						switch str(pm["type"]) {
						case "output_text":
							b.WriteString(str(pm["text"]))
						case "refusal":
							b.WriteString(str(pm["refusal"]))
						}
					}
				}
			}
		}
		text = b.String()
		if inc, ok := raw["incomplete_details"].(map[string]any); ok {
			reason = str(inc["reason"])
		}
	case ProviderGemini:
		var b strings.Builder
		if cands, ok := raw["candidates"].([]any); ok && len(cands) > 0 {
			first, _ := cands[0].(map[string]any)
			if content, ok := first["content"].(map[string]any); ok {
				if parts, ok := content["parts"].([]any); ok {
					for _, p := range parts {
						pm, _ := p.(map[string]any)
						if thought, _ := pm["thought"].(bool); thought {
							continue
						}
						b.WriteString(str(pm["text"]))
					}
				}
			}
			reason = str(first["finishReason"])
		}
		if reason == "" {
			if fb, ok := raw["promptFeedback"].(map[string]any); ok {
				reason = str(fb["blockReason"])
			}
		}
		text = b.String()
	default:
		return "", fmt.Errorf("%s has no supported API", name)
	}
	if strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text), nil
	}
	switch strings.ToLower(reason) {
	case "max_tokens", "max_output_tokens":
		return "", fmt.Errorf("%s used its whole reply limit before answering. Raise the reply length in Settings.", name)
	case "refusal", "safety", "content_filter", "prohibited_content", "blocklist":
		return "", fmt.Errorf("%s declined to answer that.", name)
	default:
		return "", fmt.Errorf("%s sent an empty reply.", name)
	}
}

// ParseTokens reads the provider's token usage report (including cached input and thinking output).
func ParseTokens(provider string, body []byte) *Tokens {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil
	}
	switch provider {
	case ProviderGemini:
		u, ok := raw["usageMetadata"].(map[string]any)
		if !ok {
			return nil
		}
		in := int64Ptr(u, "promptTokenCount")
		cand := int64Ptr(u, "candidatesTokenCount")
		thoughts := int64Ptr(u, "thoughtsTokenCount")
		var out *int64
		if cand != nil {
			v := *cand
			if thoughts != nil {
				v += *thoughts
			}
			out = &v
		} else if thoughts != nil {
			v := *thoughts
			out = &v
		}
		return &Tokens{Input: in, Output: out}
	case ProviderClaude:
		u, ok := raw["usage"].(map[string]any)
		if !ok {
			return nil
		}
		in := int64Ptr(u, "input_tokens")
		if in != nil {
			v := *in
			if c := int64Ptr(u, "cache_creation_input_tokens"); c != nil {
				v += *c
			}
			if c := int64Ptr(u, "cache_read_input_tokens"); c != nil {
				v += *c
			}
			in = &v
		}
		return &Tokens{Input: in, Output: int64Ptr(u, "output_tokens")}
	default:
		u, ok := raw["usage"].(map[string]any)
		if !ok {
			return nil
		}
		return &Tokens{Input: int64Ptr(u, "input_tokens"), Output: int64Ptr(u, "output_tokens")}
	}
}

// ParseModels extracts valid chat models from a provider's model listing response.
func ParseModels(provider string, body []byte) ([]ModelInfo, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("%s sent an unreadable model list", ProviderName(provider))
	}
	var out []ModelInfo
	if provider == ProviderGemini {
		arr, _ := raw["models"].([]any)
		for _, item := range arr {
			m, _ := item.(map[string]any)
			if methods, ok := m["supportedGenerationMethods"].([]any); ok {
				canGen := false
				for _, meth := range methods {
					if str(meth) == "generateContent" {
						canGen = true
						break
					}
				}
				if !canGen {
					continue
				}
			}
			id := strings.TrimPrefix(str(m["name"]), "models/")
			name := strings.TrimSpace(str(m["displayName"]))
			if name == "" {
				name = id
			}
			if validModelID.MatchString(id) && !notForChat.MatchString(id) {
				out = append(out, ModelInfo{ID: id, Name: name})
			}
		}
		return out, nil
	}
	arr, _ := raw["data"].([]any)
	for _, item := range arr {
		m, _ := item.(map[string]any)
		id := str(m["id"])
		name := strings.TrimSpace(str(m["display_name"]))
		if name == "" {
			name = id
		}
		if validModelID.MatchString(id) && !notForChat.MatchString(id) {
			out = append(out, ModelInfo{ID: id, Name: name})
		}
	}
	return out, nil
}

// FailureMessage turns a provider HTTP error into plain, helpful text.
func FailureMessage(provider string, code int, body []byte) string {
	name := ProviderName(provider)
	detail := extractErrorDetail(body)
	switch {
	case code == 401:
		return name + " didn't accept the API key."
	case code == 403:
		return name + " says this key isn't allowed to do that."
	case code == 402:
		return name + " says the account needs credit."
	case code == 404:
		return name + " doesn't offer that model to this key. Choose one with Test and find models."
	case code == 429:
		if detail == "" {
			return name + "'s usage limit was reached. Try again later."
		}
		return name + "'s usage limit was reached: " + detail
	case code >= 500 && code <= 599:
		return name + " is having trouble right now. Try again in a minute."
	case code == 400:
		if strings.Contains(strings.ToLower(detail), "api key") {
			return name + " didn't accept the API key."
		}
		if detail == "" {
			return name + " rejected the request."
		}
		return name + " rejected the request: " + detail
	default:
		if detail == "" {
			return fmt.Sprintf("%s answered with HTTP %d.", name, code)
		}
		return fmt.Sprintf("%s answered with HTTP %d: %s", name, code, detail)
	}
}

// RetryAfter returns how long to wait before the single retry, or 0 if not retryable.
func RetryAfter(code int, retryHeader string) (time.Duration, bool) {
	if code != 429 && code != 500 && code != 502 && code != 503 && code != 529 {
		return 0, false
	}
	retryHeader = strings.TrimSpace(retryHeader)
	if retryHeader == "" {
		return 1500 * time.Millisecond, true
	}
	secs, err := strconv.ParseInt(retryHeader, 10, 64)
	if err != nil {
		return 1500 * time.Millisecond, true
	}
	if secs < 0 || secs > 10 {
		return 0, false
	}
	return time.Duration(secs) * time.Second, true
}

// Ask sends a question to a cloud provider and returns its reply and token counts.
func (c *Client) Ask(ctx context.Context, r Request) (Reply, error) {
	call, err := c.BuildRequest(r)
	if err != nil {
		return Reply{}, err
	}
	body, err := c.send(ctx, r.Provider, call, 90*time.Second)
	if err != nil {
		return Reply{}, err
	}
	tokens := ParseTokens(r.Provider, body)
	text, err := ParseResponse(r.Provider, body)
	if err != nil {
		return Reply{}, &NoAnswerError{Message: err.Error(), Tokens: tokens}
	}
	return Reply{Text: text, Tokens: tokens}, nil
}

// ListModels tests the API key and returns available chat models.
func (c *Client) ListModels(ctx context.Context, provider, key string) ([]ModelInfo, error) {
	call, err := c.BuildModelsCall(provider, key)
	if err != nil {
		return nil, err
	}
	body, err := c.send(ctx, provider, call, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return ParseModels(provider, body)
}

func (c *Client) send(ctx context.Context, provider string, call Call, timeout time.Duration) ([]byte, error) {
	once := func() (int, string, []byte, error) {
		rctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		method := http.MethodGet
		var bodyReader io.Reader
		if len(call.Body) > 0 {
			method = http.MethodPost
			bodyReader = bytes.NewReader(call.Body)
		}
		req, err := http.NewRequestWithContext(rctx, method, call.URL, bodyReader)
		if err != nil {
			return 0, "", nil, err
		}
		if len(call.Body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range call.Headers {
			req.Header.Set(k, v)
		}
		resp, err := c.httpClient().Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		limit := int64(1_000_000)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			limit = 8_000
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		if err != nil {
			return resp.StatusCode, resp.Header.Get("Retry-After"), nil, err
		}
		return resp.StatusCode, resp.Header.Get("Retry-After"), b, nil
	}

	code, retryHdr, body, err := once()
	if err != nil {
		return nil, classifyNetErr(provider, ctx, err)
	}
	if d, ok := RetryAfter(code, retryHdr); ok {
		if err := c.sleep(ctx, d); err != nil {
			return nil, err
		}
		code, _, body, err = once()
		if err != nil {
			return nil, classifyNetErr(provider, ctx, err)
		}
	}
	if code < 200 || code >= 300 {
		return nil, errors.New(FailureMessage(provider, code, body))
	}
	return body, nil
}

func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if c != nil && c.Wait != nil {
		return c.Wait(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func classifyNetErr(provider string, ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return errors.New("There's no internet connection.")
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%s took too long to answer.", ProviderName(provider))
	}
	return fmt.Errorf("The connection to %s failed.", ProviderName(provider))
}

func extractErrorDetail(body []byte) string {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return strings.TrimSpace(string(body))
	}
	if e, ok := raw["error"].(map[string]any); ok {
		if msg := strings.TrimSpace(str(e["message"])); msg != "" {
			return msg
		}
	}
	if msg := strings.TrimSpace(str(raw["error"])); msg != "" {
		return msg
	}
	if msg := strings.TrimSpace(str(raw["message"])); msg != "" {
		return msg
	}
	return ""
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func int64Ptr(m map[string]any, key string) *int64 {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case float64:
		x := int64(n)
		return &x
	case int64:
		x := n
		return &x
	case int:
		x := int64(n)
		return &x
	}
	return nil
}
