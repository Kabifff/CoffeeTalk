// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package listen gets documents ready to be read aloud: which words to say, and the sound file they
// end up in.
package listen

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Piece is a bit of text that is read in one go: a paragraph, or part of a long one.
type Piece struct {
	Text    string `json:"text"`
	Heading bool   `json:"heading,omitempty"`
	Page    int    `json:"page,omitempty"` // the PDF page or slide it starts on
	More    bool   `json:"more,omitempty"` // the paragraph goes on in the next piece
}

// Pause is how long to wait after a piece, in seconds.
func (p Piece) Pause() float64 {
	switch {
	case p.More:
		return 0.15
	case p.Heading:
		return 0.7
	}
	return 0.5
}

const (
	// maxPiece keeps pieces short enough that the voice answers in a moment.
	maxPiece   = 600 // characters
	maxHeading = 120
)

var (
	pageMark = regexp.MustCompile(`^--- (Page|Slide) (\d+) ---$`) // as readPDF and readDocument in app.js write them
	fence    = regexp.MustCompile("^\\s*(```|~~~)")
	mdHead   = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.*?)\s*#*$`)
	bullet   = regexp.MustCompile(`^\s*(?:[-*+•◦▪‣]\s+|\d{1,3}[.)]\s+)`)
	rule     = regexp.MustCompile(`^\s*(?:[-*_=]\s*){3,}$`)
	tableBar = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(?:\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	// Words that are written with a hyphen anyway, so one at the end of a line stays.
	keepsHyphen = regexp.MustCompile(`(?i)\b(?:well|self|non|half|all|ex|long|short|high|low|full|part|so|two|three|one|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety)-$`)
	digits      = regexp.MustCompile(`\d+`)
	pageNo      = regexp.MustCompile(`(?i)^\W*(?:page|side|seite|página|pág\.?|p\.)?\s*(?:\d{1,4}|[ivxl]{1,6})(?:\s*(?:/|of|av|von|de|sur)\s*\d{1,4})?\W*$`)

	image    = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	link     = regexp.MustCompile(`\[([^\]]+)\]\((?:<[^>]*>|[^)\s]*(?:\s+"[^"]*")?)\)`)
	footnote = regexp.MustCompile(`\s?\[(?:\^[^\]]+|\d{1,3}(?:\s*[-–,;]\s*\d{1,3})*)\]`)
	address  = regexp.MustCompile(`(?i)<?\b(?:https?://|www\.)[^\s<>]+>?`)
	tag      = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)
	codeTick = regexp.MustCompile("`+([^`]+)`+")
	strong   = regexp.MustCompile(`(\*\*|__|~~)(\S(?:.*?\S)?)(\*\*|__|~~)`)
	emph     = regexp.MustCompile(`(^|[\s("'“])[*_](\S(?:[^*_]*\S)?)[*_]($|[\s.,;:!?)"'”])`)
	escaped  = regexp.MustCompile(`\\([\\` + "`" + `*_{}\[\]()#+\-.!~$|&<>])`)
)

type block struct {
	text    string
	heading bool
	page    int
}

// Script turns a document's text into the pieces to read, in order. It leaves out what makes no
// sense aloud: page numbers and lines repeated on every page, code, web addresses, the numbers of
// footnotes, and the marks that Markdown uses. Lines that a PDF broke in the middle of a sentence
// are put back together.
func Script(text string) []Piece {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n", "\u2028", "\n", "\u2029", "\n\n").Replace(text)
	var out []Piece
	for _, b := range paragraphs(text) {
		t := Clean(b.text)
		if !strings.ContainsFunc(t, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		if b.heading && utf8.RuneCountInString(t) <= maxHeading {
			out = append(out, Piece{Text: t, Heading: true, Page: b.page})
			continue
		}
		parts := split(t)
		for i, p := range parts {
			out = append(out, Piece{Text: p, Page: b.page, More: i < len(parts)-1})
		}
	}
	return out
}

type page struct {
	n     int
	slide bool
	lines []string
}

func pagesOf(text string) []page {
	pages := []page{{}}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \t\u00a0")
		if m := pageMark.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[2])
			pages = append(pages, page{n: n, slide: m[1] == "Slide"})
			continue
		}
		p := &pages[len(pages)-1]
		p.lines = append(p.lines, line)
	}
	for i := range pages {
		pages[i].lines = trimEmpty(pages[i].lines)
	}
	return slices.DeleteFunc(pages, func(p page) bool { return len(p.lines) == 0 })
}

