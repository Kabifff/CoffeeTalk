// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/storage"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Backups. A backup holds what one person made: their chats, projects, assistants, knowledge
// bases, flashcards, opening cards and memories, in a zip with a JSON file for each (one for all the memories; chats exactly as "Save as JSON" writes them, so one can
// be taken out and imported alone). An admin can save it to a folder on this computer; anyone can
// download theirs. Bringing one back, like importing a chat, only adds what isn't there.

const (
	backupInfoFile  = "coffeetalk-backup.json"
	backupVersion   = 1
	backupFolderKey = "backup.folder"
	maxImport       = 2 << 30   // bytes in an imported file
	maxImportEntry  = 512 << 20 // bytes in one chat (its pictures, mostly) or other thing in it
)

var errNewerBackup = errors.New("this backup was made by a newer CoffeeTalk: update this one first")

type backupInfo struct {
	App        string       `json:"app"`
	Version    int          `json:"version"`
	AppVersion string       `json:"appVersion"`
	User       string       `json:"user"`
	CreatedAt  int64        `json:"createdAt"`
	Counts     backupCounts `json:"counts"`
}

type backupCounts struct {
	Chats      int `json:"chats"`
	Projects   int `json:"projects"`
	Assistants int `json:"assistants"`
	Knowledge  int `json:"knowledge"`
	Memories   int `json:"memories"`
	Decks      int `json:"decks"`
	Locked     int `json:"locked,omitempty"` // chats that couldn't be opened, so aren't in it
}

// savedChat is a chat as "Save as JSON" and backups write it.
type savedChat struct {
	Chat      *store.Chat     `json:"chat"`
	Messages  []store.Message `json:"messages"`
	Knowledge []string        `json:"knowledge,omitempty"`
	// Whose file it is, when that isn't the chat's owner: user IDs only mean something on the
	// computer the file came from.
	ExportedBy int64 `json:"exportedBy,omitempty"`
}

func (s *Server) savedChat(c *store.Chat, by int64) (*savedChat, error) {
	msgs, err := s.St.Messages(c.ID)
	if err != nil {
		return nil, err
	}
	if err := s.St.LoadFiles(c.ID, msgs); err != nil {
		return nil, err
	}
	return &savedChat{Chat: c, Messages: msgs, Knowledge: s.St.ChatKnowledge(c.ID), ExportedBy: by}, nil
}

