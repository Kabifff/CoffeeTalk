// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package docx

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Passage is a line of words to translate: a paragraph, or the part of one between tabs and line
// breaks. Text marks what must survive: <1>words</1> are formatted differently from the rest (bold, say, or a link),
// and <2/> is something without words in the middle of the line, such as a footnote's number.
type Passage struct {
	Text string

	in   *paragraph
	from int // its items in the paragraph
	to   int
	// What the marks stand for. Number 0 is the words outside any mark.
	groups []group
	front  []item // bookmarks and such, which go before the words, and after them
	back   []item
	pad    [2]string // spaces around the words
	out    []piece   // the new words, once they're known
}

type group struct {
	atom  bool
	items []item
}

type piece struct {
	n    int // which group
	text string
}

type itemKind int

const (
	words itemKind = iota
	atom           // something in the line, without words to translate
	stop           // a tab, a line break, or anything else that words don't run across
	front          // where it is among the words doesn't matter: it can go before them all
	back           // or after them all
	mark           // the start, middle or end of a field; sorted out in fields()
)

type item struct {
	kind  itemKind
	field bool // an atom that's a field, such as a page number
	text  string
	run   *node   // the run it's in, or nil when nodes stand by themselves
	nodes []*node // what's in the run, or in the paragraph
	wraps []*wrap // the links and such around it, outermost first
}

// wrap is something around runs: an element such as a link, or a field that works as one.
type wrap struct {
	node      *node
	pre, post []item
}

// paragraph is a paragraph, or something in one that holds runs of its own.
type paragraph struct {
	node     *node // where the runs are
	p        *node // the paragraph itself
	items    []item
	passages []*Passage
}

func (d *Doc) paragraph(p *node) { d.container(p, p) }

func (d *Doc) container(n, p *node) {
	c := &paragraph{node: n, p: p}
	d.walk(c, n.kids, nil)
	c.items = fields(c.items)
	from := 0
	for i := 0; i <= len(c.items); i++ {
		if i < len(c.items) && c.items[i].kind != stop {
			continue
		}
		if s := c.passage(from, i); s != nil {
			c.passages = append(c.passages, s)
			d.Passages = append(d.Passages, s)
		}
		from = i + 1
	}
}

func (d *Doc) walk(c *paragraph, kids []*node, wraps []*wrap) {
	add := func(kind itemKind, n *node) {
		c.items = append(c.items, item{kind: kind, nodes: []*node{n}, wraps: wraps})
	}
	for _, n := range kids {
		switch n.name {
		case "", "w:proofErr", "w:smartTagPr", "w:customXmlPr":
		case "w:r":
			c.run(n, wraps)
		case "w:hyperlink", "w:ins", "w:moveTo", "w:bdo", "w:dir":
			d.walk(c, n.kids, append(wraps[:len(wraps):len(wraps)], &wrap{node: n}))
		case "w:smartTag", "w:customXml":
			d.walk(c, n.kids, wraps)
		case "w:sdt":
			content := n.kid("w:sdtContent")
			if content == nil || !hasWords(content) {
				add(atom, n)
				continue
			}
			add(stop, n)
			d.container(content, c.p)
		case "m:oMath", "w:fldSimple":
			add(atom, n)
		case "w:bookmarkStart", "w:commentRangeStart", "w:permStart", "w:moveFromRangeStart", "w:moveToRangeStart", "w:del", "w:moveFrom":
			add(front, n)
		case "w:bookmarkEnd", "w:commentRangeEnd", "w:permEnd", "w:moveFromRangeEnd", "w:moveToRangeEnd":
			add(back, n)
		default:
			add(stop, n)
		}
	}
}

// hasWords reports whether there's anything to translate, leaving out what fields work out by themselves.
func hasWords(n *node) bool {
	c := &paragraph{node: n, p: n}
	(&Doc{}).walk(c, n.kids, nil)
	for _, it := range fields(c.items) {
		if it.kind == words && translatable(it.text) || it.kind == stop {
			return true
		}
	}
	return false
}

