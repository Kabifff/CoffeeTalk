// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/listen"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
)

// fakePiper answers like Piper's web server: a second of quiet sound for every ten characters.
// Text with "unspeakable" in it doesn't work, and text with "slowly" takes its time.
func fakePiper() {
	port := ""
	for i, a := range os.Args {
		if a == "--port" && i+1 < len(os.Args) {
			port = os.Args[i+1]
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) })
	mux.HandleFunc("POST /synthesize", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if strings.Contains(in.Text, "unspeakable") {
			http.Error(w, "no sound", http.StatusInternalServerError)
			return
		}
		if strings.Contains(in.Text, "slowly") {
			time.Sleep(300 * time.Millisecond)
		}
		data := make([]byte, 2*16000*len(in.Text)/10)
		b := append([]byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data"),
			binary.LittleEndian.AppendUint32(nil, uint32(len(data)))...)
		w.Write(append(b, data...))
	})
	_ = http.ListenAndServe("127.0.0.1:"+port, mux)
}

type audioView struct {
	Item   store.Audio       `json:"item"`
	Parts  []store.AudioPart `json:"parts"`
	Pieces []listen.Piece    `json:"pieces"`
}

func audioSetup(t *testing.T) (*harness, *client) {
	h := newHarness(t)
	h.srv.Speech = voice.NewSpeech(h.dir, h.st)
	exe, _ := os.Executable()
	h.srv.Speech.Runtime = func(_ context.Context, _ string, args []string) (string, []string, []string, error) {
		return exe, args, []string{"KP_FAKE_PIPER=1"}, nil
	}
	t.Cleanup(h.srv.Speech.Stop)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	return h, c
}

func addVoice(t *testing.T, h *harness, id string) {
	t.Helper()
	dir := filepath.Join(h.dir, "speech-voices")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, id+".onnx"), make([]byte, 2<<20), 0o644)
	os.WriteFile(filepath.Join(dir, id+".onnx.json"), []byte("{}"), 0o644)
}

func startAudio(t *testing.T, h *harness) {
	t.Helper()
	done := make(chan struct{})
	go func() { h.srv.MakeAudio(); close(done) }()
	t.Cleanup(func() { h.srv.audio.close(); <-done })
}

func (c *client) audio(id string) (v audioView) {
	c.h.t.Helper()
	if code := c.do("GET", "/api/audio/"+id, nil, &v); code != 200 {
		c.h.t.Fatalf("getting %s: %d", id, code)
	}
	return v
}

func (c *client) audioIs(id, state string) audioView {
	c.h.t.Helper()
	var v audioView
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if v = c.audio(id); v.Item.State == state {
			return v
		}
	}
	c.h.t.Fatalf("not %s: %+v", state, v.Item)
	return v
}