func trimEmpty(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// dropRepeated takes out page numbers, and the lines at the top and bottom that are on many pages
// (a book's title, a chapter's name, a copyright line).
func dropRepeated(pages []page) {
	const edge = 2 // lines looked at, at each end
	same := func(line string) string {
		return strings.ToLower(strings.Join(strings.Fields(digits.ReplaceAllString(line, "#")), " "))
	}
	seen := map[string]int{}
	for _, p := range pages {
		here := map[string]bool{}
		for i, l := range p.lines {
			if (i < edge || i >= len(p.lines)-edge) && strings.TrimSpace(l) != "" {
				here[same(l)] = true
			}
		}
		for l := range here {
			seen[l]++
		}
	}
	// Left and right pages often have different ones, so half of the pages is too much to ask.
	often := max(3, len(pages)*3/10)
	for i := range pages {
		p := &pages[i]
		junk := func(l string) bool { return pageNo.MatchString(strings.TrimSpace(l)) || seen[same(l)] >= often }
		for range edge {
			if len(p.lines) > 0 && junk(p.lines[0]) {
				p.lines = trimEmpty(p.lines[1:])
			}
			if len(p.lines) > 0 && junk(p.lines[len(p.lines)-1]) {
				p.lines = trimEmpty(p.lines[:len(p.lines)-1])
			}
		}
	}
}

// lineWidth is how long the full lines of a text are, when its lines were broken to fit a page, or
// 0 when every line is a paragraph of its own.
func lineWidth(pages []page) int {
	var lens []int
	broken, lines := 0, 0
	for _, p := range pages {
		for _, l := range p.lines {
			n := utf8.RuneCountInString(strings.TrimSpace(l))
			if n == 0 {
				continue
			}
			lens = append(lens, n)
			lines++
			if n >= 30 && !endsSentence(l) {
				broken++
			}
		}
	}
	if lines < 3 || broken*3 < lines {
		return 0
	}
	slices.Sort(lens)
	if w := lens[len(lens)*3/4]; w <= 140 {
		return w
	}
	return 0
}

func endsSentence(l string) bool {
	l = strings.TrimRight(l, " \t\"'”’»)]")
	r, _ := utf8.DecodeLastRuneInString(l)
	return strings.ContainsRune(".!?:;…。！？", r)
}

func startsLower(l string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(l, " \t\"'“‘«(["))
	return unicode.IsLower(r)
}

func paragraphs(text string) []block {
	pages := pagesOf(text)
	fromPDF := slices.ContainsFunc(pages, func(p page) bool { return p.n > 0 && !p.slide })
	if fromPDF {
		dropRepeated(pages)
	}
	width := lineWidth(pages)
	var out []block
	var cur []string // the lines of the paragraph being put together
	curPage := 0
	flush := func(heading bool) {
		if len(cur) > 0 {
			out = append(out, block{joinLines(cur), heading, curPage})
		}
		cur = nil
	}
	code, sources := false, false
	for _, p := range pages {
		for i, l := range p.lines {
			if fence.MatchString(l) {
				flush(false)
				code = !code
				continue
			}
			if code {
				continue
			}
			t := strings.TrimSpace(l)
			if m := mdHead.FindStringSubmatch(l); m != nil {
				flush(false)
				// The list of web pages at the end of a research report (sourceList in the server).
				sources = m[1] == "Sources" && strings.Contains(strings.Join(p.lines[i+1:min(i+6, len(p.lines))], "\n"), "- [1")
				if !sources {
					out = append(out, block{m[1], true, p.n})
				}
				continue
			}
			if sources {
				continue
			}
			if t == "" || rule.MatchString(t) || tableBar.MatchString(t) && strings.Contains(t, "-") {
				// A PDF's blank line in the middle of a sentence is only a gap in its layout.
				if t == "" && fromPDF && len(cur) > 0 && !endsSentence(cur[len(cur)-1]) && i+1 < len(p.lines) && startsLower(p.lines[i+1]) {
					continue
				}
				flush(false)
				continue
			}
			if strings.HasPrefix(t, "|") || strings.Count(t, " | ") > 0 {
				flush(false)
				out = append(out, block{tableRow(t), false, p.n})
				continue
			}
			if strings.HasPrefix(t, ">") {
				t = strings.TrimSpace(strings.TrimLeft(t, "> "))
			}
			if mark := bullet.FindString(t); mark != "" && !(len(cur) > 0 && fromPDF && startsLower(t[len(mark):]) && !endsSentence(cur[len(cur)-1]) && digits.MatchString(mark)) {
				flush(false)
				if !digits.MatchString(mark) {
					t = t[len(mark):]
				}
			}
			if len(cur) == 0 {
				curPage = p.n
			}
			cur = append(cur, t)
			if width == 0 {
				flush(false)
				continue
			}
			// Where the lines were broken to fit, a short one ends its paragraph, unless the next
			// one plainly goes on with the sentence.
			n := utf8.RuneCountInString(t)
			if n*10 >= width*8 {
				continue
			}
			next := ""
			if i+1 < len(p.lines) {
				next = strings.TrimSpace(p.lines[i+1])
			}
			switch {
			case next != "" && startsLower(next) || strings.HasSuffix(t, "-") || strings.HasSuffix(t, ","):
			case endsSentence(t):
				flush(false)
			case next != "" || i+1 < len(p.lines):
				// Short, no full stop, and something new after it: a heading. It may come right after
				// a paragraph whose last line was a full one.
				if last := len(cur) - 1; last > 0 && endsSentence(cur[last-1]) {
					cur = cur[:last]
					flush(false)
					cur, curPage = []string{t}, p.n
				}
				flush(len(cur) <= 2)
			}
		}
		if p.slide {
			flush(false)
		}
		// The page may end in the middle of a sentence, which goes on on the next one.
		if len(cur) > 0 && endsSentence(cur[len(cur)-1]) {
			flush(false)
		}
	}
	flush(false)
	return out
}

