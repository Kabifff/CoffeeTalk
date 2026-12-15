// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
)

// The official MCP Registry (registry.modelcontextprotocol.io) lists thousands of tool servers
// with how to run them. CoffeeTalk searches it and turns each entry into the same kind of
// one-click setup as its own presets: a web address with any headers, or an npm, PyPI, NuGet or
// Docker package with its settings.

// RegistryURL is where the registry's API lives. (A variable so tests can use their own.)
var RegistryURL = "https://registry.modelcontextprotocol.io"

// CatRegistry is the category of tool servers found in the registry.
const CatRegistry = "From the MCP Registry"

// RegistryEntry is one tool server found in the registry.
type RegistryEntry struct {
	ID       string   `json:"id"` // the registry's name for it, like io.github.owner/server
	Name     string   `json:"name"`
	About    string   `json:"about"`
	Version  string   `json:"version"`
	Homepage string   `json:"homepage,omitempty"`
	Options  []Preset `json:"options"`        // ways to add it, best first
	Note     string   `json:"note,omitempty"` // why it can't be added with one click, if it can't
}

// RegistryPage is a page of search results.
type RegistryPage struct {
	Servers []RegistryEntry `json:"servers"`
	Next    string          `json:"next,omitempty"`
}

type regInput struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	IsRequired  bool              `json:"isRequired"`
	IsSecret    bool              `json:"isSecret"`
	Value       string            `json:"value"`
	Default     string            `json:"default"`
	Placeholder string            `json:"placeholder"`
	ValueHint   string            `json:"valueHint"`
	Type        string            `json:"type"` // positional or named (arguments)
	Variables   map[string]regVar `json:"variables"`
}

type regVar struct {
	Description string `json:"description"`
	IsRequired  bool   `json:"isRequired"`
	IsSecret    bool   `json:"isSecret"`
	Default     string `json:"default"`
	Placeholder string `json:"placeholder"`
}

type regServer struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Version     string `json:"version"`
	WebsiteURL  string `json:"websiteUrl"`
	Repository  struct {
		URL string `json:"url"`
	} `json:"repository"`
	Packages []struct {
		RegistryType string `json:"registryType"`
		Identifier   string `json:"identifier"`
		Version      string `json:"version"`
		RuntimeHint  string `json:"runtimeHint"`
		Transport    struct {
			Type string `json:"type"`
		} `json:"transport"`
		PackageArguments     []regInput `json:"packageArguments"`
		EnvironmentVariables []regInput `json:"environmentVariables"`
	} `json:"packages"`
	Remotes []struct {
		Type      string            `json:"type"`
		URL       string            `json:"url"`
		Headers   []regInput        `json:"headers"`
		Variables map[string]regVar `json:"variables"`
	} `json:"remotes"`
}

var (
	regMu    sync.Mutex
	regCache = map[string]regCached{}
)

type regCached struct {
	page RegistryPage
	at   time.Time
}

var regClient = &http.Client{Timeout: 20 * time.Second}

