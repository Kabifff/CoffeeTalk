// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package report

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
)

type mem struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *mem) GetSetting(k, d string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.m[k]; ok {
		return v
	}
	return d
}
func (s *mem) SetSetting(k, v string) error { s.mu.Lock(); s.m[k] = v; s.mu.Unlock(); return nil }

func TestScrub(t *testing.T) {
	in := `key kp_AbCdEf123456789 and kps_zzzzzzzzzzzz; Authorization: Bearer abcdefghijklmnop
password=hunter2 token: "xyz" mail chris@example.com host coffeetalk.tail1234.ts.net
tunnel https://blue-sky-123.trycloudflare.com ip 192.168.1.20:11500 local 127.0.0.1:11500
C:\Users\Chris\AppData\Local\CoffeeTalk and /home/chris/.local/share`
	out := Scrub(in)
	for _, bad := range []string{"kp_AbC", "kps_zz", "abcdefghijklmnop", "hunter2", "xyz", "chris@example.com", "tail1234", "blue-sky", "192.168.1.20", `Users\Chris`, "/home/chris"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q still in %s", bad, out)
		}
	}
	if !strings.Contains(out, "127.0.0.1:11500") || !strings.Contains(out, `C:\Users\[you]\AppData`) {
		t.Errorf("scrubbed too much: %s", out)
	}
}

func TestAskModeKeepsUntilSent(t *testing.T) {
	var got []Report
	var mu sync.Mutex
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var rep Report
		json.Unmarshal(b, &rep)
		mu.Lock()
		got = append(got, rep)
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer relay.Close()
	st := &mem{m: map[string]string{"reports.relay": relay.URL}}
	m := New(t.TempDir(), "test", st)

	// Ask mode (the default): a crash waits.
	r := m.Add(Report{Kind: "crash", Summary: "panic: boom kp_secret12345678", Details: "stack"})
	if p := m.Pending(); len(p) != 1 || strings.Contains(p[0].Summary, "kp_secret") {
		t.Fatalf("pending: %+v", p)
	}
	// The same crash again within the hour isn't kept twice.
	m.Add(Report{Kind: "crash", Summary: "panic: boom kp_secret12345678", Details: "stack"})
	if len(m.Pending()) != 1 {
		t.Fatal("duplicate kept")
	}
	if err := m.Send(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	if len(m.Pending()) != 0 || len(got) != 1 || got[0].App != "CoffeeTalk" || got[0].Kind != "crash" {
		t.Fatalf("after send: pending=%d got=%+v", len(m.Pending()), got)
	}

	// Off: crashes are dropped. Auto: sent straight away.
	m.SetMode("off")
	m.Add(Report{Kind: "crash", Summary: "another"})
	if len(m.Pending()) != 0 {
		t.Fatal("kept a crash with reports off")
	}
	m.SetMode("auto")
	m.Add(Report{Kind: "crash", Summary: "third"})
	for i := 0; i < 50; i++ {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == 2 && len(m.Pending()) == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	n := len(got)
	mu.Unlock()
	if n != 2 {
		t.Fatalf("auto mode didn't send: %d", n)
	}

	// Bug reports are sent when the person presses Send.
	if _, err := m.SendBug(context.Background(), Report{Summary: "The send button is grey", Details: "steps", Contact: "a@b.co"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got[2].Kind != "bug" || got[2].Contact != "a@b.co" {
		t.Fatalf("bug report: %+v", got[2])
	}
}

func TestPreviousCrashBecomesReport(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, "test", &mem{m: map[string]string{}})
	os.MkdirAll(m.Dir, 0o755)
	os.WriteFile(m.crashFile(), []byte("goroutine 1 [running]:\npanic: runtime error: index out of range\n\nmain.main()\n"), 0o644)
	m.CaptureCrashes()
	t.Cleanup(func() {
		if err := debug.SetCrashOutput(nil, debug.CrashOptions{}); err != nil {
			t.Error(err)
		}
	})
	p := m.Pending()
	if len(p) != 1 || p[0].Summary != "panic: runtime error: index out of range" {
		t.Fatalf("got %+v", p)
	}
	if b, _ := os.ReadFile(m.crashFile()); len(b) != 0 {
		t.Fatal("crash file not cleared for this run")
	}
	if !strings.HasPrefix(MailtoURL(p[0]), "mailto:kabifff@gmail.com?subject=") {
		t.Fatal("bad mailto")
	}
}