// joinLines puts a paragraph's lines together, and words that were divided between two of them.
func joinLines(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			have := b.String()
			r, size := utf8.DecodeLastRuneInString(have)
			before, _ := utf8.DecodeLastRuneInString(have[:len(have)-size])
			switch {
			case r == '-' && keepsHyphen.MatchString(have):
			case r == '\u00ad' || (r == '-' || r == '‐') && unicode.IsLetter(before) && startsLower(l):
				b.Reset()
				b.WriteString(have[:len(have)-size])
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteString(l)
	}
	return b.String()
}

// tableRow reads a row as its cells with commas between.
func tableRow(t string) string {
	var cells []string
	for c := range strings.SplitSeq(strings.Trim(t, "| "), "|") {
		if c = strings.TrimSpace(c); c != "" {
			cells = append(cells, c)
		}
	}
	row := strings.Join(cells, ", ")
	if row != "" && !endsSentence(row) {
		row += "."
	}
	return row
}

// Clean takes out of a paragraph what isn't for reading aloud.
func Clean(t string) string {
	t = image.ReplaceAllString(t, "")
	t = link.ReplaceAllString(t, "$1")
	t = footnote.ReplaceAllString(t, "")
	t = address.ReplaceAllStringFunc(t, siteName)
	t = tag.ReplaceAllString(t, " ")
	t = codeTick.ReplaceAllString(t, "$1")
	t = strong.ReplaceAllString(t, "$2")
	t = emph.ReplaceAllString(t, "$1$2$3")
	t = escaped.ReplaceAllString(t, "$1")
	t = strings.NewReplacer("ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi", "ﬄ", "ffl", "\u00a0", " ", "\u00ad", "",
		"&amp;", "&", "( )", "", "()", "").Replace(t)
	t = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return ' '
		case r == '°' || r == '©' || r == '®' || r == '™':
			return r
		case unicode.Is(unicode.So, r), unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Co, r),
			r == '\ufe0f', r == utf8.RuneError, r >= 0x1f3fb && r <= 0x1f3ff:
			return -1 // emoji, invisible marks, letters of a font nobody else has
		}
		return r
	}, t)
	t = strings.Join(strings.Fields(t), " ")
	for _, p := range []string{".", ",", ";", ":", "!", "?", ")"} {
		t = strings.ReplaceAll(t, " "+p, p)
	}
	return t
}

// siteName says a web address as the name of its site.
func siteName(a string) string {
	end := ""
	a = strings.Trim(a, "<>")
	for a != "" && strings.ContainsRune(".,;:!?)\"'", rune(a[len(a)-1])) {
		end = a[len(a)-1:] + end
		a = a[:len(a)-1]
	}
	if !strings.Contains(a, "://") {
		a = "https://" + a
	}
	u, err := url.Parse(a)
	if err != nil {
		return end
	}
	return strings.TrimPrefix(u.Hostname(), "www.") + end
}

// split cuts a long paragraph at the ends of sentences, or where a sentence that long can be cut.
func split(t string) []string {
	var out []string
	for {
		r := []rune(t)
		if len(r) <= maxPiece {
			return append(out, t)
		}
		cut := 0
		for i := 40; i < maxPiece; i++ { // after a full stop and before a new sentence
			if r[i] == ' ' && strings.ContainsRune(".!?…”\")", r[i-1]) && !unicode.IsLower(r[i+1]) && !shortened(r[:i]) {
				cut = i
			}
		}
		for _, marks := range []string{";:", ",–—", ""} {
			for i := maxPiece - 1; cut == 0 && i > maxPiece/3; i-- {
				if r[i] == ' ' && (marks == "" || strings.ContainsRune(marks, r[i-1])) {
					cut = i
				}
			}
		}
		if cut == 0 {
			cut = maxPiece
		}
		out = append(out, strings.TrimSpace(string(r[:cut])))
		t = strings.TrimSpace(string(r[cut:]))
	}
}

// shortened reports whether text ends in a short form like "Dr." or "J." rather than a sentence.
func shortened(r []rune) bool {
	if len(r) == 0 || r[len(r)-1] != '.' {
		return false
	}
	i := len(r) - 1
	for i > 0 && r[i-1] != ' ' && r[i-1] != '(' {
		i--
	}
	word := strings.ToLower(string(r[i : len(r)-1]))
	return utf8.RuneCountInString(word) < 2 && !strings.ContainsAny(word, "0123456789") || slices.Contains([]string{"dr", "mr", "mrs", "ms", "prof", "st", "vs", "no", "fig", "etc", "e.g", "i.e", "jr", "sr", "inc", "nr", "bzw", "ca", "z.b"}, word)
}
