// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package picturestest is a stand-in for stable-diffusion.cpp's sd-server, for tests: a test
// program runs itself again as the engine.
package picturestest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// Env is the environment variable that says the test program is meant to be the engine.
const Env = "KP_FAKE_SD"

func arg(name string) string {
	if i := slices.Index(os.Args, name); i >= 0 && i+1 < len(os.Args) {
		return os.Args[i+1]
	}
	return ""
}

// IsEngine reports whether this program was started as the picture engine.
func IsEngine() bool { return os.Getenv(Env) != "" && arg("--diffusion-model") != "" }

// Run is the engine. A prompt with "slow" in it is never finished, "stubborn" isn't even when
// it's cancelled, "crash" ends the engine and "too big" fails. Otherwise the picture has the size
// that was asked for.
func Run() {
	key, _ := os.ReadFile(arg("--api-key-file"))
	type job struct {
		prompt        string
		width, height int
		polls         int
		cancelled     bool
	}
	var mu sync.Mutex
	jobs := map[string]*job{}
	answer := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sdcpp/v1/capabilities", func(w http.ResponseWriter, r *http.Request) { answer(w, map[string]any{}) })
	mux.HandleFunc("POST /sdcpp/v1/img_gen", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Prompt        string
			Width, Height int
			Refs          []string `json:"ref_images"`
			Metadata      *bool    `json:"embed_image_metadata"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Metadata == nil || *in.Metadata {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if strings.Contains(in.Prompt, "crash") {
			_, _ = os.Stderr.WriteString("out of memory on Vulkan0\n")
			os.Exit(3)
		}
		mu.Lock()
		jobs["j1"] = &job{prompt: in.Prompt, width: in.Width, height: in.Height}
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		answer(w, map[string]any{"id": "j1", "status": "queued"})
	})
	mux.HandleFunc("GET /sdcpp/v1/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		j := jobs[r.PathValue("id")]
		if j == nil {
			http.NotFound(w, r)
			return
		}
		j.polls++
		switch {
		case j.cancelled && !strings.Contains(j.prompt, "stubborn"):
			answer(w, map[string]any{"status": "cancelled", "error": map[string]any{"message": "job cancelled by client"}})
		case strings.Contains(j.prompt, "too big"):
			answer(w, map[string]any{"status": "failed", "error": map[string]any{"message": "not enough memory"}})
		case j.polls > 2 && !strings.Contains(j.prompt, "slow") && !strings.Contains(j.prompt, "stubborn"):
			var b bytes.Buffer
			_ = jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, j.width, j.height)), nil)
			answer(w, map[string]any{"status": "completed", "result": map[string]any{"images": []any{
				map[string]any{"b64_json": base64.StdEncoding.EncodeToString(b.Bytes())}}}})
		default:
			answer(w, map[string]any{"status": "generating", "progress": map[string]any{"stage": "sampling", "completed": j.polls, "total": 4}})
		}
	})
	mux.HandleFunc("POST /sdcpp/v1/jobs/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if j := jobs[r.PathValue("id")]; j != nil {
			j.cancelled = true
		}
		mu.Unlock()
		answer(w, map[string]any{})
	})
	srv := &http.Server{Addr: "127.0.0.1:" + arg("--listen-port"), ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(key) == 0 || r.Header.Get("Authorization") != "Bearer "+string(key) {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			mux.ServeHTTP(w, r)
		})}
	_ = srv.ListenAndServe()
}
