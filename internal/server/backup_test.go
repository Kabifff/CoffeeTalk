// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// raw sends body as it is and returns the answer whole.
func (c *client) raw(method, path string, body []byte, password string) (int, []byte, http.Header) {
	c.h.t.Helper()
	req, _ := http.NewRequest(method, c.h.ts.URL+path, bytes.NewReader(body))
	req.Header.Set("X-Kaffeprat", "1")
	if password != "" {
		req.Header.Set("X-Backup-Password", url.QueryEscape(password))
	}
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		c.h.t.Fatal(err)
	}
	return resp.StatusCode, b, resp.Header
}

func (c *client) imports(file []byte, password string) importResult {
	c.h.t.Helper()
	code, b, _ := c.raw("POST", "/api/import", file, password)
	var r importResult
	if code != 200 || json.Unmarshal(b, &r) != nil {
		c.h.t.Fatalf("import answered %d %s", code, b)
	}
	return r
}

func (c *client) download(password string) ([]byte, string) {
	c.h.t.Helper()
	var t struct {
		URL string `json:"url"`
	}
	if code := c.do("POST", "/api/backup", map[string]string{"password": password}, &t); code != 200 {
		c.h.t.Fatalf("backup answered %d", code)
	}
	code, b, head := c.raw("GET", t.URL, nil, "")
	if code != 200 {
		c.h.t.Fatalf("download answered %d %s", code, b)
	}
	return b, head.Get("Content-Disposition")
}

type chatView struct {
	Chat      store.Chat      `json:"chat"`
	Messages  []store.Message `json:"messages"`
	Knowledge []string        `json:"knowledge"`
}

const picture = "data:image/png;base64,iVBORw0KGgo="

// fill gives a person one of everything, and returns the chat.
func fill(t *testing.T, h *harness, c *client) string {
	t.Helper()
	var me store.User
	c.do("GET", "/api/me", nil, &me)
	model := h.addModel(t)
	var p store.Project
	c.do("POST", "/api/projects", map[string]any{"name": "Radio", "instructions": "Be brief", "files": []map[string]string{{"name": "a.txt", "text": "144 MHz"}}}, &p)
	var a store.Assistant
	c.do("POST", "/api/assistants", map[string]string{"name": "Coach", "instructions": "Roast lightly", "model": model}, &a)
	k := &store.Knowledge{Name: "Manuals", EmbedModel: model}
	if err := h.st.SaveKnowledge(me.ID, k); err != nil {
		t.Fatal(err)
	}
	if _, err := h.st.AddKnowledgeDoc(me.ID, k.ID, "manual.pdf", 11, []store.Chunk{{Text: "press\nPTT", Where: "page 3", Vec: []float32{.5, -1}}}); err != nil {
		t.Fatal(err)
	}
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{"title": "Ølsuppe & kaffe", "assistantId": a.ID, "projectId": p.ID, "knowledge": []string{k.ID}}, &chat)
	for _, m := range []store.Message{
		{UserID: me.ID, Role: "user", Content: "What's this?\n\n---\n\nTwo parts", Images: []string{picture}},
		{Role: "assistant", Content: "A picture", Reasoning: "Hmm", Model: model, Tokens: 7, CtxUsed: 90, CtxSize: 100, Cut: store.CutLimit, Sources: []store.Source{{N: 1, Doc: "manual.pdf"}},
			Parts: []store.Part{{Type: "tool", Tool: &store.ToolUse{ID: "x", Name: "clock", Status: "asking"}}, {Type: "text", Text: "A picture"}}},
	} {
		m.ChatID = chat.ID
		if err := h.st.AddMessage(&m); err != nil {
			t.Fatal(err)
		}
	}
	h.st.DB.Exec(`UPDATE chats SET created_at=1000,updated_at=2000,pinned=1 WHERE id=?`, chat.ID)
	h.st.DB.Exec(`UPDATE messages SET created_at=1500 WHERE chat_id=?`, chat.ID)
	if _, err := h.st.AddMemory(me.ID, &store.Memory{Text: "Likes øl", ChatID: chat.ID, CreatedAt: 1200, UpdatedAt: 1300}); err != nil {
		t.Fatal(err)
	}
	var tmp store.Chat
	c.do("POST", "/api/chats", map[string]any{"temporary": true}, &tmp)
	return chat.ID
}

