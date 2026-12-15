// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
)

func TestVersions(t *testing.T) {
	cases := []struct {
		a, b  string
		newer bool
	}{
		{"0.2.0", "0.1.0", true}, {"v0.2.0", "0.1.9", true}, {"0.2.0", "0.2.0", false},
		{"0.2.0", "0.2.0-dev.7", true}, {"0.2.0-dev.7", "0.2.0", false}, {"0.1.0-dev.10", "0.1.0-dev.9", true},
		{"1.0.0", "0.99.99", true}, {"0.2.1", "0.2.0", true}, {"0.10.0", "0.9.0", true},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.newer {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

type memSettings struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *memSettings) GetSetting(k, d string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.m[k]; ok {
		return v
	}
	return d
}
func (s *memSettings) SetSetting(k, v string) error {
	s.mu.Lock()
	s.m[k] = v
	s.mu.Unlock()
	return nil
}

func TestPortableUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the pretend new version")
	}
	// The pretend new version: a zip with CoffeeTalk.exe (a script that leaves a note) and an engine.
	var zipBytes []byte
	{
		path := filepath.Join(t.TempDir(), "p.zip")
		f, _ := os.Create(path)
		zw := zip.NewWriter(f)
		add := func(name, body string, mode os.FileMode) {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate}
			h.SetMode(mode)
			w, _ := zw.CreateHeader(h)
			w.Write([]byte(body))
		}
		add("CoffeeTalk.exe", "#!/bin/sh\necho \"$@\" > started.txt\n", 0o755)
		add("engine/llama-server.exe", "new engine", 0o755)
		add("README.txt", "new readme", 0o644)
		zw.Close()
		f.Close()
		zipBytes, _ = os.ReadFile(path)
	}
	sum := sha256.Sum256(zipBytes)
	name := "CoffeeTalk-Portable-9.9.9-win-x64.zip"
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","html_url":"https://example.com/r","body":"New things","assets":[
				{"name":"CoffeeTalk-Setup-9.9.9.exe","browser_download_url":"%[1]s/setup","size":10,"digest":"sha256:00"},
				{"name":%[2]q,"browser_download_url":"%[1]s/zip","size":%[3]d,"digest":"sha256:%[4]s"}]}`,
				"http://"+r.Host, name, len(zipBytes), hex.EncodeToString(sum[:]))
		case "/zip":
			w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer gh.Close()
	API = gh.URL + "/latest"

	dir := t.TempDir() // the portable folder
	os.WriteFile(filepath.Join(dir, "CoffeeTalk.exe"), []byte("old program"), 0o755)
	os.MkdirAll(filepath.Join(dir, "engine"), 0o755)
	os.WriteFile(filepath.Join(dir, "engine", "llama-server.exe"), []byte("old engine"), 0o755)
	os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	os.WriteFile(filepath.Join(dir, "data", "coffeetalk.db"), []byte("my chats"), 0o644)

	st := &memSettings{m: map[string]string{}}
	m := New(config.Options{DataDir: filepath.Join(dir, "data")}, st)
	m.Kind, m.ExeDir = KindPortable, dir
	m.status.Kind, m.status.CanInstall, m.status.Current = KindPortable, true, "0.2.0"
	exited := make(chan func(), 1)
	m.Exit = func(after func()) { exited <- after }
	m.Relaunch = func() string { return "window" }

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, err := m.Check(ctx)
	if err != nil || !s.Available || s.Latest.Asset == nil || s.Latest.Asset.Name != name {
		t.Fatalf("check: %+v %v", s, err)
	}
	if err := m.Download(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(); err != nil {
		t.Fatal(err)
	}
	(<-exited)() // what runs after CoffeeTalk has stopped
	if b, _ := os.ReadFile(filepath.Join(dir, "engine", "llama-server.exe")); string(b) != "new engine" {
		t.Fatalf("engine not replaced: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "data", "coffeetalk.db")); string(b) != "my chats" {
		t.Fatal("data folder was touched")
	}
	for i := 0; i < 50 && !exists(filepath.Join(dir, "started.txt")); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "started.txt")); string(b) != "--after-update=window\n" {
		t.Fatalf("new version not started right: %q", b)
	}
	if !exists(filepath.Join(dir, "CoffeeTalk.exe.old")) {
		t.Fatal("old version should be kept until the new one starts")
	}
	// The new version tidies up when it starts.
	m2 := New(config.Options{DataDir: filepath.Join(dir, "data")}, st)
	m2.Kind, m2.ExeDir = KindPortable, dir
	m2.afterUpdate()
	if exists(filepath.Join(dir, "CoffeeTalk.exe.old")) || exists(filepath.Join(dir, "engine.old")) {
		t.Fatal("old files not removed")
	}
}

func TestChecksumMismatchIsRefused(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","assets":[{"name":"CoffeeTalk-Setup-9.9.9.exe","browser_download_url":"http://%s/f","size":4,"digest":"sha256:%064d"}]}`, r.Host, 0)
			return
		}
		w.Write([]byte("evil"))
	}))
	defer gh.Close()
	API = gh.URL + "/latest"
	m := New(config.Options{DataDir: t.TempDir()}, &memSettings{m: map[string]string{}})
	m.Kind = KindInstaller
	m.status.Kind, m.status.CanInstall, m.status.Current = KindInstaller, true, "0.2.0"
	ctx := context.Background()
	if _, err := m.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Download(ctx); err == nil {
		t.Fatal("a file that doesn't match its checksum was accepted")
	}
	if m.Status().State != "error" {
		t.Fatal("should report an error")
	}
}

func TestAutomaticUpdatesAreOptIn(t *testing.T) {
	st := &memSettings{m: map[string]string{}}
	m := &Manager{st: st, kick: make(chan struct{}, 1)}
	if c, d, i, chosen := m.Auto(); c || d || i || chosen {
		t.Fatalf("a new copy should do nothing by itself until asked: %v %v %v %v", c, d, i, chosen)
	}
	if m.Mode() != "off" {
		t.Fatalf("mode = %q, want off", m.Mode())
	}
	// Copies that chose under the older single setting keep their choice.
	st.m["update.mode"] = "auto"
	if c, d, i, chosen := m.Auto(); !c || !d || !i || !chosen {
		t.Fatal("an older \"auto\" choice should keep installing by itself")
	}
	st.m["update.mode"] = "ask"
	if c, d, i, _ := m.Auto(); !c || d || i {
		t.Fatal("an older \"ask\" choice should only check")
	}
	// Installing needs downloading, which needs checking.
	if err := m.SetAuto(false, false, true); err != nil {
		t.Fatal(err)
	}
	if c, d, i, _ := m.Auto(); !c || !d || !i {
		t.Fatal("turning on installing should turn on the steps before it")
	}
	if err := m.SetAuto(true, true, false); err != nil {
		t.Fatal(err)
	}
	if m.Mode() != "ask" {
		t.Fatalf("mode = %q, want ask", m.Mode())
	}
	// A broken combination saved by hand still can't install without checking.
	st.m["update.autoCheck"], st.m["update.autoDownload"], st.m["update.autoInstall"] = "0", "1", "1"
	if _, d, i, _ := m.Auto(); d || i {
		t.Fatal("nothing should download or install without checking")
	}
}