// writeBackup writes everything u made to w, encrypted if there's a password.
func (s *Server) writeBackup(w io.Writer, u *store.User, password string) (n backupCounts, err error) {
	if !s.St.HasKeys(u.ID) {
		return n, errors.New("sign in with your password once so CoffeeTalk can open your chats")
	}
	var lock *sealer
	if password != "" {
		if lock, err = newSealer(w, password); err != nil {
			return n, err
		}
		w = lock
	}
	z := zip.NewWriter(w)
	add := func(name string, v any) error {
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		return json.NewEncoder(f).Encode(v)
	}
	projects, err := s.St.ListProjects(u.ID)
	if err != nil {
		return n, err
	}
	for _, x := range projects {
		p, err := s.St.GetProject(u.ID, x.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue // deleted meanwhile
		}
		if err == nil && p.Locked {
			err = store.ErrProjectLocked
		}
		if err == nil {
			err = add("projects/"+p.ID+".json", p)
		}
		if err != nil {
			return n, err
		}
		n.Projects++
	}
	assistants, err := s.St.ListAssistants(u.ID)
	if err != nil {
		return n, err
	}
	for _, a := range assistants {
		if a.Locked {
			return n, store.ErrAssistantLocked
		}
		if err := add("assistants/"+a.ID+".json", a); err != nil {
			return n, err
		}
		n.Assistants++
	}
	cards, err := s.St.GetCards(u.ID)
	if err != nil {
		return n, err
	}
	if cards != nil {
		if err := add("cards/cards.json", cards); err != nil {
			return n, err
		}
	}
	kbs, err := s.St.ListKnowledge(u.ID)
	if err != nil {
		return n, err
	}
	for _, x := range kbs {
		k, err := s.St.ExportKnowledge(u.ID, x.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err == nil {
			err = add("knowledge/"+k.ID+".json", k)
		}
		if err != nil {
			return n, err
		}
		n.Knowledge++
	}
	decks, err := s.St.Decks(u.ID)
	if err != nil {
		return n, err
	}
	for _, x := range decks {
		d, err := s.St.ExportDeck(u.ID, x.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err == nil {
			err = add("flashcards/"+d.ID+".json", d)
		}
		if err != nil {
			return n, err
		}
		n.Decks++
	}
	memories, err := s.St.Memories(u.ID)
	if err == nil && len(memories) > 0 {
		err = add("memory/memories.json", memories)
	}
	if err != nil {
		return n, err
	}
	n.Memories = len(memories)
	ids, err := s.St.OwnChatIDs(u.ID)
	if err != nil {
		return n, err
	}
	for _, id := range ids {
		c, err := s.St.GetChat(u.ID, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return n, err
		}
		if c.Locked {
			n.Locked++
			continue
		}
		sc, err := s.savedChat(c, 0)
		if err == nil {
			err = add("chats/"+c.ID+".json", sc)
		}
		if err != nil {
			return n, err
		}
		n.Chats++
	}
	if err := add(backupInfoFile, backupInfo{App: config.AppName, Version: backupVersion, AppVersion: config.Version,
		User: u.Username, CreatedAt: time.Now().Unix(), Counts: n}); err != nil {
		return n, err
	}
	if err := z.Close(); err != nil {
		return n, err
	}
	if lock != nil {
		return n, lock.Close()
	}
	return n, nil
}

// --- making one ---

func backupPrefix(u *store.User) string { return "CoffeeTalk backup " + safeName(u.Username) + " " }

func backupName(u *store.User, password string) string {
	ext := ".zip"
	if password != "" {
		ext = ".ctbackup"
	}
	return backupPrefix(u) + time.Now().Format("2006-01-02 15.04.05") + ext
}

// isBackupName reports whether a file is one of this person's backups (and so one they may bring
// back or delete here).
func isBackupName(u *store.User, name string) bool {
	rest, ok := strings.CutPrefix(name, backupPrefix(u))
	return ok && backupRest.MatchString(rest)
}

var backupRest = regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\d\.\d\d\.\d\d\.(zip|ctbackup)$`)

// usualBackupFolder is where backups go until someone chooses: on the drive with CoffeeTalk's data,
// but outside its folder, which uninstalling removes. When that's the drive Windows is on, or this
// isn't Windows, there's no usual place: filling that drive up should be a choice.
func usualBackupFolder(dataVolume, systemDrive string) string {
	if dataVolume == "" || systemDrive == "" || strings.EqualFold(dataVolume, systemDrive) {
		return ""
	}
	return dataVolume + `\CoffeeTalk backups`
}

func (s *Server) backupFolder() string {
	if f := s.St.GetSetting(backupFolderKey, ""); f != "" {
		return f
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	return usualBackupFolder(filepath.VolumeName(s.Opts.DataDir), os.Getenv("SystemDrive"))
}

// mayUseFolders: saving to a folder on the CoffeeTalk computer is for admins, like its other
// folders. On a phone the app can't write outside its own storage, so there it's download only.
func (s *Server) mayUseFolders(u *store.User) bool { return u.IsAdmin && !s.Opts.Mobile }

type backupFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	At     int64  `json:"at"`
	Locked bool   `json:"locked"` // needs a password
}

func (s *Server) handleBackups(w http.ResponseWriter, r *http.Request, u *store.User) {
	out := map[string]any{"canFolder": s.mayUseFolders(u)}
	if s.mayUseFolders(u) {
		dir := s.backupFolder()
		files := []backupFile{}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.Mode().IsRegular() && isBackupName(u, e.Name()) {
				files = append(files, backupFile{Name: e.Name(), Size: info.Size(), At: info.ModTime().Unix(), Locked: strings.HasSuffix(e.Name(), ".ctbackup")})
			}
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Name > files[j].Name })
		out["folder"], out["files"] = dir, files
		if free, err := storage.FreeSpace(dir); dir != "" && err == nil {
			out["free"] = free
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// backupBlocked says why backups can't be made or brought back right now, or "".
func (s *Server) backupBlocked() string {
	if s.mover.Busy() {
		return "CoffeeTalk is moving its data folder. Try again in a few minutes."
	}
	return ""
}

func (s *Server) handleMakeBackup(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Password string `json:"password"`
		Folder   string `json:"folder"` // on this computer; empty to download it instead
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Folder == "" {
		if !s.St.HasKeys(u.ID) {
			writeErr(w, http.StatusConflict, "sign in with your password once so CoffeeTalk can open your chats")
			return
		}
		// The page then opens an ordinary download link, which every browser and the phone app can
		// save without holding the whole file in memory. The backup is made as it's downloaded.
		writeJSON(w, http.StatusOK, map[string]string{"url": "/api/backup/download/" + s.downloads.add(u.ID, in.Password)})
		return
	}
	if !s.mayUseFolders(u) {
		writeErr(w, http.StatusForbidden, "only an admin can save to a folder on this computer: download the backup instead")
		return
	}
	s.backups.Add(1)
	defer s.backups.Add(-1)
	if why := s.backupBlocked(); why != "" {
		writeErr(w, http.StatusServiceUnavailable, why)
		return
	}
	dir := filepath.Clean(strings.TrimSpace(in.Folder))
	if !filepath.IsAbs(dir) {
		writeErr(w, http.StatusBadRequest, `choose a full folder path, like D:\CoffeeTalk backups`)
		return
	}
	if config.SameFolder(dir, s.Opts.DataDir) || config.Inside(dir, s.Opts.DataDir) {
		writeErr(w, http.StatusBadRequest, "choose a folder outside CoffeeTalk's data folder, so the backup is still there if that one is lost")
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, http.StatusBadRequest, "couldn't make that folder: "+err.Error())
		return
	}
	name := backupName(u, in.Password)
	size, n, err := s.saveBackup(filepath.Join(dir, name), u, in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't save the backup: "+err.Error())
		return
	}
	_ = s.St.SetSetting(backupFolderKey, dir)
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "folder": dir, "size": size, "counts": n})
}

// saveBackup writes a backup under another name first, so a file with a backup's name is whole.
func (s *Server) saveBackup(path string, u *store.User, password string) (int64, backupCounts, error) {
	var n backupCounts
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, n, err
	}
	n, err = s.writeBackup(f, u, password)
	if err == nil {
		err = f.Sync()
	}
	var size int64
	if info, e := f.Stat(); e == nil {
		size = info.Size()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		_ = os.Remove(part)
	}
	return size, n, err
}

// downloadTickets are backups about to be downloaded. A password can't go in a link, so it waits
// here, in memory, for ten minutes.
type downloadTickets struct {
	mu sync.Mutex
	m  map[string]downloadTicket
}

type downloadTicket struct {
	userID   int64
	password string
	until    time.Time
}

func (t *downloadTickets) add(userID int64, password string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]downloadTicket{}
	}
	for id, x := range t.m {
		if time.Now().After(x.until) {
			delete(t.m, id)
		}
	}
	id := store.NewID()
	t.m[id] = downloadTicket{userID, password, time.Now().Add(10 * time.Minute)}
	return id
}

func (t *downloadTickets) get(id string, userID int64) (downloadTicket, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x, ok := t.m[id]
	return x, ok && x.userID == userID && time.Now().Before(x.until)
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request, u *store.User) {
	t, ok := s.downloads.get(r.PathValue("id"), u.ID)
	if !ok {
		writeErr(w, http.StatusNotFound, "that download has expired: press Download again")
		return
	}
	s.backups.Add(1)
	defer s.backups.Add(-1)
	if why := s.backupBlocked(); why != "" {
		writeErr(w, http.StatusServiceUnavailable, why)
		return
	}
	kind := "application/zip"
	if t.password != "" {
		kind = "application/octet-stream"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="`+backupName(u, t.password)+`"`)
	if _, err := s.writeBackup(w, u, t.password); err != nil {
		Logf("making a backup to download: %v", err)
		panic(http.ErrAbortHandler) // cut the download off, so it can't pass for a whole one
	}
}

