// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func partsIn(t *testing.T) {
	old := PartDir
	PartDir = filepath.Join(t.TempDir(), "partial")
	os.MkdirAll(PartDir, 0o755)
	t.Cleanup(func() { PartDir = old })
}

// A part file longer than the file now on the server is from another version: it mustn't be
// passed off as the finished download.
func TestPartFromAnotherVersionIsThrownAway(t *testing.T) {
	partsIn(t)
	content := bytes.Repeat([]byte("new "), 1000)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m.gguf", time.Now(), bytes.NewReader(content))
	}))
	defer ts.Close()
	dest := filepath.Join(t.TempDir(), "m.gguf")
	os.WriteFile(PartFile(dest), bytes.Repeat([]byte("older "), 5000), 0o644)
	if err := File(context.Background(), ts.URL, dest, nil, nil); err == nil {
		t.Fatal("a mismatched part file was accepted")
	}
	if _, err := os.Stat(dest); err == nil {
		t.Fatal("the wrong file was put in place")
	}
	if err := File(context.Background(), ts.URL, dest, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, content) {
		t.Fatalf("got %d bytes", len(got))
	}
	// A part file that was already complete is simply moved into place.
	os.Remove(dest)
	os.WriteFile(PartFile(dest), content, 0o644)
	if err := File(context.Background(), ts.URL, dest, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestStuckDownloadGivesUp(t *testing.T) {
	partsIn(t)
	old := StallTime
	StallTime = 200 * time.Millisecond
	defer func() { StallTime = old }()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.Write([]byte("some"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer ts.Close()
	start := time.Now()
	err := File(context.Background(), ts.URL, filepath.Join(t.TempDir(), "m"), nil, nil)
	if !errors.Is(err, errStalled) || time.Since(start) > 5*time.Second {
		t.Fatalf("got %v after %s", err, time.Since(start))
	}
}

// Two downloads of the same file take turns instead of writing over each other's part file.
func TestSameFileTwiceAtOnce(t *testing.T) {
	partsIn(t)
	content := bytes.Repeat([]byte("coffeetalk "), 100_000)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m", time.Now(), bytes.NewReader(content))
	}))
	defer ts.Close()
	dest := filepath.Join(t.TempDir(), "m")
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := File(context.Background(), ts.URL, dest, nil, nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, content) {
		t.Fatalf("got %d bytes, want %d", len(got), len(content))
	}
}

func TestVerify(t *testing.T) {
	f := filepath.Join(t.TempDir(), "f")
	os.WriteFile(f, []byte("coffee"), 0o644)
	sum := sha256.Sum256([]byte("coffee"))
	if err := Verify(f, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if err := Verify(f, hex.EncodeToString(make([]byte, 32))); err == nil {
		t.Fatal("a wrong checksum was accepted")
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("the bad file was kept")
	}
}
