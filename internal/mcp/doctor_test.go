// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPackageArg(t *testing.T) {
	for in, want := range map[string]string{
		"-y @scope/pkg@1.2.3 --flag": "@scope/pkg@1.2.3",
		"--from mcp-for-blender x":   "mcp-for-blender",
		"--python 3.12 kagimcp":      "kagimcp",
		"":                           "",
	} {
		if got := packageArg(strings.Fields(in)); got != want {
			t.Errorf("packageArg(%q) = %q, want %q", in, got, want)
		}
	}
	if npmName("@scope/pkg@1.2.3") != "@scope/pkg" || npmName("pkg") != "pkg" || pyName("awslabs.x@latest") != "awslabs.x" || pyName("pkg==1.0") != "pkg" {
		t.Fatal("package names")
	}
}

func TestExplain(t *testing.T) {
	cases := map[string]string{
		"npm ERR! 404 Not Found - GET https://registry.npmjs.org/nope": "isn't on npm",
		"No solution found when resolving tool dependencies":           "uv couldn't find",
		"Error: BRAVE_API_KEY is not set":                              "BRAVE_API_KEY",
		"listen EADDRINUSE: address already in use :::3000":            "port",
		"401 Unauthorized: invalid api key":                            "key or token",
		"connect ECONNREFUSED 127.0.0.1:5432":                          "isn't running",
	}
	for log, want := range cases {
		_, fix := explain("the server stopped", log)
		if !strings.Contains(fix, want) {
			t.Errorf("for %q the fix %q should mention %q", log, fix, want)
		}
	}
}

func TestDiagnoseAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	m := New(t.TempDir(), false, &memSettings{m: map[string]string{}})
	ctx := context.Background()
	d := Diagnosis{}
	m.checkAddress(ctx, &d, Config{Transport: "http", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer bad"}})
	if last := d.Checks[len(d.Checks)-1]; last.Status != "fail" || last.Name != "Key or token" {
		t.Fatalf("a refused token should be reported: %+v", d.Checks)
	}
	d = Diagnosis{}
	m.checkAddress(ctx, &d, Config{Transport: "http", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer good"}})
	if last := d.Checks[len(d.Checks)-1]; last.Status != "ok" {
		t.Fatalf("a good token should pass: %+v", d.Checks)
	}
	d = Diagnosis{}
	m.checkAddress(ctx, &d, Config{Transport: "http", URL: "not a url"})
	if d.Checks[0].Status != "fail" {
		t.Fatalf("a bad address should fail: %+v", d.Checks)
	}
	// Unfilled placeholders are caught before anything starts.
	got := m.DiagnoseConfig(ctx, Config{Transport: "builtin", Command: "calculator", Args: []string{"{folder}"}})
	if got.Status != "fail" || !strings.Contains(got.Summary, "{folder}") {
		t.Fatalf("unfilled settings: %+v", got)
	}
	// A built-in tool starts and lists its tools.
	got = m.DiagnoseConfig(ctx, Config{Transport: "builtin", Command: "calculator", Enabled: true})
	if got.Status == "fail" || len(got.Tools) == 0 {
		t.Fatalf("the calculator should work: %+v", got)
	}
}

func TestFromRegistry(t *testing.T) {
	var s regServer
	_ = json.Unmarshal([]byte(`{
		"name": "io.github.someone/weather-tool", "description": "Weather anywhere", "version": "1.2.0",
		"repository": {"url": "https://github.com/someone/weather-tool"},
		"remotes": [{"type": "streamable-http", "url": "https://{region}.example.com/mcp",
			"variables": {"region": {"description": "Your region", "default": "us"}},
			"headers": [{"name": "Authorization", "value": "Bearer {api_key}", "isSecret": true}]}],
		"packages": [
			{"registryType": "npm", "identifier": "@someone/weather", "version": "1.2.0", "transport": {"type": "stdio"},
			 "packageArguments": [{"type": "named", "name": "--units", "value": "metric"}, {"type": "positional", "valueHint": "city", "isRequired": true}],
			 "environmentVariables": [{"name": "WEATHER_TOKEN", "isSecret": true, "isRequired": true}, {"name": "DEBUG", "default": "0"}]},
			{"registryType": "pypi", "identifier": "weather-tool", "version": "1.2.0"},
			{"registryType": "mcpb", "identifier": "https://example.com/x.mcpb"}
		]}`), &s)
	e := FromRegistry(s)
	if e.Name != "Weather tool" || len(e.Options) != 3 {
		t.Fatalf("entry: %+v", e)
	}
	web := e.Options[0]
	if web.Transport != "http" || web.URL != "https://{region}.example.com/mcp" || web.Headers["Authorization"] != "Bearer {api_key}" {
		t.Fatalf("web option: %+v", web)
	}
	if len(web.Inputs) != 2 || !web.Inputs[1].Secret || web.Inputs[0].Default != "us" {
		t.Fatalf("web inputs: %+v", web.Inputs)
	}
	npm := e.Options[1]
	if npm.Command != "npx" || strings.Join(npm.Args, " ") != "-y @someone/weather@1.2.0 --units metric {city}" {
		t.Fatalf("npm option: %v %v", npm.Command, npm.Args)
	}
	if npm.Env["WEATHER_TOKEN"] != "{weather_token}" || npm.Env["DEBUG"] != "0" {
		t.Fatalf("npm env: %v", npm.Env)
	}
	if py := e.Options[2]; py.Command != "uvx" || py.Args[0] != "weather-tool@1.2.0" {
		t.Fatalf("pypi option: %+v", py)
	}
	// Every option passes the same checks as the built-in presets.
	for _, p := range e.Options {
		keys := map[string]bool{}
		for _, in := range p.Inputs {
			keys[in.Key] = true
		}
		for _, v := range append(append([]string{p.URL}, p.Args...), mapValues(p.Env, p.Headers)...) {
			for _, mm := range placeholder.FindAllStringSubmatch(v, -1) {
				if !keys[mm[1]] {
					t.Fatalf("%s uses {%s} without asking for it", p.Command+p.URL, mm[1])
				}
			}
		}
	}
	var only regServer
	_ = json.Unmarshal([]byte(`{"name":"x/y","packages":[{"registryType":"mcpb","identifier":"z"}]}`), &only)
	if e := FromRegistry(only); len(e.Options) != 0 || e.Note == "" {
		t.Fatalf("an unsupported package should explain itself: %+v", e)
	}
}
