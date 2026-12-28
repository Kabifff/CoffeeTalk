// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package docx

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

const (
	typesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/word/header1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/></Types>`
	ns        = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
	stylesXML = `<w:styles ` + ns + `><w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="22"/><w:lang w:val="en-US" w:eastAsia="en-US" w:bidi="ar-SA"/></w:rPr></w:rPrDefault></w:docDefaults></w:styles>`
)

func file(t *testing.T, body string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range [][2]string{{"[Content_Types].xml", typesXML},
		{"word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\r\n" + `<w:document ` + ns + `><w:body>` + body + `</w:body></w:document>`},
		{"word/styles.xml", stylesXML},
		{"word/header1.xml", `<w:hdr ` + ns + `><w:p><w:r><w:t>Head line</w:t></w:r></w:p></w:hdr>`},
		{"word/media/a.png", "not really a picture"}} {
		w, _ := z.Create(f[0])
		io.WriteString(w, f[1])
	}
	z.Close()
	return b.Bytes()
}

func open(t *testing.T, body string, lang Language) *Doc {
	t.Helper()
	d, err := Open(file(t, body), lang)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// saved is what a file in the document says after saving, without the root element.
func saved(t *testing.T, d *Doc, name string) string {
	t.Helper()
	var b bytes.Buffer
	if err := d.Save(&b); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	if _, err := parse(got); err != nil {
		t.Fatalf("%s isn't XML any more: %v\n%s", name, err, got)
	}
	s := string(got)
	s = strings.TrimSuffix(s, `</w:body></w:document>`)
	if i := strings.Index(s, "<w:body>"); i >= 0 {
		s = s[i+len("<w:body>"):]
	}
	return s
}

var spanish = Language{Tag: "es-ES"}

func TestNewWords(t *testing.T) {
	const bold = `<w:rPr><w:b/></w:rPr>`
	for _, c := range []struct{ name, in, text, say, out string }{
		{"words cut up into runs",
			`<w:p w:rsidR="1"><w:pPr><w:jc w:val="center"/></w:pPr><w:r w:rsidR="2"><w:t xml:space="preserve">Good </w:t></w:r><w:proofErr w:type="spellStart"/><w:r><w:rPr><w:lang w:val="en-US"/></w:rPr><w:t>morn</w:t></w:r><w:r><w:t>ing &amp; more</w:t></w:r></w:p>`,
			`Good morning & more`, "Buenos días & más",
			`<w:p w:rsidR="1"><w:pPr><w:jc w:val="center"/></w:pPr><w:r w:rsidR="2"><w:t xml:space="preserve">Buenos días &amp; más</w:t></w:r></w:p>`},
		{"bold words move",
			`<w:p><w:r><w:t xml:space="preserve">A </w:t></w:r><w:r>` + bold + `<w:t xml:space="preserve">red </w:t></w:r><w:r><w:t>house here</w:t></w:r></w:p>`,
			`A <1>red</1> house here`, "Una casa <1>roja</1> aquí",
			`<w:p><w:r><w:t xml:space="preserve">Una casa </w:t></w:r><w:r>` + bold + `<w:t xml:space="preserve">roja</w:t></w:r><w:r><w:t xml:space="preserve"> aquí</w:t></w:r></w:p>`},
		{"a link and a footnote",
			`<w:p><w:bookmarkStart w:id="0" w:name="x"/><w:r><w:t xml:space="preserve">See </w:t></w:r><w:hyperlink r:id="rId4"><w:r><w:t>our site</w:t></w:r></w:hyperlink><w:r><w:footnoteReference w:id="2"/></w:r><w:r><w:t xml:space="preserve"> for all of it.</w:t></w:r><w:bookmarkEnd w:id="0"/></w:p>`,
			`See <1>our site</1><2/> for all of it.`, "Todo está en <1>nuestro sitio</1><2/>.",
			`<w:p><w:bookmarkStart w:id="0" w:name="x"/><w:r><w:t xml:space="preserve">Todo está en </w:t></w:r><w:hyperlink r:id="rId4"><w:r><w:t xml:space="preserve">nuestro sitio</w:t></w:r></w:hyperlink><w:r><w:footnoteReference w:id="2"/></w:r><w:r><w:t xml:space="preserve">.</w:t></w:r><w:bookmarkEnd w:id="0"/></w:p>`},
		{"a page number is left alone",
			`<w:p><w:r><w:t xml:space="preserve">Page </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>one</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r><w:r><w:t xml:space="preserve"> of it</w:t></w:r></w:p>`,
			`Page <1/> of it`, "Página <1/>",
			`<w:p><w:r><w:t xml:space="preserve">Página </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>one</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`},
		{"a link made with a field",
			`<w:p><w:r><w:t xml:space="preserve">Read </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> HYPERLINK "https://x.org" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r>` + bold + `<w:t>this</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`,
			`Read <1>this</1>`, "<1>Esto</1> hay que leer",
			`<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> HYPERLINK "https://x.org" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r>` + bold + `<w:t xml:space="preserve">Esto</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r><w:r><w:t xml:space="preserve"> hay que leer</w:t></w:r></w:p>`},
	} {
		d := open(t, c.in, spanish)
		if d.Passages[0].Text != c.text {
			t.Errorf("%s: read %q", c.name, d.Passages[0].Text)
			continue
		}
		if err := d.Passages[0].Set(c.say); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := saved(t, d, "word/document.xml"); got != c.out {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.out)
		}
	}
}

func TestUntouched(t *testing.T) {
	body := `<w:p><w:r><w:t>12.50</w:t></w:r></w:p><w:p><w:r><w:t>https://example.org/a</w:t></w:r></w:p><w:p><w:r><w:rPr><w:rFonts w:ascii="Wingdings"/></w:rPr><w:t>abc</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Some words</w:t><w:lastRenderedPageBreak/></w:r></w:p><!-- a note --><w:sectPr><w:pgSz w:w="1"/></w:sectPr>`
	d := open(t, body, spanish)
	if len(d.Passages) != 2 { // and the header
		t.Fatalf("passages: %+v", d.Passages)
	}
	if got := saved(t, d, "word/document.xml"); got != body {
		t.Errorf("changed without new words:\n%s", got)
	}
	if got := saved(t, d, "word/media/a.png"); got != "not really a picture" {
		t.Error("the picture changed")
	}
	if got := saved(t, d, "word/styles.xml"); !strings.Contains(got, `<w:lang w:val="es-ES" w:eastAsia="en-US" w:bidi="ar-SA"/>`) {
		t.Errorf("language: %s", got)
	}
}

