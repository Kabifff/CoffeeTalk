// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Commands like Ollama's and LM Studio's `lms`: ps, run, stop, show, cp and rm. Those that need
// a model running talk to CoffeeTalk on this computer through its Ollama-style API, which works
// without a key from the same computer (unless that was turned off in Settings).

func (a *app) local() string {
	host := a.opts.Listen
	if strings.HasPrefix(host, "0.0.0.0:") || strings.HasPrefix(host, ":") {
		host = "127.0.0.1:" + strings.TrimPrefix(strings.TrimPrefix(host, "0.0.0.0"), ":")
	}
	return "http://" + host
}

func (a *app) needRunning() {
	if !alreadyRunning(strings.TrimPrefix(a.local(), "http://")) {
		fatal(errors.New("CoffeeTalk isn't running. Start it first (coffeetalk, or coffeetalk serve)"))
	}
}

func (a *app) post(path string, body any) (*http.Response, error) {
	b, _ := json.Marshal(body)
	resp, err := http.Post(a.local()+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return nil, errors.New(e.Error)
	}
	return resp, nil
}

// ps lists the loaded models, like `ollama ps` and `lms ps`.
func (a *app) ps() {
	a.needRunning()
	resp, err := http.Get(a.local() + "/api/ps")
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Models []struct {
			Name      string `json:"name"`
			Size      int64  `json:"size"`
			ExpiresAt string `json:"expires_at"`
		} `json:"models"`
	}
	if resp.StatusCode != 200 {
		fatal(fmt.Errorf("CoffeeTalk answered %s (is the Ollama-style API allowed from this computer in Settings?)", resp.Status))
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if len(out.Models) == 0 {
		fmt.Println("No model is loaded. One loads when you send a message (or: coffeetalk run MODEL).")
		return
	}
	tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "LOADED\tSIZE")
	for _, m := range out.Models {
		fmt.Fprintf(tw, "%s\t%.1f GB\n", m.Name, float64(m.Size)/1e9)
	}
	tw.Flush()
}

// stop unloads a model, like `ollama stop` and `lms unload`.
func (a *app) stop(name string) {
	if name == "" {
		fatal(errors.New("say which model, e.g. coffeetalk stop qwen3.5-9b (see coffeetalk ps)"))
	}
	a.needRunning()
	resp, err := a.post("/api/generate", map[string]any{"model": name, "keep_alive": 0, "stream": false})
	if err != nil {
		fatal(err)
	}
	resp.Body.Close()
	fmt.Println("Unloaded " + name + ".")
}

// run chats with a model in the terminal, like `ollama run`. With a prompt it answers once.
func (a *app) runChat(name string, prompt []string) {
	if name == "" {
		fatal(errors.New("say which model, e.g. coffeetalk run qwen3.5-9b (see coffeetalk models)"))
	}
	a.needRunning()
	var history []map[string]string
	ask := func(text string) {
		history = append(history, map[string]string{"role": "user", "content": text})
		resp, err := a.post("/api/chat", map[string]any{"model": name, "messages": history, "stream": true})
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			history = history[:len(history)-1]
			return
		}
		defer resp.Body.Close()
		var answer, thinking strings.Builder
		dec := json.NewDecoder(resp.Body)
		for {
			var ev struct {
				Message struct {
					Content  string `json:"content"`
					Thinking string `json:"thinking"`
				} `json:"message"`
				Done  bool   `json:"done"`
				Error string `json:"error"`
			}
			if err := dec.Decode(&ev); err != nil {
				if !errors.Is(err, io.EOF) {
					fmt.Fprintln(os.Stderr, "\nError:", err)
				}
				break
			}
			if ev.Error != "" {
				fmt.Fprintln(os.Stderr, "\nError:", ev.Error)
				break
			}
			if ev.Message.Thinking != "" {
				if thinking.Len() == 0 {
					fmt.Print("\x1b[2m") // thinking in dim text
				}
				thinking.WriteString(ev.Message.Thinking)
				fmt.Print(ev.Message.Thinking)
			}
			if ev.Message.Content != "" {
				if thinking.Len() > 0 && answer.Len() == 0 {
					fmt.Print("\x1b[0m\n\n")
				}
				answer.WriteString(ev.Message.Content)
				fmt.Print(ev.Message.Content)
			}
			if ev.Done {
				break
			}
		}
		fmt.Print("\x1b[0m\n")
		history = append(history, map[string]string{"role": "assistant", "content": answer.String()})
	}
	if len(prompt) > 0 {
		ask(strings.Join(prompt, " "))
		return
	}
	fmt.Println("Chatting with " + name + ". Type /bye (or press Ctrl+C) to stop, /clear to start over.")
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for {
		fmt.Print(">>> ")
		if !in.Scan() {
			fmt.Println()
			return
		}
		line := strings.TrimSpace(in.Text())
		switch line {
		case "":
			continue
		case "/bye", "/exit", "/quit":
			return
		case "/clear":
			history = nil
			fmt.Println("Started over.")
			continue
		}
		ask(line)
	}
}