func TestAudio(t *testing.T) {
	h, c := audioSetup(t)
	text := "# Rivers\n\n" + strings.Repeat("The river is high in the spring and it is low in the fall.\n\n", 40)
	in := map[string]string{"title": " The  river ", "source": "river.pdf", "text": text}
	if code := c.do("POST", "/api/audio", in, nil); code != http.StatusConflict {
		t.Fatalf("without a voice: %d", code)
	}
	addVoice(t, h, "en_US-kristin-medium")
	addVoice(t, h, "de_DE-thorsten-medium")
	startAudio(t, h)
	var a, german store.Audio
	if code := c.do("POST", "/api/audio", in, &a); code != 200 || a.Title != "The river" || a.Voice != "en_US-kristin-medium" {
		t.Fatalf("%d %+v", code, a)
	}
	v := c.audioIs(a.ID, store.AudioReady)
	if len(v.Pieces) != 41 || v.Item.Done != v.Item.Chars || len(v.Parts) != v.Item.Parts || len(v.Parts) < 3 {
		t.Fatalf("%+v, %d pieces, %d parts", v.Item, len(v.Pieces), len(v.Parts))
	}
	// Each piece is in one part, in order, and the first part is short.
	next := 0
	for i, p := range v.Parts {
		if p.N != i || p.First != next || p.Starts[0] != 0 || p.Seconds <= p.Starts[len(p.Starts)-1] {
			t.Fatalf("part %d: %+v", i, p)
		}
		next += len(p.Starts)
	}
	if next != len(v.Pieces) || v.Parts[0].Seconds > 25 || v.Parts[1].Seconds < audioPart {
		t.Fatalf("%d pieces in parts; %+v", next, v.Parts[:2])
	}

	// The parts one after another are the file, after its name.
	var sound []byte
	for i := range v.Parts {
		code, b, head := c.raw("GET", "/api/audio/"+a.ID+"/parts/"+string(rune('0'+i)), nil, "")
		if code != 200 || head.Get("Content-Type") != "audio/mpeg" || b[0] != 0xff {
			t.Fatalf("part %d: %d %q", i, code, head)
		}
		sound = append(sound, b...)
	}
	code, file, head := c.raw("GET", "/api/audio/"+a.ID+"/file", nil, "")
	if code != 200 || !strings.HasPrefix(string(file), "ID3") || !bytes.HasSuffix(file, sound) || !strings.Contains(head.Get("Content-Disposition"), `"The river.mp3"`) {
		t.Fatalf("file: %d %q, %d bytes for %d", code, head, len(file), len(sound))
	}

	// Nothing about it is readable on the drive.
	var title, script string
	h.st.DB.QueryRow(`SELECT title,script FROM audio`).Scan(&title, &script)
	onDisk, err := os.ReadFile(h.srv.audioFile(a.ID, 0))
	if err != nil || bytes.Contains(onDisk, sound[:200]) || strings.Contains(title+script, "river") {
		t.Fatalf("not encrypted: %v %q", err, title)
	}

	// Its owner's place and name are kept; nobody else can open it.
	if code := c.do("PATCH", "/api/audio/"+a.ID, map[string]any{"at": 61.5, "title": "High water"}, nil); code != 200 {
		t.Fatal(code)
	}
	if v = c.audio(a.ID); v.Item.At != 61.5 || v.Item.Title != "High water" || v.Item.PlayedAt == 0 {
		t.Fatalf("%+v", v.Item)
	}
	c.do("POST", "/api/admin/users", map[string]any{"username": "sam", "password": "another-password"}, nil)
	sam := h.client()
	sam.do("POST", "/api/login", map[string]string{"username": "sam", "password": "another-password"}, nil)
	for method, path := range map[string]string{"GET": "", "DELETE": "", "PATCH": ""} {
		if code := sam.do(method, "/api/audio/"+a.ID+path, map[string]any{"at": 1}, nil); code != 404 {
			t.Errorf("%s by someone else: %d", method, code)
		}
	}
	for _, path := range []string{"/parts/0", "/file"} {
		if code, _, _ := sam.raw("GET", "/api/audio/"+a.ID+path, nil, ""); code != 404 {
			t.Errorf("%s by someone else: %d", path, code)
		}
	}

	c.do("POST", "/api/audio", map[string]string{"text": "Der Fluss ist im Frühling hoch, und die Leute sehen ihn sich von der Brücke an."}, &german)
	if german.Voice != "de_DE-thorsten-medium" || !strings.HasPrefix(german.Title, "Der Fluss") {
		t.Fatalf("%+v", german)
	}
	if code := c.do("POST", "/api/audio", map[string]string{"text": "```\ncode only\n```"}, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("nothing to read: %d", code)
	}

	if code := c.do("DELETE", "/api/audio/"+a.ID, nil, nil); code != 200 {
		t.Fatal(code)
	}
	if _, err := os.Stat(h.srv.audioDir(a.ID)); !os.IsNotExist(err) {
		t.Fatalf("files left: %v", err)
	}
	var list struct{ Items []store.Audio }
	if c.do("GET", "/api/audio", nil, &list); len(list.Items) != 1 || list.Items[0].ID != german.ID {
		t.Fatalf("%+v", list)
	}
}