func (c *paragraph) run(r *node, wraps []*wrap) {
	symbols := symbolFont(r.kid("w:rPr"))
	for _, k := range r.kids {
		it := item{run: r, nodes: []*node{k}, wraps: wraps}
		switch k.name {
		case "", "w:rPr", "w:lastRenderedPageBreak", "w:softHyphen":
			continue
		case "w:t":
			it.kind, it.text = words, k.words()
			if symbols {
				it.kind = atom
			}
		case "w:noBreakHyphen":
			it.kind, it.text = words, "\u2011"
		case "w:ruby": // Japanese or Chinese with its pronunciation above
			it.kind = words
			if base := k.kid("w:rubyBase"); base != nil {
				base.each(func(n *node) bool {
					if n.name == "w:t" {
						it.text += n.words()
					}
					return true
				})
			}
		case "w:fldChar", "w:instrText":
			it.kind = mark
		case "w:footnoteReference", "w:endnoteReference", "w:sym", "w:pgNum", "w:object", "w:pict":
			it.kind = atom
		case "w:drawing", "mc:AlternateContent":
			it.kind = atom
			if k.has("wp:anchor") {
				it.kind = front // it floats, so its place on the page doesn't come from the words
			}
		case "w:commentReference":
			it.kind = back
		default:
			it.kind = stop
		}
		c.items = append(c.items, it)
	}
}

// symbolFont reports whether letters in a run are really pictures, such as a tick from Wingdings.
func symbolFont(props *node) bool {
	if props == nil {
		return false
	}
	f := props.kid("w:rFonts")
	if f == nil {
		return false
	}
	name := strings.ToLower(f.attr("ascii"))
	return name == "symbol" || name == "marlett" || strings.HasPrefix(name, "wingdings") || name == "webdings"
}

// fields sorts out Word's fields, which are spread over runs: a start, what the field is, what it shows, and an
// end. A link's words are translated. What other fields show (page numbers, dates, citations) isn't, as Word
// works it out again.
func fields(items []item) []item {
	var out []item
	for i := 0; i < len(items); i++ {
		it := items[i]
		if it.kind != mark {
			out = append(out, it)
			continue
		}
		end, middle, code := matching(items, i)
		keyword := ""
		if f := strings.Fields(code); len(f) > 0 {
			keyword = strings.ToUpper(f[0])
		}
		switch {
		case end < 0 || keyword == "TOC":
			// It goes on in the next paragraph, or came from the one before.
			it.kind = stop
			out = append(out, it)
		case keyword == "HYPERLINK" && middle > 0:
			w := &wrap{}
			for _, x := range items[i : middle+1] {
				w.pre = append(w.pre, item{run: x.run, nodes: x.nodes})
			}
			w.post = []item{{run: items[end].run, nodes: items[end].nodes}}
			inside := append([]item{}, items[middle+1:end]...)
			for j := range inside {
				// After the wraps the whole field is in, ahead of any inside it.
				outer := min(len(it.wraps), len(inside[j].wraps))
				ws := append([]*wrap{}, inside[j].wraps[:outer]...)
				inside[j].wraps = append(append(ws, w), inside[j].wraps[outer:]...)
			}
			out = append(out, fields(inside)...)
			i = end
		default:
			all := item{kind: atom, field: true, wraps: it.wraps}
			for _, x := range items[i : end+1] {
				if x.run == nil {
					all.nodes = append(all.nodes, x.nodes...)
				} else {
					all.nodes = append(all.nodes, runOf(x.run, x.nodes...))
				}
			}
			out = append(out, all)
			i = end
		}
	}
	return out
}

