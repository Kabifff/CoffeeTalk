// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package docx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// node is a piece of an XML file. Tags are kept exactly as they were written, so everything that
// isn't translated goes back into the file byte for byte: Word is strict about namespaces, which
// encoding/xml changes when it writes.
type node struct {
	name  string // "w:p" for Word's own elements whatever prefix the file uses; "" when it isn't an element
	attrs []xml.Attr
	open  []byte // the start tag, or the bytes of something that isn't an element
	close []byte // the end tag; empty for <like this/>
	text  string // words, unescaped, when it isn't an element
	kids  []*node
}

// The namespaces that matter here, and what their elements are called in this package. Files saved as
// "Strict Open XML" use the second set.
var spaces = map[string]string{
	"http://schemas.openxmlformats.org/wordprocessingml/2006/main":           "w:",
	"http://purl.oclc.org/ooxml/wordprocessingml/main":                       "w:",
	"http://schemas.openxmlformats.org/officeDocument/2006/math":             "m:",
	"http://purl.oclc.org/ooxml/officeDocument/math":                         "m:",
	"http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing": "wp:",
	"http://purl.oclc.org/ooxml/drawingml/wordprocessingDrawing":             "wp:",
	"http://schemas.openxmlformats.org/markup-compatibility/2006":            "mc:",
}

const maxDepth = 2000 // elements inside each other; real documents have a few dozen

func parse(b []byte) (*node, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	d := xml.NewDecoder(bytes.NewReader(b))
	d.CharsetReader = func(charset string, r io.Reader) (io.Reader, error) {
		if strings.EqualFold(charset, "us-ascii") {
			return r, nil
		}
		return nil, fmt.Errorf("unexpected text encoding %q", charset)
	}
	root := &node{}
	stack := []*node{root}
	for {
		from := d.InputOffset()
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		raw := b[from:d.InputOffset()]
		top := stack[len(stack)-1]
		switch t := t.(type) {
		case xml.StartElement:
			space, ok := spaces[t.Name.Space]
			if !ok {
				space = "?:"
			}
			n := &node{name: space + t.Name.Local, open: raw}
			if len(t.Attr) > 0 {
				n.attrs = append(n.attrs, t.Attr...)
			}
			top.kids = append(top.kids, n)
			if stack = append(stack, n); len(stack) > maxDepth {
				return nil, errors.New("too many elements inside each other")
			}
		case xml.EndElement:
			top.close = raw
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.kids = append(top.kids, &node{open: raw, text: string(t)})
		default:
			top.kids = append(top.kids, &node{open: raw})
		}
	}
}

func (n *node) write(b *bytes.Buffer) {
	b.Write(n.open)
	for _, k := range n.kids {
		k.write(b)
	}
	b.Write(n.close)
}

func (n *node) bytes() []byte {
	var b bytes.Buffer
	n.write(&b)
	return b.Bytes()
}

// attr is an attribute's value, whatever its prefix.
func (n *node) attr(name string) string {
	for _, a := range n.attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (n *node) kid(name string) *node {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

// words is all the text directly inside.
func (n *node) words() string {
	var b strings.Builder
	for _, k := range n.kids {
		if k.name == "" {
			b.WriteString(k.text)
		}
	}
	return b.String()
}

// each calls f for an element and everything in it, until f says not to look further in.
func (n *node) each(f func(*node) bool) {
	if !f(n) {
		return
	}
	for _, k := range n.kids {
		k.each(f)
	}
}

func (n *node) has(names ...string) bool {
	found := false
	n.each(func(k *node) bool {
		for _, name := range names {
			found = found || k.name == name
		}
		return !found
	})
	return found
}

// prefix is what a tag as written has before its name: "w:" as a rule, or "".
func (n *node) prefix() string {
	tag := strings.TrimLeft(string(n.open), "<")
	if i := strings.IndexAny(tag, " \t\r\n/>"); i >= 0 {
		tag = tag[:i]
	}
	if i := strings.IndexByte(tag, ':'); i >= 0 {
		return tag[:i+1]
	}
	return ""
}

// element makes a new empty element with the same prefix as like. Attributes are name, value pairs.
func element(like *node, name string, attrs ...string) *node {
	p := like.prefix()
	ap := p
	if ap == "" {
		ap = "w:" // attributes don't take the default namespace; every known writer binds w too
	}
	var b strings.Builder
	b.WriteString("<" + p + name)
	n := &node{name: "w:" + name}
	for i := 0; i+1 < len(attrs); i += 2 {
		b.WriteString(" " + ap + attrs[i] + `="` + attrs[i+1] + `"`)
		n.attrs = append(n.attrs, xml.Attr{Name: xml.Name{Local: attrs[i]}, Value: attrs[i+1]})
	}
	b.WriteString("/>")
	n.open = []byte(b.String())
	return n
}

// holding is a copy of an element with something else in it.
func (n *node) holding(kids ...*node) *node {
	c := *n
	c.kids = kids
	return &c
}

func without(kids []*node, names ...string) []*node {
	out := make([]*node, 0, len(kids))
next:
	for _, k := range kids {
		for _, name := range names {
			if k.name == name {
				continue next
			}
		}
		out = append(out, k)
	}
	return out
}

// insert puts an element among kids ahead of the first one not listed in before. Word wants the elements of
// its property lists in a fixed order.
func insert(kids []*node, n *node, before map[string]bool) []*node {
	at := 0
	for i, k := range kids {
		if k.name != "" && !before[k.name] {
			break
		}
		at = i + 1
	}
	out := make([]*node, 0, len(kids)+1)
	return append(append(append(out, kids[:at]...), n), kids[at:]...)
}

func set(names string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(names) {
		out["w:"+n] = true
	}
	return out
}

var (
	beforeBidi       = set("pStyle keepNext keepLines pageBreakBefore framePr widowControl numPr suppressLineNumbers pBdr shd tabs suppressAutoHyphens kinsoku wordWrap overflowPunct topLinePunct autoSpaceDE autoSpaceDN")
	beforeBidiVisual = set("tblStyle tblpPr tblOverlap")
	beforeRTL        = set("rStyle rFonts b bCs i iCs caps smallCaps strike dstrike outline shadow emboss imprint noProof snapToGrid vanish webHidden color spacing w kern position sz szCs highlight u effect bdr shd fitText vertAlign")
	beforeBCs        = set("rStyle rFonts b")
	beforeICs        = set("rStyle rFonts b bCs i")
	beforeSzCs       = set("rStyle rFonts b bCs i iCs caps smallCaps strike dstrike outline shadow emboss imprint noProof snapToGrid vanish webHidden color spacing w kern position sz")
)

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s)) // also drops characters XML can't hold
	return b.String()
}
