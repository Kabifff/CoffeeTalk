// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package models handles the free model catalog, Hugging Face search, downloads and imports.
package models

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

//go:embed catalog.json
var catalogJSON []byte

// Entry is one model in the built-in catalog.
type Entry struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Maker    string   `json:"maker"`
	License  string   `json:"license"`
	Repo     string   `json:"repo"`
	File     string   `json:"file,omitempty"`
	Files    []string `json:"files,omitempty"`
	MMProj   string   `json:"mmproj,omitempty"`
	SizeGB   float64  `json:"sizeGB"`
	MinRamGB float64  `json:"minRamGB"`
	Tags     []string `json:"tags"`
	About    string   `json:"about"`
	PageURL  string   `json:"pageUrl"`
}

// AllFiles returns the model's weight files (one, or several split parts).
func (e Entry) AllFiles() []string {
	if len(e.Files) > 0 {
		return e.Files
	}
	return []string{e.File}
}

// Catalog returns the built-in list of free models.
func Catalog() []Entry {
	var list []Entry
	_ = json.Unmarshal(catalogJSON, &list)
	for i := range list {
		list[i].PageURL = "https://huggingface.co/" + list[i].Repo
	}
	return list
}

// FindEntry looks up a catalog model by ID.
func FindEntry(id string) (Entry, bool) {
	for _, e := range Catalog() {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// HFBase is the Hugging Face address (a variable so tests can swap it).
var HFBase = "https://huggingface.co"

// Job is a download in progress.
type Job struct {
	ID      string  `json:"id"` // the model ID being installed
	Name    string  `json:"name"`
	File    string  `json:"file"`
	Done    int64   `json:"done"`
	Total   int64   `json:"total"`
	Status  string  `json:"status"` // downloading, done, failed, cancelled
	Error   string  `json:"error"`
	Started int64   `json:"started"`
	Request Request `json:"request"`
	cancel  context.CancelFunc
}

// Manager downloads and tracks models.
type Manager struct {
	Dir  string
	st   *store.Store
	mu   sync.Mutex
	jobs map[string]*Job
}

// NewManager makes a model manager that stores files under dir.
func NewManager(dir string, st *store.Store) *Manager {
	return &Manager{Dir: dir, st: st, jobs: map[string]*Job{}}
}

// Jobs lists current and recent downloads.
func (m *Manager) Jobs() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Job{}
	for _, j := range m.jobs {
		out = append(out, *j)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Started > out[k].Started })
	return out
}

// Cancel stops a download (the partial file is kept so it can resume).
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, ok := m.jobs[id]; ok && j.cancel != nil && j.Status == "downloading" {
		j.cancel()
		j.Status = "cancelled"
	}
}

// Request describes what to download.
type Request struct {
	CatalogID string   `json:"catalogId"`
	Repo      string   `json:"repo"`
	Files     []string `json:"files"`
	MMProj    string   `json:"mmproj"`
	Name      string   `json:"name"`
}

var safeRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
var safeFile = regexp.MustCompile(`^[A-Za-z0-9._/-]+\.gguf$`)

// Start begins downloading a model in the background and returns its model ID.
func (m *Manager) Start(req Request) (string, error) {
	var name, repo, mmproj, catalogID string
	var files []string
	if req.CatalogID != "" {
		e, ok := FindEntry(req.CatalogID)
		if !ok {
			return "", errors.New("that model isn't in the catalog")
		}
		name, repo, files, mmproj, catalogID = e.Name, e.Repo, e.AllFiles(), e.MMProj, e.ID
	} else {
		name, repo, files, mmproj = req.Name, req.Repo, req.Files, req.MMProj
	}
	if !safeRepo.MatchString(repo) || len(files) == 0 {
		return "", errors.New("pick a Hugging Face repository and at least one .gguf file")
	}
	for _, f := range append(append([]string{}, files...), mmproj) {
		if f != "" && (!safeFile.MatchString(f) || strings.Contains(f, "..")) {
			return "", fmt.Errorf("not a model file: %s", f)
		}
	}
	id := catalogID
	if id == "" {
		id = ModelIDFor(repo, files[0])
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(files[0]), ".gguf")
	}
	m.mu.Lock()
	if j, ok := m.jobs[id]; ok && j.Status == "downloading" {
		m.mu.Unlock()
		return id, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &Job{ID: id, Name: name, Status: "downloading", Started: time.Now().Unix(), Request: req, cancel: cancel}
	m.jobs[id] = job
	m.mu.Unlock()

	go func() {
		err := m.run(ctx, job, id, name, repo, files, mmproj, catalogID)
		m.mu.Lock()
		defer m.mu.Unlock()
		switch {
		case err == nil:
			job.Status = "done"
		case errors.Is(err, context.Canceled):
			job.Status = "cancelled"
		default:
			job.Status, job.Error = "failed", err.Error()
		}
	}()
	return id, nil
}

