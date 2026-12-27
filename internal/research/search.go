// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package research searches the web and reads pages for CoffeeTalk's research reports.
package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Where searches go. Variables so tests can point them at a pretend server.
var (
	DuckDuckGoLite = "https://lite.duckduckgo.com/lite/"
	DuckDuckGoHTML = "https://html.duckduckgo.com/html/"
	Wikipedia      = "https://en.wikipedia.org/w/api.php"
)

const agent = "CoffeeTalk (https://github.com/Kabifff/CoffeeTalk)"

var searchClient = &http.Client{Timeout: 20 * time.Second}

// Result is one page a search found.
type Result struct {
	Title string
	URL   string
}

// ErrBusy means the search engine wants to check that a person is searching.
var ErrBusy = errors.New("the search engine is turning away searches right now")

// Search looks something up with DuckDuckGo, which needs no account. When DuckDuckGo turns the
// search away, Wikipedia is searched instead. An empty list means nothing was found.
func Search(ctx context.Context, query string) ([]Result, error) {
	var firstErr error
	for _, base := range []string{DuckDuckGoLite, DuckDuckGoHTML} {
		out, err := duckDuckGo(ctx, base, query)
		if err == nil {
			return out, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if out, err := wikipedia(ctx, query); err == nil && len(out) > 0 {
		return out, nil
	}
	return nil, firstErr
}

func get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", agent)
	resp, err := searchClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach the search engine: %w", err)
	}
	defer resp.Body.Close()
	// DuckDuckGo answers 202 with a puzzle when it takes the search for a robot's.
	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrBusy
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the search engine answered %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func duckDuckGo(ctx context.Context, base, query string) ([]Result, error) {
	body, err := get(ctx, base+"?"+url.Values{"q": {query}}.Encode())
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	var out []Result
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		class := " " + attr(n, "class") + " "
		if !strings.Contains(class, " result-link ") && !strings.Contains(class, " result__a ") {
			continue
		}
		if u := resultURL(attr(n, "href")); u != "" {
			out = append(out, Result{Title: oneLine(textOf(n)), URL: u})
		}
	}
	return out, nil
}

// resultURL is the page a DuckDuckGo result leads to, or "" for ads and its own pages.
func resultURL(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if to := u.Query().Get("uddg"); to != "" {
		if u, err = url.Parse(to); err != nil {
			return ""
		}
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "http" && u.Scheme != "https" || host == "" || host == "duckduckgo.com" || strings.HasSuffix(host, ".duckduckgo.com") {
		return ""
	}
	return u.String()
}

func wikipedia(ctx context.Context, query string) ([]Result, error) {
	body, err := get(ctx, Wikipedia+"?"+url.Values{"action": {"query"}, "list": {"search"}, "srsearch": {query}, "srlimit": {"5"}, "format": {"json"}}.Encode())
	if err != nil {
		return nil, err
	}
	var r struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	var out []Result
	for _, p := range r.Query.Search {
		out = append(out, Result{Title: p.Title + " - Wikipedia", URL: "https://en.wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(p.Title, " ", "_"))})
	}
	return out, nil
}

var (
	labelledURL = regexp.MustCompile(`(?i)\b(?:url|link)"?\s*:\s*"?(https?://[^\s"'<>\\]+)`)
	anyURL      = regexp.MustCompile(`https?://[^\s"'<>\\)\]]+`)
)

// ResultsIn finds the pages listed in the text a search tool gave back. Every tool words its answer
// in its own way, but nearly all label the address ("URL: …" or "url": "…").
func ResultsIn(text string) []Result {
	var out []Result
	for _, m := range labelledURL.FindAllStringSubmatch(text, -1) {
		out = append(out, Result{URL: strings.TrimRight(m[1], ".,;")})
	}
	if len(out) == 0 {
		for _, u := range anyURL.FindAllString(text, -1) {
			out = append(out, Result{URL: strings.TrimRight(u, ".,;")})
		}
	}
	return out
}

// Key is the same for addresses that lead to the same page, so it's read once.
func Key(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(k, "utm_") || k == "fbclid" || k == "gclid" || k == "msclkid" {
			q.Del(k)
		}
	}
	key := Host(address) + strings.TrimRight(u.EscapedPath(), "/")
	if len(q) > 0 {
		key += "?" + q.Encode()
	}
	return key
}

// Host is the website an address is on, without "www.".
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}
