// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Kabifff/CoffeeTalk/internal/docx"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Translating a whole Word document, with its layout kept (see translate.go for how). The document
// goes with a message in a chat, and the translation with the reply. Like any reply, it carries on when the
// page goes away.

const (
	maxDocument = 40 << 20 // bytes in a document; most of a big one is pictures
	maxWishes   = 1000     // characters
	docxType    = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

// language is one that documents can be translated into. name is what models know it by. The page has
// the same list of codes, LANGS in app.js.
type language struct {
	code, name string
	docx.Language
}

var languages = []language{
	{"ar", "Arabic", docx.Language{Tag: "ar-SA", RTL: true}},
	{"bg", "Bulgarian", docx.Language{Tag: "bg-BG"}},
	{"ca", "Catalan", docx.Language{Tag: "ca-ES"}},
	{"zh-Hans", "Simplified Chinese", docx.Language{Tag: "zh-CN", EastAsian: true}},
	{"zh-Hant", "Traditional Chinese", docx.Language{Tag: "zh-TW", EastAsian: true}},
	{"hr", "Croatian", docx.Language{Tag: "hr-HR"}},
	{"cs", "Czech", docx.Language{Tag: "cs-CZ"}},
	{"da", "Danish", docx.Language{Tag: "da-DK"}},
	{"nl", "Dutch", docx.Language{Tag: "nl-NL"}},
	{"en", "English", docx.Language{Tag: "en-US"}},
	{"et", "Estonian", docx.Language{Tag: "et-EE"}},
	{"fi", "Finnish", docx.Language{Tag: "fi-FI"}},
	{"fr", "French", docx.Language{Tag: "fr-FR"}},
	{"de", "German", docx.Language{Tag: "de-DE"}},
	{"el", "Greek", docx.Language{Tag: "el-GR"}},
	{"he", "Hebrew", docx.Language{Tag: "he-IL", RTL: true}},
	{"hi", "Hindi", docx.Language{Tag: "hi-IN"}},
	{"hu", "Hungarian", docx.Language{Tag: "hu-HU"}},
	{"id", "Indonesian", docx.Language{Tag: "id-ID"}},
	{"it", "Italian", docx.Language{Tag: "it-IT"}},
	{"ja", "Japanese", docx.Language{Tag: "ja-JP", EastAsian: true}},
	{"ko", "Korean", docx.Language{Tag: "ko-KR", EastAsian: true}},
	{"lv", "Latvian", docx.Language{Tag: "lv-LV"}},
	{"lt", "Lithuanian", docx.Language{Tag: "lt-LT"}},
	{"nb", "Norwegian Bokmål", docx.Language{Tag: "nb-NO"}},
	{"fa", "Persian", docx.Language{Tag: "fa-IR", RTL: true}},
	{"pl", "Polish", docx.Language{Tag: "pl-PL"}},
	{"pt-BR", "Brazilian Portuguese", docx.Language{Tag: "pt-BR"}},
	{"pt-PT", "European Portuguese", docx.Language{Tag: "pt-PT"}},
	{"ro", "Romanian", docx.Language{Tag: "ro-RO"}},
	{"ru", "Russian", docx.Language{Tag: "ru-RU"}},
	{"sr", "Serbian", docx.Language{Tag: "sr-Cyrl-RS"}},
	{"sk", "Slovak", docx.Language{Tag: "sk-SK"}},
	{"sl", "Slovenian", docx.Language{Tag: "sl-SI"}},
	{"es", "Spanish", docx.Language{Tag: "es-ES"}},
	{"sv", "Swedish", docx.Language{Tag: "sv-SE"}},
	{"th", "Thai", docx.Language{Tag: "th-TH"}},
	{"tr", "Turkish", docx.Language{Tag: "tr-TR"}},
	{"uk", "Ukrainian", docx.Language{Tag: "uk-UA"}},
	{"vi", "Vietnamese", docx.Language{Tag: "vi-VN"}},
}

// The message that asks for a translation. It's also how a reply knows to be one, so "Try again" works:
// don't change the words without still knowing the old ones.
const (
	translateRequest = "Translate this document into "
	wishesRequest    = "\n\nKeep in mind: "
	// unseenFile is added when a chat model reads such a message later on.
	unseenFile = "(The document's text isn't shown here. If I ask about what's in it, tell me to attach it to a message.)"
)

var translateAsk = regexp.MustCompile(`(?s)^` + translateRequest + `([^.\n]+)\.(?:` + wishesRequest + `(.*))?$`)

// translation is a document to translate.
type translation struct {
	file   store.File
	lang   language
	wishes string
}

// translationWanted is what to translate, when that's what a chat's newest message asks.
func translationWanted(history []store.Message) *translation {
	last := history[len(history)-1]
	m := translateAsk.FindStringSubmatch(last.Content)
	if m == nil || len(last.Files) != 1 {
		return nil
	}
	for _, l := range languages {
		if l.name == m[1] {
			return &translation{file: last.Files[0], lang: l, wishes: m[2]}
		}
	}
	return nil
}

// fileName is a file's name without anything that a disk or a download could trip over.
func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' '
		}
		return r
	}, s)
	ext := filepath.Ext(s)
	base := strings.Trim(strings.Join(strings.Fields(strings.TrimSuffix(s, ext)), " "), ". ")
	if r := []rune(base); len(r) > 120 {
		base = strings.TrimSpace(string(r[:120]))
	}
	if base == "" {
		base = "Document"
	}
	return base + strings.ToLower(ext)
}

