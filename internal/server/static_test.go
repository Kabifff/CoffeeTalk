// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"
)

// The page that shows web pages a model wrote runs in a sandbox of its own: no cookies, no
// CoffeeTalk, and only CoffeeTalk itself may show it.
func TestPreviewPageIsSandboxed(t *testing.T) {
	h := newHarness(t)
	resp, err := http.Get(h.ts.URL + "/preview.html")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{"sandbox allow-scripts", "frame-ancestors 'self'", "form-action 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("preview CSP lacks %q: %s", want, csp)
		}
	}
	if strings.Contains(csp, "allow-same-origin") {
		t.Errorf("preview shares CoffeeTalk's origin: %s", csp)
	}
	if got := resp.Header.Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("X-Frame-Options %q", got)
	}
	// Everything else keeps the strict rules.
	resp, _ = http.Get(h.ts.URL + "/")
	resp.Body.Close()
	if got := resp.Header.Get("X-Frame-Options"); got != "DENY" || strings.Contains(resp.Header.Get("Content-Security-Policy"), "unsafe-inline' https:") {
		t.Errorf("the app page lost its strict headers: %q %q", got, resp.Header.Get("Content-Security-Policy"))
	}
}

// Mermaid is kept gzipped and sent as it is, or unpacked for a client that can't take gzip.
func TestGzippedLibraryIsServed(t *testing.T) {
	h := newHarness(t)
	req, _ := http.NewRequest("GET", h.ts.URL+"/vendor/mermaid.min.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(resp.Header.Get("Content-Type"), "javascript") {
		t.Fatalf("headers: %v", resp.Header)
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 64)
	io.ReadFull(zr, head)
	resp.Body.Close()
	if !strings.Contains(string(head), "mermaid") {
		t.Fatalf("not Mermaid: %q", head)
	}
	req.Header.Del("Accept-Encoding")
	req.Header.Set("Accept-Encoding", "identity")
	resp, _ = http.DefaultTransport.RoundTrip(req)
	plain := make([]byte, 64)
	io.ReadFull(resp.Body, plain)
	resp.Body.Close()
	if resp.Header.Get("Content-Encoding") != "" || !strings.Contains(string(plain), "mermaid") {
		t.Fatalf("unpacked copy: %v %q", resp.Header, plain)
	}
}

// A missing library is a 404, so the interface can tell it's missing (the F-Droid edition is built
// without a few), while other unknown paths are the app's own pages.
func TestMissingLibraryIsNotFound(t *testing.T) {
	h := newHarness(t)
	for path, want := range map[string]int{"/vendor/not-here.wasm": http.StatusNotFound, "/wake/not-here.onnx": http.StatusNotFound, "/chats/123": http.StatusOK} {
		resp, err := http.Get(h.ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: status %d, want %d", path, resp.StatusCode, want)
		}
	}
}
