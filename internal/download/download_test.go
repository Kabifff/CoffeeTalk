// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package download

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPartFileInTempFolder(t *testing.T) {
	content := bytes.Repeat([]byte("coffeetalk "), 50000)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m.gguf", time.Now(), bytes.NewReader(content))
	}))
	defer ts.Close()
	old := PartDir
	defer func() { PartDir = old }()
	PartDir = filepath.Join(t.TempDir(), "partial")
	dest := filepath.Join(t.TempDir(), "models", "m.gguf")

	part := PartFile(dest)
	if !strings.HasPrefix(part, PartDir) || !strings.HasSuffix(part, "-m.gguf.part") || PartFile(dest) != part {
		t.Fatalf("part file %q", part)
	}
	// A download an older CoffeeTalk started beside the file carries on from where it stopped.
	os.MkdirAll(filepath.Dir(dest), 0o755)
	os.WriteFile(dest+".part", content[:1000], 0o644)
	if err := File(context.Background(), ts.URL, dest, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, content) {
		t.Fatalf("downloaded %d bytes, want %d", len(got), len(content))
	}
	for _, p := range []string{part, dest + ".part"} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s left behind", p)
		}
	}
}

func TestMove(t *testing.T) {
	src := filepath.Join(t.TempDir(), "a")
	dst := filepath.Join(t.TempDir(), "b")
	os.WriteFile(src, []byte("hello"), 0o644)
	if err := Move(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "hello" {
		t.Fatal("not moved")
	}
	if _, err := os.Stat(src); err == nil {
		t.Fatal("original still there")
	}
}

func TestReasonLeavesOutTheAddress(t *testing.T) {
	refused := &url.Error{Op: "Get", URL: "https://api.github.com/repos/Kabifff/CoffeeTalk/releases/latest", Err: errors.New("dial tcp: connection refused")}
	if got := Reason(refused).Error(); got != "dial tcp: connection refused" {
		t.Errorf("got %q", got)
	}
	slow := &url.Error{Op: "Get", URL: "https://api.github.com/x", Err: context.DeadlineExceeded}
	if got := Reason(slow).Error(); got != "it took too long to answer" {
		t.Errorf("got %q", got)
	}
	if got := Reason(errors.New("plain")).Error(); got != "plain" {
		t.Errorf("got %q", got)
	}
}