// ownBackup is the path of one of u's backups in the backup folder.
func (s *Server) ownBackup(w http.ResponseWriter, r *http.Request, u *store.User) string {
	name := r.PathValue("name")
	if !s.mayUseFolders(u) || !isBackupName(u, name) || s.backupFolder() == "" {
		writeErr(w, http.StatusNotFound, "backup not found")
		return ""
	}
	return filepath.Join(s.backupFolder(), name)
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request, u *store.User) {
	path := s.ownBackup(w, r, u)
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		writeErr(w, http.StatusInternalServerError, "couldn't delete the backup: "+err.Error())
		return
	}
	ok(w)
}

// --- bringing one back, and importing chats ---

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request, u *store.User) {
	path := s.ownBackup(w, r, u)
	if path == "" {
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "couldn't open the backup: "+err.Error())
		return
	}
	defer f.Close()
	s.importFrom(w, u, f, in.Password)
}

// handleImport takes a file as the request's body: a backup, or a chat saved as JSON or Markdown.
// A backup's password comes in a header, URL-encoded.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request, u *store.User) {
	dir := s.Opts.ScratchDir()
	_ = os.MkdirAll(dir, 0o755)
	f, err := os.CreateTemp(dir, "import-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't save the file: "+err.Error())
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := io.Copy(f, r.Body); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			writeErr(w, http.StatusRequestEntityTooLarge, "that file is too big to import")
			return
		}
		writeErr(w, http.StatusBadRequest, "couldn't read the file: "+err.Error())
		return
	}
	password, _ := url.QueryUnescape(r.Header.Get("X-Backup-Password"))
	s.importFrom(w, u, f, password)
}

