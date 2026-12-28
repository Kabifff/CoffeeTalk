// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

var fakeFruit = regexp.MustCompile(`The (\w+) costs (\d+) dollars\.`)

// fakeStudy writes one good card for each "The apple costs 3 dollars." in a passage, one whose
// answer isn't there, and one it then answers differently itself. It takes "slowly" its time.
func fakeStudy(w http.ResponseWriter, r *http.Request, question string) {
	w.Header().Set("Content-Type", "text/event-stream")
	text, ask, _ := strings.Cut(question, "</text>")
	if strings.Contains(text, "slowly") {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	facts := fakeFruit.FindAllStringSubmatch(text, -1)
	var answer any
	if _, q, ok := strings.Cut(ask, "Question: "); ok {
		pick := unclear
		for _, f := range facts {
			if strings.HasPrefix(q, "What does the "+f[1]+" cost?") {
				pick = f[2] + " dollars"
			}
		}
		answer = map[string]string{"answer": pick}
	} else {
		cards := []cardDraft{
			{Question: "Who sells them?", Right: "Nobody knows", Wrong: []string{"Ann", "Bo", "Cy"}},
		}
		for _, f := range facts {
			cards = append(cards, cardDraft{Fact: f[0], Question: "What does the " + f[1] + " cost?", Right: f[2] + " dollars", Wrong: []string{"100 dollars", f[2] + " Dollars.", "200 dollars", "300 dollars"}},
				cardDraft{Fact: f[0], Question: "Which fruit is dear?", Right: f[1], Wrong: []string{"Fig", "Plum", "Kiwi"}})
		}
		answer = map[string]any{"questions": cards}
	}
	b, _ := json.Marshal(answer)
	b, _ = json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": string(b)}}}})
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
}

type deckPage struct {
	Deck  deckView          `json:"deck"`
	Cards []store.StudyCard `json:"cards"`
}

// written waits until no more cards are being written for a deck.
func (c *client) written(id string) (p deckPage) {
	c.h.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		p = deckPage{}
		if code := c.do("GET", "/api/study/"+id, nil, &p); code != 200 {
			c.h.t.Fatalf("deck: %d", code)
		}
		if p.Deck.Making == nil || !p.Deck.Making.Running {
			return p
		}
	}
	c.h.t.Fatal("still writing cards")
	return p
}