// show prints what a model's file says about it, like `ollama show`.
func (a *app) show(name string) {
	m := a.findModel(name)
	info, err := models.ReadGGUF(m.Path)
	if err != nil {
		fatal(err)
	}
	tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	row := func(k string, v any) {
		if s := fmt.Sprint(v); s != "" && s != "0" {
			fmt.Fprintf(tw, "  %s\t%s\n", k, s)
		}
	}
	fmt.Println("Model")
	row("name", m.Name)
	row("architecture", info.Arch)
	row("size", info.SizeLabel)
	row("parameters", fmt.Sprintf("%.2fB", float64(info.Params)/1e9))
	row("quantization", info.FileType)
	row("context length", info.Context)
	row("embedding length", info.Embedding)
	row("layers", info.Layers)
	if info.Experts > 0 {
		row("experts", fmt.Sprintf("%d (%d used)", info.Experts, info.ExpertsUsed))
	}
	row("file", m.Path)
	tw.Flush()
	fmt.Println("\nCapabilities")
	caps := []string{"completion"}
	if info.Tools {
		caps = append(caps, "tools")
	}
	if info.Thinking {
		caps = append(caps, "thinking")
	}
	if m.MMProj != "" {
		caps = append(caps, "vision")
	}
	if info.Pooling {
		caps = []string{"embedding"}
	}
	fmt.Println("  " + strings.Join(caps, ", "))
	if info.License != "" {
		fmt.Println("\nLicense\n  " + info.License)
	}
}

// cp makes another entry for a model's file with its own settings, like `ollama cp`.
func (a *app) cp(src, dst string) {
	if src == "" || dst == "" {
		fatal(errors.New("say which model and the new name, e.g. coffeetalk cp qwen3.5-9b \"Qwen long memory\""))
	}
	m := a.findModel(src)
	c, err := a.mods.Copy(m.ID, dst)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("Made %s (%s). It uses the same file; change its settings under Models → My models.\n", c.Name, c.ID)
}

// rm removes a model, like `ollama rm`.
func (a *app) rm(name string) {
	m := a.findModel(name)
	if alreadyRunning(strings.TrimPrefix(a.local(), "http://")) {
		if resp, err := a.post("/api/generate", map[string]any{"model": m.ID, "keep_alive": 0, "stream": false}); err == nil {
			resp.Body.Close()
			time.Sleep(time.Second)
		}
	}
	if err := a.mods.Delete(m.ID); err != nil {
		fatal(err)
	}
	fmt.Println("Removed " + m.Name + ".")
}

func (a *app) findModel(name string) *store.Model {
	if name == "" {
		fatal(errors.New("say which model (see coffeetalk models)"))
	}
	list, _ := a.st.ListModels()
	base := strings.TrimSuffix(name, ":latest")
	for i := range list {
		m := &list[i]
		if m.ID == base || strings.EqualFold(m.Name, name) || strings.EqualFold(m.CatalogID, base) {
			return m
		}
	}
	fatal(fmt.Errorf("no installed model called %q (see coffeetalk models)", name))
	return nil
}