// handleTranslate starts translating a document in a chat. It takes a form with the file, the language's code
// (to), and what to keep in mind (wishes).
func (s *Server) handleTranslate(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.mover.Busy() {
		writeErr(w, http.StatusServiceUnavailable, "CoffeeTalk is moving its data folder. Try again in a few minutes.")
		return
	}
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDocument+1<<20)
	if err := r.ParseMultipartForm(maxDocument + 1<<20); err != nil { // in memory: nothing goes to a temporary file
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			writeErr(w, http.StatusRequestEntityTooLarge, "that document is too big: up to 40 MB works")
			return
		}
		writeErr(w, http.StatusBadRequest, "couldn't read the document")
		return
	}
	f, head, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "which document?")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDocument+1))
	if err != nil || len(data) > maxDocument {
		writeErr(w, http.StatusRequestEntityTooLarge, "that document is too big: up to 40 MB works")
		return
	}
	var lang *language
	for i := range languages {
		if languages[i].code == r.FormValue("to") {
			lang = &languages[i]
		}
	}
	if lang == nil {
		writeErr(w, http.StatusBadRequest, "pick a language first")
		return
	}
	doc, err := docx.Open(data, lang.Language)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(doc.Passages) == 0 {
		writeErr(w, http.StatusBadRequest, "there are no words to translate in this document. Text in pictures can't be read.")
		return
	}
	mod := s.resolveModel(c.Model, true)
	if mod == nil {
		writeErr(w, http.StatusBadRequest, "pick a model first (or download one from the Models page)")
		return
	}
	name := fileName(head.Filename)
	if !strings.HasSuffix(name, ".docx") {
		name += ".docx"
	}
	text := translateRequest + lang.name + "."
	if wishes := strings.TrimSpace(clip(r.FormValue("wishes"), maxWishes)); wishes != "" {
		text += wishesRequest + wishes
	}
	// One at a time in a chat, checked and noted together.
	s.translating.Lock()
	defer s.translating.Unlock()
	if s.jobs.running(c.ID) {
		writeErr(w, http.StatusConflict, "a reply is still being written in this chat")
		return
	}
	um := &store.Message{ChatID: c.ID, UserID: u.ID, Author: u.DisplayName, Role: "user", Content: text, Files: []store.File{{Name: name, Data: data}}}
	if err := s.St.AddMessage(um); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c.Title == "New chat" {
		c.Title = strings.TrimSuffix(name, ".docx")
		if err := s.St.UpdateChat(c); err != nil {
			Logf("naming a chat: %v", err)
		}
		s.syncChat(c.ID, "", false, nil)
	}
	s.syncMessage(um, originOf(r))
	ctx, done := s.jobs.start(c.ID, r.Context())
	lw := s.startLive(c, "")
	go func() {
		defer done()
		// Nothing in it is read for things to remember: it may be about anyone.
		defer s.startReplying(u, c, mod, nil)()
		_, err := s.writeReply(ctx, c, mod, replyOpts{User: u}, lw.add)
		if err != nil && ctx.Err() == nil {
			// Said in the chat, as nobody may be looking right now.
			err = s.say(c, "I couldn’t translate this document: "+err.Error(), lw.add)
		}
		lw.finish(err)
	}()
	writeJSON(w, http.StatusOK, map[string]string{"title": c.Title})
}

// handleFile hands over a file in a chat.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanRead)
	if c == nil {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("file"), 10, 64)
	f, err := s.St.FileData(c.ID, id)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			code, err = http.StatusNotFound, errors.New("that file isn't here any more")
		}
		writeErr(w, code, err.Error())
		return
	}
	// The plain name is for Android, whose downloads don't know the other way of writing it.
	plain := safeName(strings.TrimSuffix(f.Name, ".docx")) + ".docx"
	w.Header().Set("Content-Type", docxType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+plain+`"; filename*=UTF-8''`+strings.ReplaceAll(url.QueryEscape(f.Name), "+", "%20"))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
	_, _ = w.Write(f.Data)
}