// ModelIDFor makes a readable ID from a repository and file name.
func ModelIDFor(repo, file string) string {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(file), ".gguf"))
	base = regexp.MustCompile(`-0*1-of-\d+$`).ReplaceAllString(base, "")
	owner := strings.ToLower(strings.SplitN(repo, "/", 2)[0])
	id := regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(owner+"--"+base, "-")
	if len(id) > 90 {
		id = id[:90]
	}
	return id
}

func (m *Manager) headers() map[string]string {
	if tok := m.st.GetSetting("hf.token", ""); tok != "" {
		return map[string]string{"Authorization": "Bearer " + tok}
	}
	return nil
}

func (m *Manager) run(ctx context.Context, job *Job, id, name, repo string, files []string, mmproj, catalogID string) error {
	dir := filepath.Join(m.Dir, filepath.FromSlash(repo))
	var size int64
	var first string
	all := append([]string{}, files...)
	if mmproj != "" {
		all = append(all, mmproj)
	}
	for i, f := range all {
		dest := filepath.Join(dir, filepath.FromSlash(f))
		m.mu.Lock()
		job.File, job.Done, job.Total = f, 0, 0
		m.mu.Unlock()
		if st, err := os.Stat(dest); err != nil || st.Size() == 0 {
			u := HFBase + "/" + repo + "/resolve/main/" + pathEscape(f) + "?download=true"
			err := download.File(ctx, u, dest, m.headers(), func(d, t int64) {
				m.mu.Lock()
				job.Done, job.Total = d, t
				m.mu.Unlock()
			})
			if err != nil {
				return err
			}
		}
		if st, err := os.Stat(dest); err == nil {
			size += st.Size()
		}
		if i == 0 {
			first = dest
		}
	}
	mm := ""
	if mmproj != "" {
		mm = filepath.Join(dir, filepath.FromSlash(mmproj))
	}
	settings := "{}"
	if old, err := m.st.GetModel(id); err == nil {
		settings = old.Settings
	} else if isEmbedding(catalogID) {
		settings = `{"embedding":true}` // ready for knowledge bases
	}
	return m.st.SaveModel(&store.Model{ID: id, Name: name, Source: map[bool]string{true: "catalog", false: "huggingface"}[catalogID != ""],
		Repo: repo, Path: first, MMProj: mm, Size: size, CatalogID: catalogID, Settings: settings})
}

func pathEscape(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// Delete removes an installed model and, if CoffeeTalk downloaded it, its files.
func (m *Manager) Delete(id string) error {
	mod, err := m.st.GetModel(id)
	if err != nil {
		return err
	}
	if mod.Source == "catalog" || mod.Source == "huggingface" {
		inModels := func(p string) bool {
			rel, err := filepath.Rel(m.Dir, p)
			return err == nil && !strings.HasPrefix(rel, "..")
		}
		dir := filepath.Dir(mod.Path)
		if inModels(mod.Path) {
			// Split models have sibling parts named …-0000N-of-0000M.gguf.
			if re := regexp.MustCompile(`-0*1-of-(\d+)\.gguf$`); re.MatchString(mod.Path) {
				prefix := re.ReplaceAllString(filepath.Base(mod.Path), "")
				entries, _ := os.ReadDir(dir)
				for _, e := range entries {
					if strings.HasPrefix(e.Name(), prefix+"-") && strings.HasSuffix(e.Name(), ".gguf") {
						_ = os.Remove(filepath.Join(dir, e.Name()))
					}
				}
			}
			_ = os.Remove(mod.Path)
		}
		if mod.MMProj != "" && inModels(mod.MMProj) && !m.mmprojShared(mod) {
			_ = os.Remove(mod.MMProj)
		}
		_ = os.Remove(dir) // only succeeds when empty
	}
	return m.st.DeleteModel(id)
}

func (m *Manager) mmprojShared(mod *store.Model) bool {
	list, _ := m.st.ListModels()
	for _, o := range list {
		if o.ID != mod.ID && o.MMProj == mod.MMProj {
			return true
		}
	}
	return false
}

// --- Hugging Face search ---

// HubModel is a search result from Hugging Face.
type HubModel struct {
	Repo      string `json:"repo"`
	Downloads int64  `json:"downloads"`
	Likes     int64  `json:"likes"`
	Updated   string `json:"updated"`
	Gated     bool   `json:"gated"`
}

// HubFile is a .gguf file inside a repository (split files are grouped).
type HubFile struct {
	Name  string   `json:"name"`
	Parts []string `json:"parts"`
	Size  int64    `json:"size"`
	Quant string   `json:"quant"`
	IsMM  bool     `json:"isMmproj"`
}

var hubClient = &http.Client{Timeout: 30 * time.Second}

func (m *Manager) hubGet(ctx context.Context, path string, v any) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, HFBase+path, nil)
	req.Header.Set("User-Agent", download.UserAgent)
	for k, val := range m.headers() {
		req.Header.Set(k, val)
	}
	resp, err := hubClient.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach Hugging Face: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Hugging Face answered %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// SearchHub finds GGUF models on Hugging Face, most downloaded first.