// matching finds the end of the field that starts at items[i], where what it shows starts, and its code. end is
// -1 when it isn't all here.
func matching(items []item, i int) (end, middle int, code string) {
	kind := func(it item) string {
		if it.kind != mark || it.nodes[0].name != "w:fldChar" {
			return ""
		}
		return it.nodes[0].attr("fldCharType")
	}
	if kind(items[i]) != "begin" {
		return -1, 0, ""
	}
	depth := 0
	for j := i; j < len(items); j++ {
		switch kind(items[j]) {
		case "begin":
			depth++
		case "separate":
			if depth == 1 && middle == 0 {
				middle = j
			}
		case "end":
			if depth--; depth == 0 {
				return j, middle, code
			}
		default:
			if depth == 1 && middle == 0 && items[j].kind == mark {
				code += items[j].nodes[0].words()
			}
		}
	}
	return -1, middle, code
}

var numbered = regexp.MustCompile(`<\s*(/?)\s*(\d{1,3})\s*(/?)\s*>`)

// passage makes one from some of the paragraph's items, or returns nil if there's nothing to translate.
func (c *paragraph) passage(from, to int) *Passage {
	s := &Passage{in: c, from: from, to: to}
	var line []item
	for _, it := range c.items[from:to] {
		switch it.kind {
		case front:
			s.front = append(s.front, it)
		case back:
			s.back = append(s.back, it)
		default:
			line = append(line, it)
		}
	}
	// Things without words at either end stay there, and needn't be marked. A page number does: "Page 1 of 2"
	// is in another order in some languages.
	blank := func(it item) bool {
		return it.kind == atom && !it.field || it.kind != atom && strings.TrimSpace(it.text) == ""
	}
	for len(line) > 0 && blank(line[0]) {
		s.front = append(s.front, line[0])
		line = line[1:]
	}
	var tail []item
	for len(line) > 0 && blank(line[len(line)-1]) {
		tail = append([]item{line[len(line)-1]}, tail...)
		line = line[:len(line)-1]
	}
	s.back = append(tail, s.back...)
	// Word cuts words up into many runs that look the same. Put those together.
	var parts []group
	var styles []string
	size := map[string]int{}
	all := ""
	for _, it := range line {
		if it.kind == atom {
			parts = append(parts, group{atom: true, items: []item{it}})
			styles = append(styles, "")
			continue
		}
		all += it.text
		style := styleOf(it)
		last := len(parts) - 1
		if last >= 0 && !parts[last].atom && (style == styles[last] || strings.TrimSpace(it.text) == "") {
			parts[last].items = append(parts[last].items, it)
			style = styles[last]
		} else {
			parts = append(parts, group{items: []item{it}})
			styles = append(styles, style)
		}
		size[style] += len(it.text)
	}
	if !translatable(all) || numbered.MatchString(all) {
		return nil
	}
	// The look that most of the words have needs no marks.
	base := ""
	for i, p := range parts {
		if !p.atom && (base == "" || size[styles[i]] > size[base]) {
			base = styles[i]
		}
	}
	s.groups = []group{{}}
	var b strings.Builder
	for i, p := range parts {
		text := ""
		for _, it := range p.items {
			text += it.text
		}
		switch n := strconv.Itoa(len(s.groups)); {
		case p.atom:
			s.groups = append(s.groups, p)
			b.WriteString("<" + n + "/>")
		case styles[i] == base:
			if s.groups[0].items == nil {
				s.groups[0] = p
			}
			b.WriteString(text)
		default:
			s.groups = append(s.groups, p)
			l, core, r := trim(text)
			b.WriteString(l + "<" + n + ">" + core + "</" + n + ">" + r)
		}
	}
	s.pad[0], s.Text, s.pad[1] = trim(b.String())
	return s
}

// trim splits text into the spaces before it, the text itself and the spaces after.
func trim(s string) (before, core, after string) {
	core = strings.TrimLeftFunc(s, unicode.IsSpace)
	before = s[:len(s)-len(core)]
	t := strings.TrimRightFunc(core, unicode.IsSpace)
	return before, t, core[len(t):]
}

// styleOf tells looks apart: two items with the same one can share a run.
func styleOf(it item) string {
	var b strings.Builder
	for _, w := range it.wraps {
		b.WriteString(ptr(w) + " ")
	}
	b.WriteByte('|')
	if props := it.run.kid("w:rPr"); props != nil {
		for _, k := range props.kids {
			switch k.name {
			case "", "w:lang", "w:noProof", "w:rtl", "w:bCs", "w:iCs", "w:szCs", "w:webHidden":
			case "w:rFonts":
				b.WriteString("fonts " + k.attr("ascii") + " " + k.attr("asciiTheme"))
			default:
				b.Write(k.bytes())
			}
		}
	}
	return b.String()
}