func TestFlashcards(t *testing.T) {
	h := newHarness(t)
	chris := h.client()
	chris.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var kb store.Knowledge
	chris.do("POST", "/api/knowledge", map[string]string{"name": "Fruit"}, &kb)
	var d deckView
	ask := func(count int, topic string) map[string]any {
		return map[string]any{"knowledge": kb.ID, "count": count, "topic": topic}
	}
	if code := chris.do("POST", "/api/study", ask(5, ""), nil); code != http.StatusBadRequest {
		t.Fatalf("an empty knowledge base: %d", code)
	}
	pad := strings.Repeat("Fruit is sold at the market every day. ", 8)
	doc := "--- Page 1 ---\n" + pad + "The apple costs 3 dollars.\n--- Page 2 ---\n" + pad + "The pear costs 45 dollars.\n--- Page 3 ---\n" + pad + "The lime costs 6 dollars."
	chris.do("POST", "/api/knowledge/"+kb.ID+"/docs", map[string]string{"name": "prices.pdf", "text": doc}, nil)

	if code := chris.do("POST", "/api/study", ask(10, ""), &d); code != http.StatusAccepted || d.Name != "Fruit" {
		t.Fatalf("start: %d %+v", code, d)
	}
	p := chris.written(d.ID)
	var got []string
	for _, c := range p.Cards {
		got = append(got, c.Question+" "+c.Answer+" "+c.Where)
		if len(c.Wrong) != 3 || !strings.HasPrefix(c.Quote, "The ") || !strings.Contains(c.Text, c.Quote) || c.Doc != "prices.pdf" {
			t.Errorf("card: %+v", c)
		}
	}
	slices.Sort(got)
	if want := "What does the apple cost? 3 dollars page 1|What does the lime cost? 6 dollars page 3|What does the pear cost? 45 dollars page 2"; strings.Join(got, "|") != want {
		t.Fatalf("cards: %q", got)
	}
	if p.Deck.Making.Done != 3 || p.Deck.Making.Note == "" || p.Deck.Due != 3 || p.Deck.Known != 0 {
		t.Fatalf("afterwards: %+v %+v", p.Deck, p.Deck.Making)
	}

	// The same questions aren't added twice.
	if code := chris.do("POST", "/api/study/"+d.ID+"/more", ask(5, ""), nil); code != http.StatusAccepted {
		t.Fatalf("more: %d", code)
	}
	if p = chris.written(d.ID); len(p.Cards) != 3 {
		t.Fatalf("more cards: %d", len(p.Cards))
	}
	// About one thing only.
	var one deckView
	chris.do("POST", "/api/study", ask(1, "pear"), &one)
	if q := chris.written(one.ID); len(q.Cards) != 1 || !strings.Contains(q.Cards[0].Question, "pear") || q.Deck.Making.Note != "" {
		t.Fatalf("about pears: %+v", q)
	}
	if code := chris.do("POST", "/api/study", ask(1, "submarines"), nil); code != http.StatusBadRequest {
		t.Fatalf("about nothing in it: %d", code)
	}

	// Known cards come back another day; missed ones are due at once.
	answer := func(c store.StudyCard, known bool) (a store.StudyCard) {
		t.Helper()
		if code := chris.do("POST", "/api/study/"+d.ID+"/cards/"+c.ID+"/answer", map[string]bool{"known": known}, &a); code != 200 {
			t.Fatalf("answer: %d", code)
		}
		return a
	}
	if a := answer(p.Cards[0], true); a.Stage != 1 || a.DueAt <= time.Now().Unix() {
		t.Fatalf("known: %+v", a)
	}
	if a := answer(p.Cards[1], false); a.Stage != 0 || a.DueAt > time.Now().Unix() || a.Missed != 1 {
		t.Fatalf("missed: %+v", a)
	}
	if p = chris.written(d.ID); p.Deck.Due != 2 || p.Deck.Known != 1 || p.Deck.NextAt == 0 {
		t.Fatalf("counts: %+v", p.Deck)
	}

	// Fixing a card keeps where it's from and how it's going.
	fix := map[string]any{"question": "What is the price?", "answer": "Three", "wrong": []string{"", "three.", "Four"}}
	if code := chris.do("PUT", "/api/study/"+d.ID+"/cards/"+p.Cards[0].ID, fix, nil); code != 200 {
		t.Fatalf("fix: %d", code)
	}
	p = chris.written(d.ID)
	if c := p.Cards[0]; c.Answer != "Three" || strings.Join(c.Wrong, ",") != "Four" || c.Text == "" || c.Stage != 1 {
		t.Fatalf("fixed: %+v", c)
	}

	// Nobody else can see or change them.
	chris.do("POST", "/api/admin/users", map[string]any{"username": "sam", "password": "tea-and-radio-1"}, nil)
	sam := h.client()
	sam.do("POST", "/api/login", map[string]string{"username": "sam", "password": "tea-and-radio-1"}, nil)
	card := "/api/study/" + d.ID + "/cards/" + p.Cards[0].ID
	for _, x := range []struct {
		method, path string
		body         any
	}{{"GET", "/api/study/" + d.ID, nil}, {"DELETE", "/api/study/" + d.ID, nil}, {"PATCH", "/api/study/" + d.ID, map[string]string{"name": "Mine"}},
		{"POST", "/api/study/" + d.ID + "/more", ask(1, "")}, {"POST", "/api/study/" + d.ID + "/stop", nil}, {"POST", "/api/study/" + d.ID + "/cards", fix},
		{"PUT", card, fix}, {"DELETE", card, nil}, {"POST", card + "/answer", map[string]bool{"known": true}}, {"POST", "/api/study", ask(1, "")}} {
		if code := sam.do(x.method, x.path, x.body, nil); code != http.StatusNotFound {
			t.Errorf("%s %s for someone else: %d", x.method, x.path, code)
		}
	}
	var stored string
	h.st.DB.QueryRow(`SELECT data FROM study_cards WHERE id=?`, p.Cards[0].ID).Scan(&stored)
	if !strings.HasPrefix(stored, "kpe1:") {
		t.Fatalf("not encrypted: %q", stored)
	}

	// Into a backup and back, with how they're going.
	var link struct{ URL string }
	chris.do("POST", "/api/backup", map[string]string{}, &link)
	resp, err := chris.c.Get(h.ts.URL + link.URL)
	if err != nil {
		t.Fatal(err)
	}
	backup, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if z, err := zip.NewReader(bytes.NewReader(backup), int64(len(backup))); err != nil || !slices.ContainsFunc(z.File, func(f *zip.File) bool { return f.Name == "flashcards/"+d.ID+".json" }) {
		t.Fatalf("not in the backup: %v", err)
	}
	if code := chris.do("DELETE", "/api/study/"+d.ID, nil, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	req, _ := http.NewRequest("POST", h.ts.URL+"/api/import", bytes.NewReader(backup))
	req.Header.Set("X-Kaffeprat", "1")
	resp, err = chris.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var res importResult
	json.NewDecoder(resp.Body).Decode(&res)
	resp.Body.Close()
	if res.Decks != (imported{Added: 1, Kept: 1}) {
		t.Fatalf("brought back: %+v", res)
	}
	if q := chris.written(d.ID); len(q.Cards) != 3 || q.Cards[0].Stage != 1 || q.Deck.KB != kb.ID || q.Cards[1].Missed != 1 {
		t.Fatalf("brought back: %+v", q)
	}
}

// Stop, and deleting a deck, end the writing.
func TestStopWritingFlashcards(t *testing.T) {
	h := newHarness(t)
	chris := h.client()
	chris.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var kb store.Knowledge
	chris.do("POST", "/api/knowledge", map[string]string{"name": "Slow"}, &kb)
	chris.do("POST", "/api/knowledge/"+kb.ID+"/docs", map[string]string{"name": "a.txt", "text": "Read this slowly."}, nil)
	ask := map[string]any{"knowledge": kb.ID, "count": 5}
	var d deckView
	chris.do("POST", "/api/study", ask, &d)
	if code := chris.do("POST", "/api/study/"+d.ID+"/more", ask, nil); code != http.StatusConflict {
		t.Fatalf("twice at once: %d", code)
	}
	chris.do("POST", "/api/study/"+d.ID+"/stop", nil, nil)
	if p := chris.written(d.ID); p.Deck.Making.Note != "Stopped." || len(p.Cards) != 0 {
		t.Fatalf("stopped: %+v", p.Deck.Making)
	}
	chris.do("POST", "/api/study/"+d.ID+"/more", ask, nil)
	chris.do("DELETE", "/api/study/"+d.ID, nil, nil)
	for end := time.Now().Add(5 * time.Second); h.srv.jobs.running(studyJobName(d.ID)); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still writing cards for a deleted deck")
		}
	}
}