// imported counts what became of one kind of thing.
type imported struct {
	Added  int `json:"added"`
	Kept   int `json:"kept"`   // here already, so left alone
	Failed int `json:"failed"` // couldn't be read or saved
}

func (n *imported) note(added bool, err error) {
	switch {
	case err != nil:
		n.Failed++
	case added:
		n.Added++
	default:
		n.Kept++
	}
}

type importResult struct {
	Chats      imported `json:"chats"`
	Projects   imported `json:"projects"`
	Assistants imported `json:"assistants"`
	Knowledge  imported `json:"knowledge"`
	Cards      imported `json:"cards"` // the ones they wrote
	Memories   imported `json:"memories"`
	Decks      imported `json:"decks"`
	ChatID     string   `json:"chatId,omitempty"` // when it was a single chat
}

func (s *Server) importFrom(w http.ResponseWriter, u *store.User, f *os.File, password string) {
	s.backups.Add(1)
	defer s.backups.Add(-1)
	if why := s.backupBlocked(); why != "" {
		writeErr(w, http.StatusServiceUnavailable, why)
		return
	}
	if !s.St.HasKeys(u.ID) {
		writeErr(w, http.StatusConflict, "sign in with your password once so CoffeeTalk can lock what it adds")
		return
	}
	res, err := s.importFile(u, f, password)
	if errors.Is(err, errBackupPassword) {
		writeErr(w, http.StatusLocked, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.syncChats(u.ID)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) importFile(u *store.User, f *os.File, password string) (*importResult, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	head := make([]byte, 8)
	n, _ := f.ReadAt(head, 0)
	switch head = head[:n]; {
	case string(head) == lockedMagic:
		o, err := newOpener(f, info.Size(), password)
		if err != nil {
			return nil, err
		}
		return s.importBackup(u, o, o.size)
	case bytes.HasPrefix(head, []byte("PK")):
		return s.importBackup(u, f, info.Size())
	}
	if info.Size() > maxImportEntry {
		return nil, errors.New("that file is too big to be a chat")
	}
	b, err := io.ReadAll(io.NewSectionReader(f, 0, info.Size()))
	if err != nil {
		return nil, err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	var sc *savedChat
	if t := bytes.TrimSpace(b); len(t) > 0 && t[0] == '{' {
		sc = &savedChat{}
		if json.Unmarshal(t, sc) != nil || sc.Chat == nil || sc.Messages == nil {
			sc = nil
		}
	} else {
		sc = chatFromMarkdown(string(b))
	}
	if sc == nil {
		return nil, errors.New("that isn't a CoffeeTalk backup, or a chat saved from CoffeeTalk as JSON or Markdown")
	}
	res := &importResult{}
	id, added, err := s.importChat(u, sc, nil, true)
	if err != nil {
		return nil, fmt.Errorf("couldn't add the chat: %w", err)
	}
	res.ChatID = id
	res.Chats.note(added, nil)
	return res, nil
}

func (s *Server) importBackup(u *store.User, r io.ReaderAt, size int64) (*importResult, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, errors.New("this backup is damaged or cut short")
	}
	read := func(f *zip.File, v any) error {
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		// Read to the end: that's when the zip checks the entry isn't damaged.
		b, err := io.ReadAll(io.LimitReader(rc, maxImportEntry+1))
		if err != nil {
			return err
		}
		if len(b) > maxImportEntry {
			return errors.New("too big")
		}
		return json.Unmarshal(b, v)
	}
	kinds := map[string][]*zip.File{}
	var info backupInfo
	for _, f := range z.File {
		if f.Name == backupInfoFile {
			if err := read(f, &info); err != nil {
				return nil, errors.New("this backup is damaged")
			}
		} else if kind, name, ok := strings.Cut(f.Name, "/"); ok && strings.HasSuffix(name, ".json") {
			kinds[kind] = append(kinds[kind], f)
		}
	}
	if info.App != config.AppName {
		return nil, errors.New("that zip file isn't a CoffeeTalk backup")
	}
	if info.Version > backupVersion {
		return nil, errNewerBackup
	}
	res := &importResult{}
	note := func(n *imported, f *zip.File, added bool, err error) {
		if err != nil {
			Logf("bringing back %s: %v", f.Name, err)
		}
		n.note(added, err)
	}
	// What chats point to comes first. Each thing's ID in the backup leads to its ID here.
	here := map[string]string{}
	for _, f := range kinds["projects"] {
		var p store.Project
		id, added, err := "", false, read(f, &p)
		if err == nil {
			p.Model = s.modelHere(p.Model)
			id, added, err = s.St.ImportProject(u.ID, &p)
		}
		if err == nil {
			here["projects/"+p.ID] = id
		}
		note(&res.Projects, f, added, err)
	}
	for _, f := range kinds["assistants"] {
		var a store.Assistant
		id, added, err := "", false, read(f, &a)
		if err == nil {
			a.Model = s.modelHere(a.Model)
			id, added, err = s.St.ImportAssistant(u.ID, &a)
		}
		if err == nil {
			here["assistants/"+a.ID] = id
		}
		note(&res.Assistants, f, added, err)
	}
	for _, f := range kinds["cards"] {
		var c store.Cards
		err := read(f, &c)
		added, kept := 0, 0
		if err == nil {
			added, kept, err = s.St.ImportCards(u.ID, &c)
		}
		if err != nil {
			note(&res.Cards, f, false, err)
			continue
		}
		res.Cards.Added += added
		res.Cards.Kept += kept
	}
	for _, f := range kinds["knowledge"] {
		var k store.KnowledgeBackup
		id, added, err := "", false, read(f, &k)
		if err == nil {
			k.EmbedModel = s.modelHere(k.EmbedModel)
			id, added, err = s.St.ImportKnowledge(u.ID, &k)
		}
		if err == nil {
			here["knowledge/"+k.ID] = id
		}
		note(&res.Knowledge, f, added, err)
	}
	for _, f := range kinds["flashcards"] {
		var d store.DeckBackup
		added, err := false, read(f, &d)
		if err == nil {
			d.KB = here["knowledge/"+d.KB]
			added, err = s.St.ImportDeck(u.ID, &d)
		}
		note(&res.Decks, f, added, err)
	}
	for _, f := range kinds["chats"] {
		var sc savedChat
		added, err := false, read(f, &sc)
		if err == nil && sc.Chat == nil {
			err = errors.New("no chat in it")
		}
		if err == nil {
			_, added, err = s.importChat(u, &sc, here, false)
		}
		note(&res.Chats, f, added, err)
	}
	for _, f := range kinds["memory"] {
		var list []store.Memory
		if err := read(f, &list); err != nil {
			note(&res.Memories, f, false, err)
			continue
		}
		for _, m := range list {
			if c, err := s.St.GetChat(u.ID, m.ChatID); err != nil || c.Access != store.IsOwner {
				m.ChatID = ""
			}
			added, err := s.St.AddMemory(u.ID, &m)
			note(&res.Memories, f, added, err)
		}
	}
	return res, nil
}

// modelHere is a model's ID if it's installed here, otherwise "" (the usual model).
func (s *Server) modelHere(id string) string {
	if id != "" {
		if _, err := s.St.GetModel(id); err != nil {
			return ""
		}
	}
	return id
}

// importChat adds a saved chat. here maps what it points to in a backup to what that is now; a
// chat on its own (alone) keeps only what this person has. A chat on its own that this person has,
// but with other messages, comes in as another chat, so an older version can be had back.
func (s *Server) importChat(u *store.User, sc *savedChat, here map[string]string, alone bool) (string, bool, error) {
	c := *sc.Chat
	msgs := importMessages(sc, u.ID)
	asCopy := false
	if alone {
		if have, err := s.St.GetChat(u.ID, c.ID); err == nil && have.Access == store.IsOwner {
			now, err := s.St.Messages(c.ID)
			if err != nil {
				return "", false, err
			}
			if sameMessages(now, msgs) {
				return c.ID, false, nil
			}
			asCopy = true
			c.Title = strings.TrimSpace(c.Title + " (imported)")
		}
		if p, err := s.St.GetProject(u.ID, c.ProjectID); err != nil || p.Locked {
			c.ProjectID = ""
		}
		if _, err := s.St.GetAssistant(u.ID, c.AssistantID); err != nil {
			c.AssistantID = ""
		}
	} else {
		c.ProjectID, c.AssistantID = here["projects/"+c.ProjectID], here["assistants/"+c.AssistantID]
	}
	c.Model = s.modelHere(c.Model)
	id, added, err := s.St.ImportChat(u.ID, &c, msgs, asCopy)
	if err != nil || !added {
		return id, added, err
	}
	kbs := []string{}
	for _, k := range sc.Knowledge {
		if !alone {
			k = here["knowledge/"+k]
		}
		if k != "" {
			kbs = append(kbs, k)
		}
	}
	if len(kbs) > 0 {
		if err := s.St.SetChatKnowledge(id, u.ID, kbs); err != nil {
			Logf("choosing an imported chat's knowledge bases: %v", err)
		}
	}
	return id, true, nil
}

func sameMessages(a, b []store.Message) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Role != b[i].Role || a[i].Content != b[i].Content {
			return false
		}
	}
	return true
}