// translatable reports whether there are words in some text, and not just numbers or an address.
func translatable(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai) {
			letters++ // one can be a whole word
		}
		if unicode.IsLetter(r) {
			letters++
		}
	}
	if letters < 2 {
		return false
	}
	s = strings.TrimSpace(s)
	if !strings.ContainsFunc(s, unicode.IsSpace) {
		if u, err := url.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "mailto") {
			return false
		}
		if strings.HasPrefix(s, "www.") || strings.Contains(s, "@") && strings.Contains(s, ".") {
			return false
		}
	}
	return true
}

var plainSpaces = regexp.MustCompile(`[ \t\r\n]+`)

// ErrMarks means that new words don't have the passage's marks, each of them once.
var ErrMarks = errors.New("the formatting marks don't match")

// Set gives a passage its new words, which must have the marks that Text has. They may be in another order.
func (s *Passage) Set(text string) error {
	text = plainSpaces.ReplaceAllString(strings.TrimSpace(text), " ") // but not the spaces a line can't break at
	if text == "" {
		return errors.New("no words")
	}
	var out []piece
	seen := make([]bool, len(s.groups))
	open, at := 0, 0
	for _, m := range numbered.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > at {
			out = append(out, piece{open, text[at:m[0]]})
		} else if open > 0 && m[2] < m[3] {
			return ErrMarks // nothing inside
		}
		at = m[1]
		n, _ := strconv.Atoi(text[m[4]:m[5]])
		closes, alone := m[2] < m[3], m[6] < m[7]
		switch {
		case n < 1 || n >= len(s.groups):
			return ErrMarks
		case closes:
			if open != n || alone {
				return ErrMarks
			}
			open = 0
		case open != 0 || seen[n] || alone != s.groups[n].atom:
			return ErrMarks
		default:
			seen[n] = true
			if alone {
				out = append(out, piece{n: n})
			} else {
				open = n
			}
		}
	}
	if open != 0 {
		return ErrMarks
	}
	for _, yes := range seen[1:] {
		if !yes {
			return ErrMarks
		}
	}
	if at < len(text) {
		out = append(out, piece{0, text[at:]})
	}
	s.out = out
	return nil
}

// Pieces is the passage cut up at its marks, for when it can't be translated with them: each piece of
// text by itself, and "" for something without words.
func (s *Passage) Pieces() []string {
	var out []string
	for _, p := range s.cut() {
		out = append(out, p.text)
	}
	return out
}

// SetPieces gives each of the Pieces its new words.
func (s *Passage) SetPieces(texts []string) {
	pieces := s.cut()
	for i := range pieces {
		if pieces[i].text != "" {
			before, _, after := trim(pieces[i].text)
			pieces[i].text = before + strings.TrimSpace(texts[i]) + after
		}
	}
	s.out = pieces
}

func (s *Passage) cut() []piece {
	var out []piece
	at, open := 0, 0
	for _, m := range numbered.FindAllStringSubmatchIndex(s.Text, -1) {
		if m[0] > at {
			out = append(out, piece{open, s.Text[at:m[0]]})
		}
		at = m[1]
		n, _ := strconv.Atoi(s.Text[m[4]:m[5]])
		switch {
		case m[2] < m[3]:
			open = 0
		case m[6] < m[7]:
			out = append(out, piece{n: n})
		default:
			open = n
		}
	}
	if at < len(s.Text) {
		out = append(out, piece{open, s.Text[at:]})
	}
	return out
}

// PlainText is the passage without its marks.
func (s *Passage) PlainText() string { return StripMarks(s.Text) }

// StripMarks takes the marks out of a passage's text.
func StripMarks(text string) string { return numbered.ReplaceAllString(text, "") }
