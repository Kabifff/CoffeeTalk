// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package research

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const maxPage = 4 << 20 // bytes of a page that are read

// Page is a web page as text.
type Page struct {
	Title string
	URL   string // where it was in the end, after redirects
	Date  string // when it says it was published or changed, if it does
	Text  string
}

// The addresses come from search results, so a page could lead anywhere, through a redirect or a
// name that points into the home network. Every connection is checked after the name is looked up,
// and only goes to the public internet: never this computer, its network or its Tailscale. A proxy
// would look names up itself, past this check, so none is used.
var pageClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 8 * time.Second, Control: publicOnly}).DialContext,
		TLSHandshakeTimeout: 8 * time.Second,
		IdleConnTimeout:     30 * time.Second,
	},
	CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

func publicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if ap.Port() != 80 && ap.Port() != 443 {
		return errors.New("that address isn't an ordinary website")
	}
	if !public(ap.Addr()) {
		return errors.New("that address isn't on the public internet")
	}
	return nil
}

// notPublic are the ranges netip has no question for.
var notPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		// IPv6 outside 2000::/3 isn't in use on the internet; these inside it wrap or stand for others.
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func public(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Read fetches a web page and picks out its words.
func Read(ctx context.Context, address string) (*Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" || req.URL.User != nil {
		return nil, errors.New("that isn't a web page's address")
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept", "text/html, application/xhtml+xml, text/plain;q=0.8")
	req.Header.Set("Accept-Language", "en, *;q=0.5")
	resp, err := pageClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the site answered %s", resp.Status)
	}
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if kind != "" && kind != "text/html" && kind != "application/xhtml+xml" && kind != "text/plain" {
		return nil, fmt.Errorf("it isn't a web page (%s)", kind)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, err
	}
	r, err := charset.NewReader(bytes.NewReader(body), resp.Header.Get("Content-Type"))
	if err != nil {
		r = bytes.NewReader(body)
	}
	p := &Page{}
	if kind == "text/plain" {
		text, _ := io.ReadAll(r)
		p.Text = strings.TrimSpace(string(text))
	} else if p, err = parsePage(r); err != nil {
		return nil, err
	}
	p.URL = resp.Request.URL.String()
	p.Text = strings.ToValidUTF8(p.Text, "")
	if len(p.Text) < 200 {
		return nil, errors.New("there was hardly any text on it")
	}
	return p, nil
}

// skipped elements hold nothing that belongs to a page's own words.
var skipped = map[string]bool{"script": true, "style": true, "noscript": true, "template": true, "svg": true, "iframe": true,
	"nav": true, "footer": true, "aside": true, "form": true, "button": true, "select": true, "dialog": true, "head": true}

// blocks start on a line of their own.
var blocks = map[string]bool{"p": true, "div": true, "section": true, "article": true, "main": true, "header": true, "ul": true, "ol": true,
	"li": true, "table": true, "tr": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "br": true,
	"blockquote": true, "pre": true, "dl": true, "dt": true, "dd": true, "figure": true, "figcaption": true, "hr": true}

func parsePage(r io.Reader) (*Page, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	p := &Page{}
	var main, article *html.Node
	articles := 0
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if attr(n, "id") == "mw-content-text" { // Wikipedia: without its long list of languages
			main = n
		}
		switch n.Data {
		case "title":
			if p.Title == "" && n.Parent != nil && n.Parent.Data == "head" {
				p.Title = oneLine(textOf(n))
			}
		case "meta":
			switch strings.ToLower(attr(n, "property") + attr(n, "name")) {
			case "article:modified_time":
				p.Date = day(attr(n, "content"))
			case "article:published_time", "date", "dc.date":
				if p.Date == "" {
					p.Date = day(attr(n, "content"))
				}
			}
		case "main":
			if main == nil {
				main = n
			}
		case "article":
			article = n
			articles++
		}
	}
	// The article or main part leaves out menus and lists of other stories. Many pages mark neither,
	// or mark the wrong thing, so it has to hold a fair amount of text to count.
	if articles == 1 {
		p.Text = textOf(article)
	}
	if len(p.Text) < 600 && main != nil {
		p.Text = textOf(main)
	}
	if len(p.Text) < 600 {
		p.Text = textOf(doc)
	}
	return p, nil
}

// day keeps the date of a time like 2026-05-04T10:00:00Z.
func day(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		if _, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return s[:10]
		}
	}
	return ""
}

// textOf is an element's words, with a line break around each block and table cells kept apart.
func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node, int)
	walk = func(n *html.Node, depth int) {
		if n.Type == html.TextNode {
			b.WriteString(strings.Map(func(r rune) rune {
				if r == '\n' || r == '\t' || r == '\r' || r == '\u00a0' {
					return ' '
				}
				return r
			}, n.Data))
			return
		}
		if depth > 400 || n.Type == html.ElementNode && (skipped[n.Data] || attr(n, "aria-hidden") == "true" || hasAttr(n, "hidden")) {
			return
		}
		block := n.Type == html.ElementNode && blocks[n.Data]
		if block {
			b.WriteByte('\n')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, depth+1)
		}
		if block {
			b.WriteByte('\n')
		} else if n.Data == "td" || n.Data == "th" {
			b.WriteString(" | ")
		}
	}
	if n.Type == html.ElementNode && n.Data == "title" {
		if n.FirstChild == nil {
			return ""
		}
		return n.FirstChild.Data
	}
	walk(n, 0)
	var out []string
	for line := range strings.SplitSeq(b.String(), "\n") {
		if line = strings.Trim(oneLine(line), "| "); line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}
