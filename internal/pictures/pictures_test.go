// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package pictures

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/pictures/picturestest"
)

func TestMain(m *testing.M) {
	if picturestest.IsEngine() {
		picturestest.Run()
		return
	}
	os.Exit(m.Run())
}

func fake(t *testing.T) *Manager {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(picturestest.Env, "1")
	m := New(t.TempDir(), false)
	m.FixedBinary = self
	t.Cleanup(m.Stop)
	return m
}

func dims(t *testing.T, jpg []byte) (int, int) {
	t.Helper()
	c, _, err := image.DecodeConfig(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	return c.Width, c.Height
}

func TestMakesAPicture(t *testing.T) {
	m := fake(t)
	freed := 0
	m.Free = func(context.Context) error { freed++; return nil }
	var said []string
	jpg, err := m.Make(context.Background(), Request{Prompt: "a boat", Shape: "wide"}, func(s string) {
		if !slices.Contains(said, s) {
			said = append(said, s)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if w, h := dims(t, jpg); w != 1360 || h != 768 {
		t.Errorf("wide is %d×%d", w, h)
	}
	if freed != 1 || !slices.Contains(said, "Drawing… step 1 of 4") {
		t.Errorf("freed %d times, said %q", freed, said)
	}
	if !m.Status().Running {
		t.Error("the engine should stay ready for the next picture")
	}
	if exists(filepath.Join(m.engineRoot(), "key.txt")) {
		t.Error("the key was left on the disk")
	}

	// A chat model that's about to load gets the graphics card to itself.
	let := false
	if err := m.MakeRoom(context.Background(), func() { let = m.cmd == nil }); err != nil || !let {
		t.Error("the engine wasn't stopped first", err)
	}
}

func TestChangedPictureKeepsItsShape(t *testing.T) {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 600, 900)), nil)
	ref := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	for _, c := range []struct {
		r    Request
		w, h int
	}{
		{Request{Refs: []string{ref}}, 832, 1248},
		{Request{Refs: []string{ref}, Shape: "square"}, 1024, 1024},
		{Request{Refs: []string{"data:image/webp;base64,AAAA"}}, 1024, 1024},
		{Request{}, 1024, 1024},
		{Request{Small: true}, 512, 512},
		{Request{Shape: "tall"}, 768, 1360},
	} {
		if w, h := size(c.r); w != c.w || h != c.h {
			t.Errorf("%q with %d pictures: %d×%d, want %d×%d", c.r.Shape, len(c.r.Refs), w, h, c.w, c.h)
		}
	}
}

func TestStoppingAPicture(t *testing.T) {
	m := fake(t)
	old := stopWait
	stopWait = time.Second
	t.Cleanup(func() { stopWait = old })
	for prompt, running := range map[string]bool{"slow boat": true, "stubborn boat": false} {
		ctx, cancel := context.WithCancel(context.Background())
		_, err := m.Make(ctx, Request{Prompt: prompt}, func(s string) {
			if strings.HasPrefix(s, "Drawing") {
				cancel()
			}
		})
		if err == nil || m.Drawing() {
			t.Errorf("%s: not stopped (%v)", prompt, err)
		}
		if m.Status().Running != running {
			t.Errorf("%s: engine running is %v", prompt, !running)
		}
		cancel()
	}
	// And it still works afterwards.
	if _, err := m.Make(context.Background(), Request{Prompt: "a boat"}, func(string) {}); err != nil {
		t.Error(err)
	}
}

func TestSaysWhyItFailed(t *testing.T) {
	m := fake(t)
	for prompt, want := range map[string]string{"crash": "out of memory on Vulkan0", "too big": "not enough memory"} {
		_, err := m.Make(context.Background(), Request{Prompt: prompt}, func(string) {})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", prompt, err)
		}
	}
}

func TestSetup(t *testing.T) {
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	name := "sd-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	w, _ := zw.Create(name)
	_, _ = w.Write([]byte("engine"))
	zw.Close()
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	bad := true
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/e.zip"):
			_, _ = w.Write(z.Bytes())
		case r.URL.Path == "/two" && bad:
			_, _ = w.Write([]byte("tampered"))
		default:
			_, _ = w.Write([]byte("model" + r.URL.Path))
		}
	}))
	defer ts.Close()
	oe, om, oeb, ohf := engines, modelFiles, EngineBase, HFBase
	defer func() { engines, modelFiles, EngineBase, HFBase = oe, om, oeb, ohf }()
	EngineBase, HFBase = ts.URL, ts.URL
	engines = map[string]file{runtime.GOOS + "/" + runtime.GOARCH: {name: "e.zip", size: int64(z.Len()), sha: sum(z.Bytes())}}
	modelFiles = []file{{"one", "/one", 9, sum([]byte("model/one"))}, {"two", "/two", 9, sum([]byte("model/two"))}}

	m := New(t.TempDir(), false)
	setup := func() Status {
		t.Helper()
		if err := m.Setup(); err != nil {
			t.Fatal(err)
		}
		for i := 0; m.Busy(); i++ {
			if i > 500 {
				t.Fatal("still downloading")
			}
			time.Sleep(20 * time.Millisecond)
		}
		return m.Status()
	}
	if st := setup(); st.Ready || st.Left != 9 || !strings.Contains(st.Progress.Error, "checksum") {
		t.Errorf("a file that was tampered with: %+v", st)
	}
	bad = false
	if st := setup(); !st.Ready || st.Progress.Error != "" {
		t.Errorf("not ready: %+v", st)
	}
	if err := m.Remove(); err != nil || m.Ready() || exists(m.modelsDir()) {
		t.Error("not removed", err)
	}
	m.Mobile = true
	if m.Status().Supported || m.Setup() == nil {
		t.Error("phones can't make pictures")
	}
}
