// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/docx"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// fakeTranslate puts words in capitals. It loses the marks in a passage about trouble, and doesn't
// know what to say about a riddle.
func fakeTranslate(prompt, text string) string {
	switch {
	case strings.Contains(text, "riddle"):
		return ""
	case strings.Contains(text, "trouble") && strings.Contains(text, "<"):
		return strings.ToUpper(docx.StripMarks(text))
	case strings.Contains(prompt, "whisper"):
		return "Here is the translation:\n\n" + strings.ToLower(text) + "\n\n(Note: whispered.)"
	}
	return strings.ToUpper(text)
}

func wordFile(paragraphs ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("[Content_Types].xml")
	io.WriteString(w, `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	w, _ = z.Create("word/document.xml")
	io.WriteString(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, p := range paragraphs {
		p = strings.NewReplacer("[", `</w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">`, "]", `</w:t></w:r><w:r><w:t xml:space="preserve">`).Replace(p)
		io.WriteString(w, `<w:p><w:r><w:t xml:space="preserve">`+p+`</w:t></w:r></w:p>`)
	}
	io.WriteString(w, `</w:body></w:document>`)
	z.Close()
	return b.Bytes()
}

// inWord is a document's words, a paragraph on each line, with the bold ones in [brackets].
func inWord(t *testing.T, file []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	s := regexp.MustCompile(`<w:b/></w:rPr><w:t[^>]*>([^<]*)`).ReplaceAllString(string(b), ">[$1]")
	s = strings.ReplaceAll(s, "</w:p>", "\n")
	return strings.TrimSpace(regexp.MustCompile(`<[^>]*>|^>|>`).ReplaceAllString(s, ""))
}

func (c *client) translate(chat, name, to, wishes string, file []byte) (int, string) {
	c.h.t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	form.WriteField("to", to)
	form.WriteField("wishes", wishes)
	w, _ := form.CreateFormFile("file", name)
	w.Write(file)
	form.Close()
	req, _ := http.NewRequest("POST", c.h.ts.URL+"/api/chats/"+chat+"/translate", &b)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	said, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(said)
}

func (h *harness) roomy() {
	h.t.Helper()
	file := h.dir + "/roomy.gguf"
	os.WriteFile(file, []byte("GGUF fake model"), 0o644)
	if err := h.st.SaveModel(&store.Model{ID: "roomy", Name: "Roomy", Source: "file", Path: file}); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) finished(chat string) []store.Message {
	h.t.Helper()
	for i := 0; i < 400; i++ {
		if !h.srv.jobs.running(chat) {
			msgs, err := h.st.Messages(chat)
			if err != nil {
				h.t.Fatal(err)
			}
			return msgs
		}
		time.Sleep(25 * time.Millisecond)
	}
	h.t.Fatal("still being written")
	return nil
}

