// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package docx puts a Word document into other words while keeping how it looks. Open lists the
// document's passages, each one a line of a paragraph with numbered marks where its formatting changes; Set gives
// one new words; Save writes the document again. Everything else in the file stays as it was.
package docx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Language is what a document is translated into.
type Language struct {
	Tag string // for Word's spelling checker, such as "es-ES"
	RTL bool   // written from right to left
	// EastAsian is Chinese, Japanese or Korean, for which Word keeps a language of its own.
	EastAsian bool
}

// Doc is an open document.
type Doc struct {
	Passages []*Passage

	zip   *zip.Reader
	lang  Language
	parts map[string]*node // the files in it with words, by name
}

const (
	maxPart  = 64 << 20 // bytes in one file inside the document, unpacked
	maxParts = 128 << 20
)

var (
	// ErrNotWord means the file isn't a Word document from Word 2007 or later.
	ErrNotWord = errors.New("that isn't a Word document (.docx)")
	// ErrOldWord is a .doc file, or a .docx locked with a password: both look the same from outside.
	ErrOldWord = errors.New("this is an old Word file (.doc), or it's locked with a password. Open it in Word, save it as .docx without a password, and use that")
	ErrDamaged = errors.New("this Word document is damaged. Open it in Word, save it again, and use that")
	ErrTooBig  = errors.New("this Word document has too much in it to translate at once")
)

// Open reads a document that will be translated into lang.
func Open(data []byte, lang Language) (*Doc, error) {
	if bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")) {
		return nil, ErrOldWord
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrNotWord
	}
	d := &Doc{zip: z, lang: lang, parts: map[string]*node{}}
	left := int64(maxParts)
	read := func(name string) (*node, error) {
		for _, f := range z.File {
			if f.Name != name {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, ErrDamaged
			}
			defer r.Close()
			limit := min(maxPart, left)
			b, err := io.ReadAll(io.LimitReader(r, limit+1))
			if err != nil {
				return nil, ErrDamaged
			}
			if int64(len(b)) > limit {
				return nil, ErrTooBig
			}
			left -= int64(len(b))
			n, err := parse(b)
			if err != nil {
				return nil, fmt.Errorf("%w (%s: %v)", ErrDamaged, name, err)
			}
			return n, nil
		}
		return nil, ErrNotWord
	}
	types, err := read("[Content_Types].xml")
	if err != nil {
		return nil, err
	}
	// Word usually calls the main file word/document.xml, but not always.
	var main, styles string
	var others []string
	types.each(func(n *node) bool {
		if !strings.HasSuffix(n.name, ":Override") {
			return true
		}
		name, kind := strings.TrimPrefix(n.attr("PartName"), "/"), n.attr("ContentType")
		word := strings.Contains(kind, "wordprocessingml.") || strings.Contains(kind, "ms-word.")
		switch {
		case !word:
		case strings.HasSuffix(kind, ".main+xml"):
			main = name
		case strings.HasSuffix(kind, ".styles+xml"):
			styles = name
		case strings.HasSuffix(kind, ".header+xml"), strings.HasSuffix(kind, ".footer+xml"), strings.HasSuffix(kind, ".footnotes+xml"),
			strings.HasSuffix(kind, ".endnotes+xml"), strings.HasSuffix(kind, ".comments+xml"):
			others = append(others, name)
		}
		return true
	})
	if main == "" {
		return nil, ErrNotWord
	}
	for _, name := range append([]string{main}, others...) {
		n, err := read(name)
		if errors.Is(err, ErrNotWord) && name != main {
			continue // listed, but not there
		}
		if err != nil {
			return nil, err
		}
		d.parts[name] = n
		d.find(n)
	}
	if styles != "" {
		if n, err := read(styles); err == nil {
			d.parts[styles] = n
			d.setStyles(n)
		}
	}
	return d, nil
}

// find lists the passages in part of a document, in reading order.
func (d *Doc) find(n *node) {
	n.each(func(k *node) bool {
		switch k.name {
		case "w:p":
			had := len(d.Passages)
			d.paragraph(k)
			if len(d.Passages) == had && d.lang.RTL && len(k.kids) > 0 {
				(&paragraph{p: k}).direction(d.lang) // nothing to translate, such as a time in a table
			}
		case "w:tblPr":
			// The first column goes on the right.
			k.kids = without(k.kids, "w:bidiVisual")
			if d.lang.RTL {
				k.kids = insert(k.kids, element(k, "bidiVisual"), beforeBidiVisual)
			}
			expand(k)
		}
		return true
	})
}

// expand turns <this/> into <this></this> once there's something to put in it.
func expand(n *node) {
	if len(n.kids) == 0 || len(n.close) > 0 {
		return
	}
	tag := bytes.TrimSuffix(n.open, []byte("/>"))
	n.open = append(append([]byte{}, tag...), '>')
	name := string(tag[1:])
	if i := strings.IndexAny(name, " \t\r\n"); i >= 0 {
		name = name[:i]
	}
	n.close = []byte("</" + name + ">")
}

// setStyles says in the document's styles which language it's in now, or Word would underline every word
// as a mistake.
func (d *Doc) setStyles(styles *node) {
	styles.each(func(n *node) bool {
		switch n.name {
		case "w:rPrDefault":
			props := n.kid("w:rPr")
			if props == nil {
				props = element(n, "rPr")
				n.kids = append(n.kids, props)
				expand(n)
			}
			if props.kid("w:lang") == nil {
				props.kids = append(props.kids, element(props, "lang"))
				expand(props)
			}
		case "w:rPr", "w:pPr":
			if !d.lang.RTL {
				n.kids = without(n.kids, "w:rtl", "w:bidi")
			}
		}
		for i, k := range n.kids {
			if k.name == "w:lang" {
				n.kids[i] = d.langOf(k)
			}
		}
		return true
	})
}

// langOf is a style's language element, changed to the new language.
func (d *Doc) langOf(old *node) *node {
	val, east, bidi := old.attr("val"), old.attr("eastAsia"), old.attr("bidi")
	switch {
	case d.lang.RTL:
		bidi = d.lang.Tag
	case d.lang.EastAsian:
		east = d.lang.Tag
	default:
		val = d.lang.Tag
	}
	var attrs []string
	for _, a := range [][2]string{{"val", val}, {"eastAsia", east}, {"bidi", bidi}} {
		if a[1] != "" {
			attrs = append(attrs, a[0], escape(a[1]))
		}
	}
	return element(old, "lang", attrs...)
}

// Save writes the document with its new words. Passages without any keep what they said.
func (d *Doc) Save(w io.Writer) error {
	done := map[*paragraph]bool{}
	for _, p := range d.Passages {
		if p.out != nil && !done[p.in] {
			done[p.in] = true
			p.in.rebuild(d.lang)
		}
	}
	z := zip.NewWriter(w)
	for _, f := range d.zip.File {
		n := d.parts[f.Name]
		if n == nil {
			if err := z.Copy(f); err != nil {
				return ErrDamaged
			}
			continue
		}
		out, err := z.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.Modified})
		if err != nil {
			return err
		}
		if _, err := out.Write(n.bytes()); err != nil {
			return err
		}
	}
	return z.Close()
}