func newPerson(t *testing.T, name string) (*harness, *client) {
	h := newHarness(t)
	c := h.client()
	if code := c.do("POST", "/api/setup", map[string]string{"username": name, "password": "coffee-and-radio"}, nil); code != 200 {
		t.Fatalf("setup answered %d", code)
	}
	return h, c
}

func TestBackupToAnotherComputer(t *testing.T) {
	h, c := newPerson(t, "chris")
	id := fill(t, h, c)
	for _, password := range []string{"", "blåbær & kaffe"} {
		file, name := c.download(password)
		if ext := map[bool]string{true: ".zip", false: ".ctbackup"}[password == ""]; !strings.Contains(name, ext) {
			t.Fatalf("named %s", name)
		}
		if password != "" && (bytes.Contains(file, []byte("PK\x03\x04")) || bytes.Contains(file, []byte("chats/"))) {
			t.Fatal("the zip shows in a backup with a password")
		}
		h2, c2 := newPerson(t, "someone")
		// Another account first, so the same user ID means someone else there.
		if password != "" {
			for _, wrong := range []string{"", "nope"} {
				if code, _, _ := c2.raw("POST", "/api/import", file, wrong); code != http.StatusLocked {
					t.Fatalf("wrong password answered %d", code)
				}
			}
			bad := append([]byte{}, file...)
			bad[len(bad)-1]++
			if code, _, _ := c2.raw("POST", "/api/import", bad, password); code == 200 {
				t.Fatal("a damaged backup came back")
			}
		}
		one := imported{Added: 1}
		if r := c2.imports(file, password); r.Chats != one || r.Projects != one || r.Assistants != one || r.Knowledge != one || r.Memories != one {
			t.Fatalf("brought back %+v", r)
		}
		same := imported{Kept: 1}
		if r := c2.imports(file, password); r.Chats != same || r.Projects != same || r.Assistants != same || r.Knowledge != same || r.Memories != same {
			t.Fatalf("the second time %+v", r)
		}
		var v chatView
		c2.do("GET", "/api/chats/"+id, nil, &v)
		var me store.User
		c2.do("GET", "/api/me", nil, &me)
		if v.Chat.Title != "Ølsuppe & kaffe" || v.Chat.SystemPrompt != "Roast lightly" || !v.Chat.Pinned || v.Chat.CreatedAt != 1000 || v.Chat.UpdatedAt != 2000 ||
			v.Chat.ProjectID == "" || v.Chat.AssistantID == "" || len(v.Knowledge) != 1 || v.Chat.Model != "" || len(v.Messages) != 2 {
			t.Fatalf("chat came back as %+v", v)
		}
		q, a := v.Messages[0], v.Messages[1]
		if q.UserID != me.ID || q.CreatedAt != 1500 || len(q.Images) != 1 || a.Reasoning != "Hmm" || a.Tokens != 7 || a.CtxUsed != 90 || a.CtxSize != 100 || a.Cut != store.CutLimit || len(a.Sources) != 1 || a.Parts[0].Tool.Status != "error" {
			t.Fatalf("messages came back as %+v", v.Messages)
		}
		p, err := h2.st.GetProject(me.ID, v.Chat.ProjectID)
		if err != nil || p.Instructions != "Be brief" || p.Files[0].Text != "144 MHz" {
			t.Fatalf("project %+v %v", p, err)
		}
		chunks, err := h2.st.KnowledgeChunks(me.ID, v.Knowledge[0])
		if err != nil || len(chunks) != 1 || chunks[0].Text != "press\nPTT" || chunks[0].Where != "page 3" || chunks[0].DocName != "manual.pdf" || len(chunks[0].Vec) != 0 {
			t.Fatalf("knowledge %+v %v", chunks, err)
		}
		if m, err := h2.st.Memories(me.ID); err != nil || len(m) != 1 || m[0].Text != "Likes øl" || m[0].ChatID != id || m[0].CreatedAt != 1200 || m[0].UpdatedAt != 1300 {
			t.Fatalf("memories %+v %v", m, err)
		}
		var raw string
		h2.st.DB.QueryRow(`SELECT content FROM messages LIMIT 1`).Scan(&raw)
		if !strings.HasPrefix(raw, "kpe1:") {
			t.Fatalf("saved unencrypted: %q", raw)
		}
	}
}