// importMessages checks a saved chat's messages. The file may have been made or changed by
// something else, so only what a chat can hold is kept.
func importMessages(sc *savedChat, userID int64) []store.Message {
	by := sc.ExportedBy
	if by == 0 {
		by = sc.Chat.OwnerID
	}
	out := []store.Message{}
	for _, m := range sc.Messages {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		if m.UserID == by {
			m.UserID = userID
		} else {
			m.UserID = 0 // someone else, who may be nobody here
		}
		imgs := []string{}
		for _, img := range m.Images {
			if strings.HasPrefix(img, "data:image/") {
				imgs = append(imgs, img)
			}
		}
		m.Images = imgs
		files := []store.File{}
		for _, f := range m.Files {
			if len(f.Data) > 0 && len(f.Data) <= maxDocument && strings.HasSuffix(f.Name, ".docx") {
				files = append(files, store.File{Name: fileName(f.Name), Data: f.Data})
			}
		}
		m.Files = files
		if m.Role != "assistant" || m.Cut != store.CutLimit && m.Cut != store.CutFull {
			m.Cut = ""
		}
		m.CtxUsed, m.CtxSize = max(m.CtxUsed, 0), max(m.CtxSize, 0)
		for i := range m.Parts {
			// A tool that was still waiting or running when this was saved isn't any more.
			if t := m.Parts[i].Tool; t != nil && (t.Status == "asking" || t.Status == "running") {
				t.Status = "error"
			}
		}
		out = append(out, m)
	}
	return out
}