func (c *client) get(path string) (int, http.Header, []byte) {
	c.h.t.Helper()
	req, _ := http.NewRequest("GET", c.h.ts.URL+path, nil)
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

func TestTranslateDocument(t *testing.T) {
	h := newHarness(t)
	h.roomy()
	chris := h.client()
	chris.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	newChat := func() string {
		var c store.Chat
		chris.do("POST", "/api/chats", map[string]string{}, &c)
		return c.ID
	}
	id := newChat()
	doc := wordFile("The first page", "Some [bold words] here", "42", "It has [real trouble] today", "The first page")

	for _, bad := range []struct {
		to   string
		file []byte
		say  string
	}{{"xx", doc, "language"}, {"es", []byte("%PDF-1.7"), "Word document"}, {"es", []byte("\xd0\xcf\x11\xe0"), ".doc"}, {"es", wordFile("42"), "no words"}} {
		if code, said := chris.translate(id, "a.docx", bad.to, "", bad.file); code != 400 || !strings.Contains(said, bad.say) {
			t.Errorf("%s: %d %s", bad.say, code, said)
		}
	}
	if msgs := h.finished(id); len(msgs) != 0 {
		t.Fatalf("left behind: %+v", msgs)
	}

	if code, said := chris.translate(id, `Årsrapport: 2026.docx`, "es", "", doc); code != 200 || !strings.Contains(said, "Årsrapport 2026") {
		t.Fatalf("start: %d %s", code, said)
	}
	msgs := h.finished(id)
	if len(msgs) != 2 || len(msgs[0].Files) != 1 || len(msgs[1].Files) != 1 || msgs[0].Content != "Translate this document into Spanish." {
		t.Fatalf("messages: %+v", msgs)
	}
	if f := msgs[1].Files[0]; f.Name != "Årsrapport 2026 (Spanish).docx" || f.Data != nil || f.Size == 0 {
		t.Errorf("file: %+v", f)
	}
	if strings.Contains(msgs[1].Content, "manage") {
		t.Error(msgs[1].Content)
	}
	path := fmt.Sprintf("/api/chats/%s/files/%d", id, msgs[1].Files[0].ID)
	code, head, file := chris.get(path)
	if got := inWord(t, file); code != 200 || got != "THE FIRST PAGE\nSOME [BOLD WORDS] HERE\n42\nIT HAS [REAL TROUBLE] TODAY\nTHE FIRST PAGE" {
		t.Errorf("%d %q", code, got)
	}
	if _, p, err := mime.ParseMediaType(head.Get("Content-Disposition")); err != nil || p["filename"] != "Årsrapport 2026 (Spanish).docx" {
		// Go doesn't take a file name given both ways; browsers do.
		if d := head.Get("Content-Disposition"); !strings.Contains(d, "filename*=UTF-8''%C3%85rsrapport%202026%20%28Spanish%29.docx") || !strings.Contains(d, `filename="rsrapport 2026 Spanish.docx"`) {
			t.Errorf("name: %s", d)
		}
	}
	// What's on the disk doesn't say what's in the document.
	var raw []byte
	var name string
	h.st.DB.QueryRow(`SELECT name,data FROM message_files WHERE id=?`, msgs[0].Files[0].ID).Scan(&name, &raw)
	if len(raw) == 0 || bytes.Contains(raw, []byte("PK")) && bytes.Contains(raw, []byte("document.xml")) || strings.Contains(name, "rapport") {
		t.Error("the document isn't encrypted")
	}

	// Someone else can't have it.
	chris.do("POST", "/api/admin/users", map[string]any{"username": "eva", "password": "another-password"}, nil)
	eva := h.client()
	eva.do("POST", "/api/login", map[string]string{"username": "eva", "password": "another-password"}, nil)
	if code, _, _ := eva.get(path); code != 404 {
		t.Errorf("someone else: %d", code)
	}

	// Try again makes another, and the old one goes.
	chris.do("POST", "/api/chats/"+id+"/truncate", map[string]any{"fromId": msgs[1].ID}, nil)
	evs := chris.stream(id, map[string]any{"regenerate": true}, nil)
	if done := ofType(evs, "done"); done == nil || len(done.Message.Files) != 1 {
		t.Errorf("again: %+v", evs)
	}
	if code, _, _ := chris.get(path); code != 404 {
		t.Errorf("the old translation is still there: %d", code)
	}

	// Copies and saved chats have the files.
	var branch store.Chat
	chris.do("POST", "/api/chats/"+id+"/branch", map[string]any{}, &branch)
	copied := h.finished(branch.ID)
	if len(copied) != 2 || len(copied[1].Files) != 1 {
		t.Fatalf("branch: %+v", copied)
	}
	if f, err := h.st.FileData(branch.ID, copied[1].Files[0].ID); err != nil || !strings.Contains(inWord(t, f.Data), "THE FIRST PAGE") {
		t.Errorf("branch: %v", err)
	}
	_, _, saved := chris.get("/api/chats/" + id + "/export?format=json")
	chris.do("DELETE", "/api/chats/"+id, nil, nil)
	var n int
	h.st.DB.QueryRow(`SELECT COUNT(*) FROM message_files WHERE chat_id=?`, id).Scan(&n)
	if n != 0 {
		t.Errorf("%d files outlived their chat", n)
	}
	var res importResult
	if code := chris.do("POST", "/api/import", json.RawMessage(saved), &res); code != 200 {
		t.Fatalf("import: %d", code)
	}
	back := h.finished(res.ChatID)
	if len(back) != 2 || len(back[0].Files) != 1 {
		t.Fatalf("import: %+v", back)
	}
	if f, err := h.st.FileData(res.ChatID, back[0].Files[0].ID); err != nil || !bytes.Equal(f.Data, doc) {
		t.Errorf("import: %v", err)
	}
	// A question later on isn't a translation, and the model hears that it can't see the document.
	if body := h.srv.buildRequest(&store.Chat{}, &store.Model{}, back, false, false); !strings.Contains(fmt.Sprint(body["messages"]), unseenFile) {
		t.Error("the model isn't told about the document")
	}
}

func TestTranslateParts(t *testing.T) {
	h := newHarness(t)
	h.roomy()
	chris := h.client()
	chris.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	run := func(wishes string, stop bool, paragraphs ...string) (string, string) {
		t.Helper()
		var c store.Chat
		chris.do("POST", "/api/chats", map[string]string{}, &c)
		if code, said := chris.translate(c.ID, "a.docx", "de", wishes, wordFile(paragraphs...)); code != 200 {
			t.Fatalf("%d %s", code, said)
		}
		if stop {
			time.Sleep(1500 * time.Millisecond)
			chris.do("POST", "/api/chats/"+c.ID+"/stop", nil, nil)
		}
		msgs := h.finished(c.ID)
		last := msgs[len(msgs)-1]
		if len(last.Files) == 0 {
			return last.Content, ""
		}
		f, err := h.st.FileData(c.ID, last.Files[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		return last.Content, inWord(t, f.Data)
	}
	if said, got := run("whisper", false, "Good Morning"); got != "good morning" {
		t.Errorf("wishes: %q %q", said, got)
	}
	if said, got := run("", false, "Good Morning", "A riddle"); got != "GOOD MORNING\nA riddle" || !strings.Contains(said, "one passage") {
		t.Errorf("one left: %q %q", said, got)
	}
	if said, got := run("", false, "A riddle"); got != "" || !strings.Contains(said, "Pick another model") {
		t.Errorf("none done: %q %q", said, got)
	}
	if said, got := run("", true, "Good Morning", "Take your time", "Good night"); got != "GOOD MORNING\nTake your time\nGood night" || !strings.Contains(said, "stopped part-way") {
		t.Errorf("stopped: %q %q", said, got)
	}
}

func TestOnlyTranslation(t *testing.T) {
	long := strings.Repeat("Some words in a row. ", 10)
	for _, c := range []struct{ source, said, want string }{
		{"Hello", "Hola", "Hola"},
		{"Hello", "Here is the translation:\nHola", "Hola"},
		{"Note:", "Nota:", "Nota:"},
		{"Hello", "\"Hola\"\n\nNote: this is informal.", "Hola"},
		{"“Hello”", "“Hola”", "“Hola”"},
		{"Hello", "```\nHola\n```", "Hola"},
		{"Hello", "  ", ""},
		{"Hello", strings.Repeat("Hola ", 100), ""},
		{long, "Sí.", ""},
		{long, long[:60] + "\n" + long[60:], strings.TrimSpace(long[:60]) + " " + strings.TrimSpace(long[60:])},
	} {
		if got, err := onlyTranslation(c.source, c.said, false); got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%q: got %q, %v", c.said, got, err)
		}
	}
}

func TestSentences(t *testing.T) {
	text := "First one here. Second <1>is bold. And goes</1> on. Third one! 第四。Fifth"
	parts := sentences(text, 20)
	if strings.Join(parts, "") != text || len(parts) != 4 || !strings.HasSuffix(parts[1], "</1> on. ") {
		t.Errorf("%q", parts)
	}
	if got := sentences(text, 1000); len(got) != 1 {
		t.Errorf("%q", got)
	}
}

// The page's list of languages is the same as the server's.
func TestLanguagesOnThePage(t *testing.T) {
	js, err := os.ReadFile("../../web/static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const LANGS = '([^']+)'`).FindSubmatch(js)
	if m == nil {
		t.Fatal("no LANGS in app.js")
	}
	var here []string
	for _, l := range languages {
		here = append(here, l.code)
	}
	if string(m[1]) != strings.Join(here, " ") {
		t.Errorf("app.js has %s\nthe server has %s", m[1], strings.Join(here, " "))
	}
}