// A web page's address mustn't reach this computer or its network.
func TestAudioFromHomeNetwork(t *testing.T) {
	h, c := audioSetup(t)
	addVoice(t, h, "en_US-kristin-medium")
	for _, u := range []string{h.ts.URL, "http://127.0.0.1/", "http://192.168.1.1/", "file:///etc/passwd"} {
		if code := c.do("POST", "/api/audio", map[string]string{"url": u}, nil); code != http.StatusBadGateway {
			t.Errorf("%s: %d", u, code)
		}
	}
}

func TestAudioStopAndCarryOn(t *testing.T) {
	h, c := audioSetup(t)
	addVoice(t, h, "en_US-kristin-medium")
	startAudio(t, h)
	var a, short store.Audio
	c.do("POST", "/api/audio", map[string]string{"title": "Long", "text": strings.Repeat("We walk slowly along the river and look at the water.\n\n", 100)}, &a)
	for c.audio(a.ID).Item.Parts == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if code, _, _ := c.raw("GET", "/api/audio/"+a.ID+"/file", nil, ""); code != http.StatusConflict {
		t.Fatalf("saved before it was finished: %d", code)
	}
	// A short one doesn't wait for a long one.
	c.do("POST", "/api/audio", map[string]string{"title": "Short", "text": "One line."}, &short)
	c.audioIs(short.ID, store.AudioReady)
	if v := c.audio(a.ID); v.Item.State != store.AudioWaiting {
		t.Fatalf("%+v", v.Item)
	}
	if code := c.do("PATCH", "/api/audio/"+a.ID, map[string]any{"state": "stopped"}, nil); code != 200 {
		t.Fatal(code)
	}
	h.srv.audio.rest()
	got := c.audio(a.ID)
	if code, _, _ := c.raw("GET", "/api/audio/"+a.ID+"/file", nil, ""); code != 200 || got.Item.State != store.AudioStopped {
		t.Fatalf("what there is of a stopped one: %d %+v", code, got.Item)
	}
	// The rest is made from where it was, by a voice that's still here.
	h.srv.Speech.Remove("en_US-kristin-medium")
	addVoice(t, h, "en_US-john-medium")
	if code := c.do("PATCH", "/api/audio/"+a.ID, map[string]any{"state": "waiting"}, nil); code != 200 {
		t.Fatal(code)
	}
	for v := c.audio(a.ID); v.Item.Parts <= got.Item.Parts; v = c.audio(a.ID) {
		if v.Item.State != store.AudioWaiting {
			t.Fatalf("%+v", v.Item)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v := c.audio(a.ID); v.Item.Voice != "en_US-john-medium" || v.Parts[got.Item.Parts].First != got.Parts[len(got.Parts)-1].First+len(got.Parts[len(got.Parts)-1].Starts) {
		t.Fatalf("%+v", v.Item)
	}
	if code := c.do("DELETE", "/api/audio/"+a.ID, nil, nil); code != 200 {
		t.Fatal(code)
	}
	h.srv.audio.rest()
	if _, err := os.Stat(h.srv.audioDir(a.ID)); !os.IsNotExist(err) {
		t.Fatalf("files left: %v", err)
	}
}

// A paragraph the voice can't say is left out, and files that belong to nothing are deleted.
func TestAudioLeavesOutWhatCantBeSaid(t *testing.T) {
	h, c := audioSetup(t)
	addVoice(t, h, "en_US-kristin-medium")
	os.MkdirAll(h.srv.audioDir("gone"), 0o755)
	startAudio(t, h)
	var a store.Audio
	c.do("POST", "/api/audio", map[string]string{"text": "Before it.\n\nThis is unspeakable.\n\nAfter it."}, &a)
	v := c.audioIs(a.ID, store.AudioReady)
	if s := v.Parts[0].Starts; len(s) != 3 || s[2]-s[1] > 0.6 {
		t.Fatalf("%+v", v.Parts)
	}
	if _, err := os.Stat(h.srv.audioDir("gone")); !os.IsNotExist(err) {
		t.Fatalf("not tidied: %v", err)
	}
}