// Two people on one computer: nobody gets at the other's things, and a backup brought into another
// account is that account's own.
func TestBackupIsPersonal(t *testing.T) {
	h, c := newPerson(t, "chris")
	id := fill(t, h, c)
	c.do("POST", "/api/admin/users", map[string]any{"username": "ann", "password": "radio-and-coffee"}, nil)
	ann := h.client()
	if code := ann.do("POST", "/api/login", map[string]string{"username": "ann", "password": "radio-and-coffee"}, nil); code != 200 {
		t.Fatalf("login answered %d", code)
	}
	var link struct {
		URL string `json:"url"`
	}
	c.do("POST", "/api/backup", map[string]string{}, &link)
	if code := ann.do("GET", link.URL, nil, nil); code != 404 {
		t.Fatalf("someone else's download answered %d", code)
	}
	if code := ann.do("POST", "/api/backup", map[string]string{"folder": t.TempDir()}, nil); code != 403 {
		t.Fatalf("saving to a folder answered %d", code)
	}
	empty, _ := ann.download("")
	z, _ := zip.NewReader(bytes.NewReader(empty), int64(len(empty)))
	if len(z.File) != 1 {
		t.Fatalf("ann's backup holds %d files", len(z.File))
	}
	file, _ := c.download("")
	for i := 0; i < 2; i++ {
		if r := ann.imports(file, ""); r.Chats != (imported{Added: 1 - i, Kept: i}) {
			t.Fatalf("time %d: %+v", i, r)
		}
	}
	var list []store.Chat
	ann.do("GET", "/api/chats", nil, &list)
	if len(list) != 1 || list[0].ID == id || list[0].Access != store.IsOwner {
		t.Fatalf("ann has %+v", list)
	}
	var v chatView
	c.do("GET", "/api/chats/"+id, nil, &v)
	if len(v.Messages) != 2 || v.Chat.OwnerName != "chris" {
		t.Fatalf("chris's chat changed: %+v", v.Chat)
	}
}

func TestBackupFolder(t *testing.T) {
	h, c := newPerson(t, "chris")
	id := fill(t, h, c)
	dir := filepath.Join(t.TempDir(), "CoffeeTalk backups")
	var made struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	for _, bad := range []string{"backups", h.dir, filepath.Join(h.dir, "inner")} {
		if code := c.do("POST", "/api/backup", map[string]string{"folder": bad}, nil); code != 400 {
			t.Fatalf("folder %q answered %d", bad, code)
		}
	}
	if code := c.do("POST", "/api/backup", map[string]string{"folder": dir, "password": "abc"}, &made); code != 200 {
		t.Fatalf("answered %d", code)
	}
	os.WriteFile(filepath.Join(dir, "CoffeeTalk backup ann 2026-12-26 10.00.00.zip"), nil, 0o600)
	os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600)
	var info struct {
		Folder string       `json:"folder"`
		Files  []backupFile `json:"files"`
	}
	c.do("GET", "/api/backup", nil, &info)
	if info.Folder != dir || len(info.Files) != 1 || info.Files[0].Name != made.Name || info.Files[0].Size != made.Size || !info.Files[0].Locked {
		t.Fatalf("listed %+v", info)
	}
	c.do("DELETE", "/api/chats/"+id, nil, nil)
	path := "/api/backup/files/" + url.PathEscape(made.Name)
	if code := c.do("POST", path+"/restore", map[string]string{"password": "x"}, nil); code != http.StatusLocked {
		t.Fatalf("wrong password answered %d", code)
	}
	var r importResult
	if code := c.do("POST", path+"/restore", map[string]string{"password": "abc"}, &r); code != 200 || r.Chats.Added != 1 || r.Projects.Kept != 1 {
		t.Fatalf("answered %d %+v", code, r)
	}
	for _, name := range []string{"notes.txt", "..%2Fkp.db", "CoffeeTalk backup ann 2026-12-26 10.00.00.zip"} {
		if code := c.do("DELETE", "/api/backup/files/"+strings.ReplaceAll(name, " ", "%20"), nil, nil); code != 404 {
			t.Fatalf("deleting %s answered %d", name, code)
		}
	}
	if code := c.do("DELETE", path, nil, nil); code != 200 {
		t.Fatalf("delete answered %d", code)
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Fatalf("%d files left", len(left))
	}
	// A move of the data folder waits for a backup, and the other way round.
	h.srv.backups.Add(1)
	if h.srv.movingBlocked() == "" || !h.srv.Busy() {
		t.Fatal("a backup doesn't hold up moving folders and updates")
	}
	h.srv.backups.Add(-1)
	h.srv.mover.Begin()
	if code, _, _ := c.raw("POST", "/api/import", []byte("{}"), ""); code != 503 {
		t.Fatalf("import while moving answered %d", code)
	}
}

