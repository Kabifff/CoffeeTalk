// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package research

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	busy := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lite", "/html":
			if busy {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			w.Write([]byte(`<table>
<a href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fduckduckgo.com%2Fy.js%3Fad_domain%3Dshop.example&amp;rut=1" class='result-link'>An ad</a>
<a rel="nofollow" class="result-link" href="https://duckduckgo.com/help">more info</a>
<a rel="nofollow" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fwww.example.com%2Fpumps%3Fa%3D1&amp;rut=2" class='result-link'>Heat <b>pumps</b></a>
<a class="result-link" href="javascript:alert(1)">no</a><a href="https://other.example/">not a result</a></table>`))
		case "/wiki":
			w.Write([]byte(`{"query":{"search":[{"title":"Heat pump"}]}}`))
		}
	}))
	defer ts.Close()
	a, b, c := DuckDuckGoLite, DuckDuckGoHTML, Wikipedia
	defer func() { DuckDuckGoLite, DuckDuckGoHTML, Wikipedia = a, b, c }()
	DuckDuckGoLite, DuckDuckGoHTML, Wikipedia = ts.URL+"/lite", ts.URL+"/html", ts.URL+"/wiki"

	got, err := Search(context.Background(), "heat pumps")
	if err != nil || len(got) != 1 || got[0] != (Result{"Heat pumps", "https://www.example.com/pumps?a=1"}) {
		t.Fatalf("%+v %v", got, err)
	}
	busy = true
	if got, err = Search(context.Background(), "heat pumps"); err != nil || len(got) != 1 || got[0].URL != "https://en.wikipedia.org/wiki/Heat_pump" {
		t.Fatalf("instead: %+v %v", got, err)
	}
	Wikipedia = ts.URL + "/nothing"
	if _, err = Search(context.Background(), "heat pumps"); !errors.Is(err, ErrBusy) {
		t.Fatalf("turned away: %v", err)
	}
}

func TestResultsIn(t *testing.T) {
	for _, text := range []string{
		`{"url":"https://a.example/x","title":"A","thumbnail":{"src":"https://img.example/1.png"}}`,
		"Title: A\nURL: https://a.example/x\nContent: see https://b.example",
		"1. A (https://a.example/x)",
	} {
		if got := ResultsIn(text); len(got) != 1 || got[0].URL != "https://a.example/x" {
			t.Errorf("%q: %+v", text, got)
		}
	}
	if Key("https://www.a.example/x/?utm_source=q&b=2") != Key("http://a.example/x?b=2#part") {
		t.Error("the same page has two keys")
	}
}

func TestOnlyPublicAddresses(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "172.20.0.1", "169.254.169.254", "100.100.100.100", "0.0.0.0", "255.255.255.255",
		"224.0.0.1", "::1", "::", "fe80::1", "fd7a:115c:a1e0::1", "::ffff:192.168.1.1", "64:ff9b::a00:1", "2002:c0a8:101::1", "ff02::1", "198.18.0.1"} {
		if public(netip.MustParseAddr(ip)) {
			t.Errorf("%s counts as public", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "93.184.216.34", "2606:4700:4700::1111", "172.32.0.1"} {
		if !public(netip.MustParseAddr(ip)) {
			t.Errorf("%s doesn't count as public", ip)
		}
	}
	reached := false
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer ts.Close()
	if _, err := Read(context.Background(), ts.URL); err == nil || reached {
		t.Fatalf("read a page on this computer (%v)", err)
	}
	if publicOnly("tcp", "1.1.1.1:22", nil) == nil || publicOnly("tcp", "1.1.1.1:443", nil) != nil || publicOnly("tcp6", "[::1]:443", nil) == nil {
		t.Fatal("wrong answer about an address")
	}
}

func TestParsePage(t *testing.T) {
	long := strings.Repeat("The pump kept a seasonal COP of 2.5. ", 30)
	p, err := parsePage(strings.NewReader(`<html><head><title> Pumps
 in winter</title><meta property="article:published_time" content="2026-02-03T10:00:00Z"><style>x{}</style></head><body>
<nav>Menu</nav><article><h1>Pumps</h1><p>` + long + `</p><script>bad()</script><table><tr><td>Cold</td><td>2.5</td></tr></table><p hidden>secret</p></article>
<footer>Imprint</footer></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Pumps in winter" || p.Date != "2026-02-03" || !strings.HasPrefix(p.Text, "Pumps\nThe pump") || !strings.HasSuffix(p.Text, "Cold | 2.5") {
		t.Fatalf("%+v", p)
	}
	for _, no := range []string{"Menu", "bad()", "secret", "Imprint"} {
		if strings.Contains(p.Text, no) {
			t.Errorf("has %q", no)
		}
	}
}