// SearchRegistry looks up tool servers in the MCP Registry. cursor continues from an earlier page.
func SearchRegistry(ctx context.Context, q, cursor string) (RegistryPage, error) {
	key := q + "\x00" + cursor
	regMu.Lock()
	if c, ok := regCache[key]; ok && time.Since(c.at) < 30*time.Minute {
		regMu.Unlock()
		return c.page, nil
	}
	regMu.Unlock()
	v := url.Values{"version": {"latest"}, "limit": {"30"}}
	if q = strings.TrimSpace(q); q != "" {
		v.Set("search", q)
	}
	if cursor != "" {
		v.Set("cursor", cursor)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, RegistryURL+"/v0/servers?"+v.Encode(), nil)
	req.Header.Set("User-Agent", download.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := regClient.Do(req)
	if err != nil {
		return RegistryPage{}, fmt.Errorf("couldn't reach the MCP Registry: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RegistryPage{}, fmt.Errorf("the MCP Registry answered %s", resp.Status)
	}
	var raw struct {
		Servers []struct {
			Server regServer                  `json:"server"`
			Meta   map[string]json.RawMessage `json:"_meta"`
		} `json:"servers"`
		Metadata struct {
			NextCursor string `json:"nextCursor"`
		} `json:"metadata"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return RegistryPage{}, fmt.Errorf("the MCP Registry sent something CoffeeTalk couldn't read: %w", err)
	}
	page := RegistryPage{Servers: []RegistryEntry{}, Next: raw.Metadata.NextCursor}
	for _, s := range raw.Servers {
		var official struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(s.Meta["io.modelcontextprotocol.registry/official"], &official)
		if official.Status != "" && official.Status != "active" {
			continue // deprecated or removed
		}
		page.Servers = append(page.Servers, FromRegistry(s.Server))
	}
	regMu.Lock()
	if len(regCache) > 200 {
		regCache = map[string]regCached{}
	}
	regCache[key] = regCached{page, time.Now()}
	regMu.Unlock()
	return page, nil
}

var placeholder = regexp.MustCompile(`\{([A-Za-z0-9_.-]+)\}`)

// inputKey makes a name usable as a {placeholder}.
func inputKey(s string) string {
	s = strings.ToLower(badName.ReplaceAllString(s, "_"))
	return strings.Trim(strings.ReplaceAll(s, "-", "_"), "_")
}

// FromRegistry turns a registry entry into one-click setups.
func FromRegistry(s regServer) RegistryEntry {
	e := RegistryEntry{ID: s.Name, Name: s.Title, About: strings.TrimSpace(s.Description), Version: s.Version, Homepage: s.WebsiteURL}
	if e.Homepage == "" {
		e.Homepage = s.Repository.URL
	}
	if e.Name == "" {
		e.Name = s.Name
		if i := strings.LastIndex(e.Name, "/"); i >= 0 {
			e.Name = e.Name[i+1:]
		}
		e.Name = strings.ReplaceAll(strings.ReplaceAll(e.Name, "-", " "), "_", " ")
		if e.Name != "" {
			e.Name = strings.ToUpper(e.Name[:1]) + e.Name[1:]
		}
	}
	base := func(n int) Preset {
		return Preset{ID: "registry:" + s.Name, Name: e.Name, Emoji: "🧩", About: e.About, Homepage: e.Homepage, Category: CatRegistry,
			License: "See its page"}
	}
	var unsupported []string
	for _, r := range s.Remotes {
		if r.Type != "streamable-http" && r.Type != "sse" && r.Type != "http" {
			continue
		}
		p := base(len(e.Options))
		p.Transport = "http"
		ask := newAsker(&p)
		p.URL = ask.fill(r.URL, r.Variables, false)
		for _, h := range r.Headers {
			val := h.Value
			if val == "" {
				val = "{" + inputKey(h.Name) + "}"
				ask.add(inputKey(h.Name), h.Name, h.Description, h.Placeholder, h.IsSecret || isSecretName(h.Name), !h.IsRequired, h.Default)
			}
			if p.Headers == nil {
				p.Headers = map[string]string{}
			}
			p.Headers[h.Name] = ask.fill(val, h.Variables, h.IsSecret || isSecretName(h.Name))
		}
		e.Options = append(e.Options, p)
	}
	for _, pk := range s.Packages {
		if t := pk.Transport.Type; t != "" && t != "stdio" {
			unsupported = append(unsupported, "a "+pk.RegistryType+" package that runs as its own web server")
			continue
		}
		p := base(len(e.Options))
		p.Transport = "stdio"
		ask := newAsker(&p)
		var args []string
		switch pk.RegistryType {
		case "npm":
			spec := pk.Identifier
			if pk.Version != "" {
				spec += "@" + pk.Version
			}
			p.Command, args = "npx", []string{"-y", spec}
		case "pypi":
			spec := pk.Identifier
			if pk.Version != "" {
				spec += "@" + pk.Version
			}
			p.Command, args = "uvx", []string{spec}
		case "nuget":
			spec := pk.Identifier
			if pk.Version != "" {
				spec += "@" + pk.Version
			}
			p.Command, args = "dnx", []string{spec, "--yes"}
		case "oci":
			p.Command, args = "docker", []string{"run", "-i", "--rm"}
			for _, ev := range pk.EnvironmentVariables {
				args = append(args, "-e", ev.Name)
			}
		default:
			unsupported = append(unsupported, "a "+pk.RegistryType+" package")
			continue
		}
		var tail []string
		for _, a := range pk.PackageArguments {
			val := a.Value
			if val == "" {
				val = a.Default
			}
			if val == "" {
				if !a.IsRequired {
					continue
				}
				k := inputKey(a.Name + a.ValueHint)
				if k == "" {
					k = fmt.Sprintf("arg%d", len(tail)+1)
				}
				ask.add(k, firstNonEmpty(a.Name, a.ValueHint, k), a.Description, a.Placeholder, a.IsSecret, false, "")
				val = "{" + k + "}"
			} else {
				val = ask.fill(val, a.Variables, a.IsSecret)
			}
			if a.Type == "named" && a.Name != "" {
				tail = append(tail, a.Name)
			}
			tail = append(tail, val)
		}
		if pk.RegistryType == "oci" {
			img := pk.Identifier
			if pk.Version != "" && !strings.Contains(img[strings.LastIndex(img, "/")+1:], ":") {
				img += ":" + pk.Version
			}
			args = append(args, img)
		}
		p.Args = append(args, tail...)
		for _, ev := range pk.EnvironmentVariables {
			val := ev.Value
			if val == "" {
				val = ev.Default
			}
			if val == "" {
				k := inputKey(ev.Name)
				ask.add(k, ev.Name, ev.Description, ev.Placeholder, ev.IsSecret || isSecretName(ev.Name), !ev.IsRequired, "")
				val = "{" + k + "}"
			} else {
				val = ask.fill(val, ev.Variables, ev.IsSecret)
			}
			if p.Env == nil {
				p.Env = map[string]string{}
			}
			p.Env[ev.Name] = val
		}
		e.Options = append(e.Options, p)
	}
	if len(e.Options) == 0 {
		e.Options = []Preset{}
		switch {
		case len(unsupported) > 0:
			e.Note = "It comes as " + strings.Join(unsupported, " or ") + ", which CoffeeTalk can't set up with one click. Its page explains how to run it; then add it as your own server."
		default:
			e.Note = "The registry doesn't say how to run it. Its page may explain; then add it as your own server."
		}
	}
	return e
}

// asker collects the questions (inputs) a setup needs.
type asker struct {
	p    *Preset
	seen map[string]bool
}

func newAsker(p *Preset) *asker { return &asker{p: p, seen: map[string]bool{}} }

func (a *asker) add(key, label, help, ph string, secret, optional bool, def string) {
	if key == "" || a.seen[key] || key == "data" {
		return
	}
	a.seen[key] = true
	if label == "" {
		label = key
	}
	if len([]rune(help)) > 240 {
		help = string([]rune(help)[:240]) + "…"
	}
	a.p.Inputs = append(a.p.Inputs, Input{Key: key, Label: label, Help: help, Placeholder: ph, Secret: secret, Optional: optional, Default: def})
}

// fill turns the registry's {variables} into CoffeeTalk's {inputs}, asking for each.
func (a *asker) fill(val string, vars map[string]regVar, secret bool) string {
	return placeholder.ReplaceAllStringFunc(val, func(m string) string {
		name := m[1 : len(m)-1]
		k := inputKey(name)
		v := vars[name]
		a.add(k, name, v.Description, v.Placeholder, secret || v.IsSecret || isSecretName(name), false, v.Default)
		return "{" + k + "}"
	})
}

func isSecretName(s string) bool {
	s = strings.ToLower(s)
	for _, w := range []string{"key", "token", "secret", "password", "authorization", "auth"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func firstNonEmpty(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}