func (m *Manager) SearchHub(ctx context.Context, q string) ([]HubModel, error) {
	var raw []struct {
		ID           string `json:"id"`
		Downloads    int64  `json:"downloads"`
		Likes        int64  `json:"likes"`
		LastModified string `json:"lastModified"`
		Gated        any    `json:"gated"`
	}
	v := url.Values{"filter": {"gguf"}, "sort": {"downloads"}, "direction": {"-1"}, "limit": {"40"}}
	if q = strings.TrimSpace(q); q != "" {
		v.Set("search", q)
	}
	if err := m.hubGet(ctx, "/api/models?"+v.Encode(), &raw); err != nil {
		return nil, err
	}
	out := []HubModel{}
	for _, r := range raw {
		g, _ := r.Gated.(bool)
		if s, ok := r.Gated.(string); ok && s != "" && s != "false" {
			g = true
		}
		out = append(out, HubModel{Repo: r.ID, Downloads: r.Downloads, Likes: r.Likes, Updated: r.LastModified, Gated: g})
	}
	return out, nil
}

var quantRe = regexp.MustCompile(`(?i)(UD-)?(IQ\d_[A-Z]+|Q\d_K(_[SMLX]+)?|Q\d_\d|Q\d_K_XL|MXFP4(_MOE)?|BF16|F16|F32|TQ\d_\d)`)
var partRe = regexp.MustCompile(`-(\d{5})-of-(\d{5})\.gguf$`)

// HubFiles lists the .gguf files in a repository, grouping split parts.
func (m *Manager) HubFiles(ctx context.Context, repo string) ([]HubFile, error) {
	if !safeRepo.MatchString(repo) {
		return nil, errors.New("not a repository name")
	}
	var info struct {
		Siblings []struct {
			Name string `json:"rfilename"`
			Size int64  `json:"size"`
		} `json:"siblings"`
	}
	if err := m.hubGet(ctx, "/api/models/"+repo+"?blobs=true", &info); err != nil {
		return nil, err
	}
	groups := map[string]*HubFile{}
	var order []string
	for _, s := range info.Siblings {
		if !strings.HasSuffix(s.Name, ".gguf") {
			continue
		}
		// Skip helper files for speculative decoding; they aren't models on their own.
		lb := strings.ToLower(filepath.Base(s.Name))
		if strings.HasPrefix(lb, "mtp-") || strings.HasPrefix(lb, "eagle") || strings.HasPrefix(lb, "dspark") || strings.HasPrefix(strings.ToLower(s.Name), "mtp/") {
			continue
		}
		key := partRe.ReplaceAllString(s.Name, ".gguf")
		g, ok := groups[key]
		if !ok {
			g = &HubFile{Name: key, IsMM: strings.Contains(strings.ToLower(filepath.Base(s.Name)), "mmproj")}
			if q := quantRe.FindString(filepath.Base(s.Name)); q != "" {
				g.Quant = strings.ToUpper(q)
			}
			groups[key] = g
			order = append(order, key)
		}
		g.Parts = append(g.Parts, s.Name)
		g.Size += s.Size
	}
	out := []HubFile{}
	for _, k := range order {
		g := groups[k]
		sort.Strings(g.Parts)
		out = append(out, *g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsMM != out[j].IsMM {
			return !out[i].IsMM
		}
		return out[i].Size < out[j].Size
	})
	return out, nil
}

// ImportFile registers a .gguf file that's already on this computer.
func (m *Manager) ImportFile(path, name string) (*store.Model, error) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil, errors.New("couldn't find that file")
	}
	if !isGGUF(path) {
		return nil, errors.New("that file isn't a GGUF model")
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".gguf")
	}
	mod := &store.Model{ID: "file--" + regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(strings.ToLower(name), "-"), Name: name, Source: "file", Path: path, Size: st.Size()}
	return mod, m.st.SaveModel(mod)
}

func isGGUF(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 4)
	if _, err := f.Read(b); err != nil {
		return false
	}
	return string(b) == "GGUF"
}

// isEmbedding reports whether a catalog model is an embedding model (for knowledge bases).
func isEmbedding(catalogID string) bool {
	for _, e := range Catalog() {
		if e.ID == catalogID {
			for _, t := range e.Tags {
				if t == "embedding" {
					return true
				}
			}
		}
	}
	return false
}