var markdownTurn = regexp.MustCompile(`^\*\*(.+)\*\* — (\d{4}-\d\d-\d\d \d\d:\d\d)$`)

// chatFromMarkdown reads a chat saved as Markdown (see handleExport), or returns nil. Markdown
// has no pictures, thinking or settings, so those don't come back.
func chatFromMarkdown(text string) *savedChat {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	title, ok := strings.CutPrefix(lines[0], "# ")
	if !ok {
		return nil
	}
	// The file has no ID. This one is always the same for the same file, so it's only added once.
	sc := &savedChat{Chat: &store.Chat{ID: fmt.Sprintf("markdown %x", sha256.Sum256([]byte(text))), Title: title, OwnerID: 1}, Messages: []store.Message{}}
	var body []string
	finish := func() {
		if n := len(sc.Messages); n > 0 {
			t := strings.TrimSpace(strings.Join(body, "\n"))
			t = strings.TrimSpace(strings.TrimSuffix(t, "---"))
			sc.Messages[n-1].Content = t
		}
		body = nil
	}
	for i, line := range lines[1:] {
		m := markdownTurn.FindStringSubmatch(line)
		// A turn starts the file, or comes after the line that ends the one before.
		if m != nil && (len(sc.Messages) == 0 || i >= 2 && lines[i] == "" && lines[i-1] == "---") {
			finish()
			at, _ := time.ParseInLocation("2006-01-02 15:04", m[2], time.Local)
			msg := store.Message{UserID: 1, Role: "user", CreatedAt: at.Unix()}
			if m[1] == "Assistant" || strings.HasPrefix(m[1], "Assistant (") && strings.HasSuffix(m[1], ")") {
				msg.Role, msg.UserID = "assistant", 0
				msg.Model = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(m[1], "Assistant"), " ("), ")")
			}
			sc.Messages = append(sc.Messages, msg)
			continue
		}
		body = append(body, line)
	}
	finish()
	if len(sc.Messages) == 0 {
		return nil
	}
	sc.Chat.CreatedAt = sc.Messages[0].CreatedAt
	sc.Chat.UpdatedAt = sc.Messages[len(sc.Messages)-1].CreatedAt
	return sc
}