func TestUsualBackupFolder(t *testing.T) {
	for _, x := range [][3]string{{"D:", "C:", `D:\CoffeeTalk backups`}, {"C:", "C:", ""}, {"c:", "C:", ""}, {"", "C:", ""}, {"D:", "", ""}} {
		if got := usualBackupFolder(x[0], x[1]); got != x[2] {
			t.Errorf("%v gave %q", x, got)
		}
	}
}

func TestImportOneChat(t *testing.T) {
	h, c := newPerson(t, "chris")
	id := fill(t, h, c)
	_, asJSON, _ := c.raw("GET", "/api/chats/"+id+"/export?format=json", nil, "")
	_, asMD, _ := c.raw("GET", "/api/chats/"+id+"/export", nil, "")

	// Still here and the same: nothing to add.
	if r := c.imports(asJSON, ""); r.ChatID != id || r.Chats.Kept != 1 {
		t.Fatalf("same chat: %+v", r)
	}
	// Here, but changed since: the saved one comes in beside it.
	c.do("POST", "/api/chats/"+id+"/truncate", map[string]any{"fromId": firstMessage(t, h, id)}, nil)
	r := c.imports(asJSON, "")
	var v chatView
	c.do("GET", "/api/chats/"+r.ChatID, nil, &v)
	if r.ChatID == id || len(v.Messages) != 2 || !strings.HasSuffix(v.Chat.Title, "(imported)") || v.Chat.ProjectID == "" || len(v.Knowledge) != 1 {
		t.Fatalf("changed chat: %+v %+v", r, v)
	}
	// Deleted: it comes back as it was.
	c.do("DELETE", "/api/chats/"+id, nil, nil)
	if r := c.imports(asJSON, ""); r.ChatID != id || r.Chats.Added != 1 {
		t.Fatalf("deleted chat: %+v", r)
	}

	r = c.imports(asMD, "")
	v = chatView{}
	c.do("GET", "/api/chats/"+r.ChatID, nil, &v)
	if v.Chat.Title != "Ølsuppe & kaffe" || len(v.Messages) != 2 || v.Messages[0].Content != "What's this?\n\n---\n\nTwo parts" ||
		v.Messages[0].Role != "user" || v.Messages[1].Role != "assistant" || v.Messages[1].Content != "A picture" || v.Messages[1].Model == "" {
		t.Fatalf("from Markdown: %+v", v)
	}
	if again := c.imports(asMD, ""); again.ChatID != r.ChatID || again.Chats.Kept != 1 {
		t.Fatalf("the same Markdown again: %+v", again)
	}

	var other bytes.Buffer
	z := zip.NewWriter(&other)
	z.Create("photo.jpg")
	z.Close()
	for _, bad := range []string{"", "hello", "# Shopping\n\n- milk", "{}", `{"messages":[]}`, "PK\x03\x04nope", "CTBACKUP", "CTBACKUP\x01", other.String()} {
		if code, _, _ := c.raw("POST", "/api/import", []byte(bad), ""); code != 400 {
			t.Errorf("importing %q answered %d", bad, code)
		}
	}
}

func firstMessage(t *testing.T, h *harness, chatID string) int64 {
	msgs, err := h.st.Messages(chatID)
	if err != nil || len(msgs) == 0 {
		t.Fatal("no messages", err)
	}
	return msgs[0].ID
}

func TestSealedPieces(t *testing.T) {
	for _, size := range []int{0, 1, pieceSize - 1, pieceSize, pieceSize + 1, 2 * pieceSize} {
		plain := bytes.Repeat([]byte("kaffe"), size/5+1)[:size]
		var b bytes.Buffer
		s, _ := newSealer(&b, "pw")
		s.Write(plain[:size/3])
		s.Write(plain[size/3:])
		s.Close()
		open := func(box []byte) ([]byte, error) {
			o, err := newOpener(bytes.NewReader(box), int64(len(box)), "pw")
			if err != nil {
				return nil, err
			}
			return io.ReadAll(io.NewSectionReader(o, 0, o.size))
		}
		if got, err := open(b.Bytes()); err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%d bytes: %d back, %v", size, len(got), err)
		}
		if size > pieceSize {
			if _, err := open(b.Bytes()[:lockedHeader+pieceSealed]); err == nil {
				t.Fatalf("%d bytes: cut short without a word", size)
			}
		}
	}
}