func TestLines(t *testing.T) {
	// A contents line in a link, a text box, a tracked change and a box to fill in.
	d := open(t, `<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> TOC \o </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>`+
		`<w:hyperlink w:anchor="a"><w:r><w:t>First part</w:t></w:r><w:r><w:tab/></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText>PAGEREF a</w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>3</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:hyperlink></w:p>`+
		`<w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wp:anchor><w:txbxContent><w:p><w:r><w:t>In a box</w:t></w:r></w:p></w:txbxContent></wp:anchor></w:drawing></mc:Choice></mc:AlternateContent></w:r><w:r><w:t>Beside it</w:t></w:r></w:p>`+
		`<w:p><w:r><w:t xml:space="preserve">We </w:t></w:r><w:del w:id="1"><w:r><w:delText>never</w:delText></w:r></w:del><w:ins w:id="2"><w:r><w:t>always</w:t></w:r></w:ins><w:r><w:t xml:space="preserve"> agree on that</w:t></w:r></w:p>`+
		`<w:p><w:r><w:t xml:space="preserve">Name: </w:t></w:r><w:sdt><w:sdtPr/><w:sdtContent><w:r><w:t>Write it here</w:t></w:r></w:sdtContent></w:sdt></w:p>`, spanish)
	var texts []string
	for _, p := range d.Passages {
		texts = append(texts, p.Text)
		if err := p.Set(strings.ToUpper(p.Text)); err != nil {
			t.Error(p.Text, err)
		}
	}
	if got := strings.Join(texts, "|"); got != "First part|Beside it|In a box|We <1>always</1> agree on that|Write it here|Name:|Head line" {
		t.Errorf("passages: %s", got)
	}
	got := saved(t, d, "word/document.xml")
	for _, want := range []string{
		`<w:hyperlink w:anchor="a"><w:r><w:t xml:space="preserve">FIRST PART</w:t></w:r><w:r><w:tab/></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText>PAGEREF a`,
		`<w:txbxContent><w:p><w:r><w:t xml:space="preserve">IN A BOX</w:t></w:r></w:p></w:txbxContent>`,
		`<w:del w:id="1"><w:r><w:delText>never</w:delText></w:r></w:del>`,
		`<w:ins w:id="2"><w:r><w:t xml:space="preserve">ALWAYS</w:t></w:r></w:ins>`,
		`<w:sdtContent><w:r><w:t xml:space="preserve">WRITE IT HERE</w:t></w:r></w:sdtContent>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if got := saved(t, d, "word/header1.xml"); !strings.Contains(got, "HEAD LINE") {
		t.Errorf("header: %s", got)
	}
}

func TestWrongMarks(t *testing.T) {
	d := open(t, `<w:p><w:r><w:t xml:space="preserve">Very long words with </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>bold</w:t></w:r><w:r><w:footnoteReference w:id="2"/></w:r><w:r><w:t xml:space="preserve"> in them.</w:t></w:r></w:p>`, spanish)
	p := d.Passages[0]
	for _, bad := range []string{"", "none", "<1>a</1>", "<1>a<2/></1>", "<1>a</1><2/><2/>", "<1></1><2/>", "<1>a<2/>", "<1/><2/>", "</1>a<1><2/>", "<1>a</1><2/><3/>"} {
		if p.Set(bad) == nil {
			t.Errorf("took %q", bad)
		}
	}
	if err := p.Set("x < 1 >a</1 > <2></2>"); !errors.Is(err, ErrMarks) {
		t.Error(err)
	}
	if got := p.Pieces(); strings.Join(got, "|") != "Very long words with |bold|| in them." {
		t.Errorf("pieces: %q", got)
	}
	p.SetPieces([]string{"Palabras con", "negrita", "", "dentro."})
	got := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(saved(t, d, "word/document.xml"), "")
	if got != "Palabras con negrita dentro." {
		t.Errorf("pieces gave %q", got)
	}
}

func TestRightToLeft(t *testing.T) {
	d := open(t, `<w:tbl><w:tblPr><w:tblStyle w:val="a"/><w:tblW w:w="0"/></w:tblPr></w:tbl><w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/><w:sz w:val="40"/><w:lang w:val="en-US"/></w:rPr><w:t>Hello there</w:t></w:r></w:p>`, Language{Tag: "ar-SA", RTL: true})
	d.Passages[0].Set("مرحبا")
	want := `<w:tbl><w:tblPr><w:tblStyle w:val="a"/><w:bidiVisual/><w:tblW w:w="0"/></w:tblPr></w:tbl><w:p><w:pPr><w:keepNext/><w:bidi/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/><w:bCs/><w:sz w:val="40"/><w:szCs w:val="40"/><w:rtl/></w:rPr><w:t xml:space="preserve">مرحبا</w:t></w:r></w:p>`
	if got := saved(t, d, "word/document.xml"); got != want {
		t.Errorf("got %s", got)
	}
}

func TestRightToLeftNumbers(t *testing.T) {
	d := open(t, `<w:p/><w:p><w:r><w:t>8:00–10:00</w:t></w:r></w:p>`, Language{Tag: "ar-SA", RTL: true})
	want := `<w:p/><w:p><w:pPr><w:bidi/></w:pPr><w:r><w:t>8:00–10:00</w:t></w:r></w:p>`
	if got := saved(t, d, "word/document.xml"); got != want {
		t.Errorf("got %s", got)
	}
}

func TestNotWord(t *testing.T) {
	if _, err := Open([]byte("hello"), spanish); !errors.Is(err, ErrNotWord) {
		t.Error(err)
	}
	if _, err := Open([]byte("\xd0\xcf\x11\xe0 old"), spanish); !errors.Is(err, ErrOldWord) {
		t.Error(err)
	}
	if _, err := Open(file(t, `<w:p>`), spanish); !errors.Is(err, ErrDamaged) {
		t.Error(err)
	}
}

// TestRealFile puts a real document through with its words in capitals: DOCX_IN=a.docx DOCX_OUT=b.docx.
func TestRealFile(t *testing.T) {
	if os.Getenv("DOCX_IN") == "" {
		t.Skip("no DOCX_IN")
	}
	b, err := os.ReadFile(os.Getenv("DOCX_IN"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(b, spanish)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Passages {
		t.Log(p.Text)
		if err := p.Set(strings.ToUpper(p.Text)); err != nil {
			t.Errorf("%q: %v", p.Text, err)
		}
	}
	var out bytes.Buffer
	if err := d.Save(&out); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("DOCX_OUT"), out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