func TestStudyChecks(t *testing.T) {
	text := "The Eagle landed on July 20, 1969. Donaudampfschiffe fahren hier. 咖啡起源于埃塞俄比亚。"
	for answer, want := range map[string]bool{"July 20, 1969": true, "20 July 1969": true, "July 21, 1969": false, "The Eagle": true, "Dampfschiffe": true, "Columbia": false, "埃塞俄比亚": true, "...": false} {
		if got := answerIn(answer, text); got != want {
			t.Errorf("%q in the text: %v", answer, got)
		}
	}
	if !givesAway("Was the Eagle called Eagle?", "Eagle") || givesAway("What landed on the Moon?", "The Eagle") {
		t.Error("givesAway")
	}
	if !sameQuestion("When did the Eagle land on the Moon?", "When did the Eagle land on the Moon in 1969?") || sameQuestion("When did the Eagle land?", "Who flew the Eagle?") {
		t.Error("sameQuestion")
	}
	// The model sees no double quotes, and what it copies is found again with the text's own.
	p := store.Chunk{Text: "Crews say “splashdown” for the\nlanding at sea. It’s in the Pacific."}
	c, ok := goodCard(cardDraft{Fact: "Crews say 'splashdown' for the landing at sea.", Question: "What do crews call landing at sea?", Right: "splashdown",
		Wrong: []string{"touchdown", "docking", "launch”,  “orbit"}}, p)
	if !ok || c.Quote != "Crews say “splashdown” for the landing at sea." || !slices.Equal(c.Wrong, []string{"touchdown", "docking"}) {
		t.Errorf("quotes: %v %+v", ok, c)
	}
	if quoteIn("", "text") != "" || quoteIn("Not there.", "text") != "" {
		t.Error("quoteIn")
	}
	list := make([]int, 50)
	for i := range list {
		list[i] = i
	}
	out := spread(list)
	first := slices.Sorted(slices.Values(out[:5]))
	if all := slices.Sorted(slices.Values(out)); !slices.Equal(all, list) || first[0] > 12 || first[4] < 38 {
		t.Errorf("spread: %v", out)
	}
	if len(spread([]int{})) != 0 {
		t.Error("spread nothing")
	}
}
