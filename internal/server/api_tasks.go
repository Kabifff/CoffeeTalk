// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Kabifff/CoffeeTalk/internal/schedule"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Scheduled tasks: prompts that run by themselves, like the weather and news every morning at 7.
// They run on this computer, one at a time, while CoffeeTalk is running (in the tray is enough).
// Each run is a new chat. Nobody is there to allow a tool, so only tools that don't ask are used.
//
// A task needs its owner's keys (vault.go), which are open once any of their devices has been in
// touch since CoffeeTalk started; the Windows app's hidden window does that by itself.

const (
	taskCheck = 10 * time.Second // how often to look for tasks whose time has come
	// taskLate is how long after its time a task still counts as on time.
	taskLate = 15 * time.Minute
	// A task waits this long for a conversation that's going on, since it may need another model.
	taskPatience = 10 * time.Minute
	taskQuiet    = 2 * time.Minute
	// taskLimit ends a run that never finishes, so it can't hold up the others for good.
	taskLimit     = time.Hour
	maxTaskPrompt = 20000 // characters
	maxTaskKeep   = 1000
)

// unattendedPrompt is added for a scheduled task. {{now}} becomes the date and time.
const unattendedPrompt = "This is a scheduled task that runs by itself. It is now {{now}}. Nobody is here to answer questions, so don't ask any or offer to do more: do the task and write the finished result. If something couldn't be looked up, say so instead of guessing."

type taskRunner struct {
	turn sync.Mutex // one run at a time

	mu      sync.Mutex
	running map[string]bool // by task ID; includes runs waiting their turn
	closed  bool
	stop    chan struct{}
}

func (r *taskRunner) begin(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.running[id] {
		return false
	}
	if r.running == nil {
		r.running = map[string]bool{}
	}
	r.running[id] = true
	return true
}

func (r *taskRunner) end(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, id)
}

func (r *taskRunner) isRunning(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[id]
}

func (r *taskRunner) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// close stops new runs from starting (CoffeeTalk is closing).
func (r *taskRunner) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		r.closed = true
		close(r.stop)
	}
}

// RunTasks runs everyone's scheduled tasks as they come due, until CoffeeTalk closes.
func (s *Server) RunTasks() {
	if s.Opts.Mobile {
		return // Android stops CoffeeTalk in the background, so times couldn't be kept
	}
	t := time.NewTicker(taskCheck)
	defer t.Stop()
	for {
		select {
		case <-s.tasks.stop:
			return
		case <-t.C:
			s.runDueTasks(time.Now())
		}
	}
}

// runDueTasks runs the tasks whose time has come by at, or leaves them for the next look when it
// isn't a good moment.
func (s *Server) runDueTasks(at time.Time) {
	due, err := s.St.DueTasks(at.Unix())
	if err != nil {
		Logf("looking for scheduled tasks: %v", err)
		return
	}
	for i := range due {
		t := &due[i]
		late := at.Sub(time.Unix(t.NextAt, 0))
		next := unixOrZero(t.Schedule.Next(at))
		if late > taskLate && !t.CatchUp {
			if moved, err := s.St.MoveTaskOn(t, next); err != nil {
				Logf("scheduled task: %v", err)
			} else if moved {
				_ = s.St.TaskRan(t.ID, store.TaskMissed, "", t.LastChat)
				s.syncTasks(t.OwnerID)
			}
			continue
		}
		if t.Locked || !s.St.HasKeys(t.OwnerID) {
			continue // until its owner's device has been in touch
		}
		if s.taskMustWait(late) {
			return
		}
		if !s.tasks.begin(t.ID) {
			continue
		}
		// Missed times add up to one run, however many there were.
		moved, err := s.St.MoveTaskOn(t, next)
		if err != nil {
			Logf("scheduled task: %v", err)
		}
		if !moved {
			s.tasks.end(t.ID)
			continue
		}
		s.runTask(t)
	}
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// taskMustWait reports whether a task that is late by late should let something else finish first.
func (s *Server) taskMustWait(late time.Duration) bool {
	if s.mover.Busy() || s.backups.Load() > 0 || s.replying.Load() > 0 {
		return true
	}
	return late < taskPatience && time.Since(time.Unix(s.lastChat.Load(), 0)) < taskQuiet
}

// runTask does one run of a task that tasks.begin was called for, and tells its owner how it went.
func (s *Server) runTask(t *store.Task) {
	defer s.syncTasks(t.OwnerID)
	defer s.tasks.end(t.ID)
	s.syncTasks(t.OwnerID)
	s.tasks.turn.Lock()
	defer s.tasks.turn.Unlock()
	if s.tasks.isClosed() {
		return
	}
	chatID, answer, err := s.taskAnswer(t)
	state, text := store.TaskDone, answer
	if err != nil {
		Logf("a scheduled task didn't work: %v", err)
		state, text = store.TaskFailed, err.Error()
	}
	problem := ""
	if err != nil {
		problem = text
	}
	if err := s.St.TaskRan(t.ID, state, problem, chatID); err != nil {
		Logf("scheduled task: %v", err)
	}
	if chatID != "" {
		s.St.SetChatUnread(t.OwnerID, chatID, true)
		s.dropOldResults(t)
		s.syncChats(t.OwnerID)
	}
	s.hub.send([]int64{t.OwnerID}, syncEvent{Type: "task", ChatID: chatID, Kind: state, Title: t.Name, Text: clip(text, 300)})
}

// taskAnswer asks the task's prompt in a new chat. The chat's ID is empty when there's nothing in
// it worth keeping.
func (s *Server) taskAnswer(t *store.Task) (chatID, answer string, err error) {
	defer func() {
		if p := recover(); p != nil {
			Logf("a scheduled task crashed: %v", p)
			err = errors.New("something went wrong inside CoffeeTalk")
		}
	}()
	u, err := s.St.UserByID(t.OwnerID)
	if err != nil {
		return "", "", err
	}
	model, project := t.Model, ""
	if t.ProjectID != "" {
		if p, err := s.St.GetProject(u.ID, t.ProjectID); err == nil { // it may have been deleted since
			project = p.ID
			if model == "" {
				model = p.Model
			}
		}
	}
	mod := s.resolveModel(model, true)
	if mod == nil {
		return "", "", errors.New("there's no model yet: download one on the Models page")
	}
	c, err := s.St.CreateChat(u.ID, taskChatTitle(t, time.Now()), mod.ID, "", "", "{}")
	if err != nil {
		return "", "", err
	}
	kept := false
	defer func() {
		if !kept {
			readers := s.readers(c.ID)
			_ = s.St.DeleteChat(u.ID, c.ID)
			s.syncChat(c.ID, "", true, readers)
		}
	}()
	if err := s.St.SetChatTask(u.ID, c.ID, t.ID); err != nil {
		return "", "", err
	}
	if project != "" {
		if err := s.St.SetChatProject(u.ID, c.ID, project); err != nil {
			return "", "", err
		}
	}
	if c, err = s.St.GetChat(u.ID, c.ID); err != nil {
		kept = true // nothing to take back
		return "", "", err
	}
	um := &store.Message{ChatID: c.ID, UserID: u.ID, Author: u.DisplayName, Role: "user", Content: t.Prompt}
	if err := s.St.AddMessage(um); err != nil {
		return "", "", err
	}
	s.syncChat(c.ID, "", false, nil)
	s.replying.Add(1)
	s.learn.interrupt()
	// The prompt isn't read for things to remember: every run would bring back what was deleted.
	defer func() { s.replying.Add(-1); s.learn.schedule(s.learnNow) }()
	tooLong := time.AfterFunc(taskLimit, func() { s.jobs.stop(c.ID) })
	defer tooLong.Stop()
	am, err := s.replyTo(context.Background(), c, mod, replyOpts{Unattended: true, Tools: t.Tools, User: u}, func(event) {})
	if am == nil {
		if err == nil {
			err = errors.New("the model wrote nothing")
		}
		return "", "", err
	}
	kept = true
	return c.ID, am.Content, err
}

// taskChatTitle names a run's chat: the task's name and the day, or the time too for tasks that run
// several times a day.
func taskChatTitle(t *store.Task, at time.Time) string {
	layout := "Jan 2"
	if t.Schedule.Kind == schedule.Hourly {
		layout = "Jan 2, 3:04 PM"
	}
	return t.Name + " · " + at.Format(layout)
}

// dropOldResults deletes a task's results beyond the number its owner chose to keep.
func (s *Server) dropOldResults(t *store.Task) {
	cur, err := s.St.GetTask(t.OwnerID, t.ID) // changed or deleted during the run?
	if err != nil || cur.Keep <= 0 {
		return
	}
	old, err := s.St.OldTaskChats(t.OwnerID, t.ID, cur.Keep)
	if err != nil {
		Logf("old results of a scheduled task: %v", err)
		return
	}
	for _, id := range old {
		if s.jobs.running(id) {
			continue
		}
		readers := s.readers(id)
		if s.St.DeleteChat(t.OwnerID, id) == nil {
			s.syncChat(id, "", true, readers)
		}
	}
}

// addUnattended tells the model that it's doing a scheduled task.
func addUnattended(msgs []map[string]any, at time.Time) []map[string]any {
	text := strings.ReplaceAll(unattendedPrompt, "{{now}}", at.Format("Monday, January 2, 2006, 3:04 PM"))
	if len(msgs) > 0 && msgs[0]["role"] == "system" {
		msgs[0]["content"] = fmt.Sprint(msgs[0]["content"]) + "\n\n" + text
		return msgs
	}
	return append([]map[string]any{{"role": "system", "content": text}}, msgs...)
}

// --- the API ---

// syncTasks tells a person's devices that their scheduled tasks changed.
func (s *Server) syncTasks(userID int64) {
	s.hub.send([]int64{userID}, syncEvent{Type: "tasks"})
}

type taskView struct {
	store.Task
	Running bool `json:"running"`
}

func (s *Server) taskView(t *store.Task) taskView {
	return taskView{Task: *t, Running: s.tasks.isRunning(t.ID)}
}

func taskErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "that scheduled task isn't there anymore")
	case errors.Is(err, store.ErrTaskLocked):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

// tasksOn refuses scheduled tasks where CoffeeTalk itself runs on a phone.
func (s *Server) tasksOn(h userHandler) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if s.Opts.Mobile {
			writeErr(w, http.StatusNotFound, "scheduled tasks need CoffeeTalk on a computer")
			return
		}
		h(w, r, u)
	})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListTasks(u.ID)
	if err != nil {
		taskErr(w, err)
		return
	}
	out := make([]taskView, 0, len(list))
	for i := range list {
		out = append(out, s.taskView(&list[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

// taskInput is what can be set; what's left out stays as it is.
type taskInput struct {
	Name      *string            `json:"name"`
	Prompt    *string            `json:"prompt"`
	Schedule  *schedule.Schedule `json:"schedule"`
	Model     *string            `json:"model"`
	ProjectID *string            `json:"projectId"`
	Tools     *bool              `json:"tools"`
	CatchUp   *bool              `json:"catchUp"`
	Keep      *int               `json:"keep"`
	Enabled   *bool              `json:"enabled"`
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

// apply puts the input in t and works out when it runs next. Its errors are for the person.
func (s *Server) applyTask(t *store.Task, in taskInput, now time.Time) error {
	set(&t.Name, in.Name)
	set(&t.Prompt, in.Prompt)
	set(&t.Schedule, in.Schedule)
	set(&t.Model, in.Model)
	set(&t.ProjectID, in.ProjectID)
	set(&t.Tools, in.Tools)
	set(&t.CatchUp, in.CatchUp)
	set(&t.Keep, in.Keep)
	set(&t.Enabled, in.Enabled)
	t.Prompt = strings.TrimSpace(t.Prompt)
	if t.Prompt == "" {
		return errors.New("write what the task should do")
	}
	if utf8.RuneCountInString(t.Prompt) > maxTaskPrompt {
		return errors.New("that's too long for a scheduled task")
	}
	t.Name = clip(strings.Join(strings.Fields(t.Name), " "), 80)
	if t.Name == "" {
		t.Name = titleFrom([]store.Message{{Role: "user", Content: t.Prompt}})
	}
	if t.Keep < 0 || t.Keep > maxTaskKeep {
		return errors.New("that isn't a number of results to keep")
	}
	if in.Model != nil && t.Model != "" {
		if _, err := s.St.GetModel(t.Model); err != nil {
			return errors.New("that model isn't installed anymore: pick another one")
		}
	}
	if in.ProjectID != nil && t.ProjectID != "" {
		if _, err := s.St.GetProject(t.OwnerID, t.ProjectID); err != nil {
			return errors.New("that project isn't there anymore: pick another one")
		}
	}
	if err := t.Schedule.Check(); err != nil {
		return err
	}
	t.NextAt = 0
	if t.Enabled {
		if t.NextAt = unixOrZero(t.Schedule.Next(now)); t.NextAt == 0 {
			return errors.New("that time has already passed: choose a later one")
		}
	}
	return nil
}

func (s *Server) handleSaveTask(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in taskInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	t := &store.Task{OwnerID: u.ID, Tools: true, CatchUp: true, Enabled: true}
	if id := r.PathValue("id"); id != "" {
		old, err := s.St.GetTask(u.ID, id)
		if err == nil && old.Locked {
			err = store.ErrTaskLocked
		}
		if err != nil {
			taskErr(w, err)
			return
		}
		t = old
	}
	if err := s.applyTask(t, in, time.Now()); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.St.SaveTask(u.ID, t); err != nil {
		taskErr(w, err)
		return
	}
	s.syncTasks(u.ID)
	writeJSON(w, http.StatusOK, s.taskView(t))
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.St.DeleteTask(u.ID, r.PathValue("id")); err != nil {
		taskErr(w, err)
		return
	}
	s.syncTasks(u.ID)
	s.syncChats(u.ID)
	ok(w)
}

// handleRunTask runs a task now, without changing when it runs next.
func (s *Server) handleRunTask(w http.ResponseWriter, r *http.Request, u *store.User) {
	t, err := s.St.GetTask(u.ID, r.PathValue("id"))
	if err == nil && t.Locked {
		err = store.ErrTaskLocked
	}
	if err != nil {
		taskErr(w, err)
		return
	}
	if why := s.backupBlocked(); why != "" {
		writeErr(w, http.StatusServiceUnavailable, why)
		return
	}
	if !s.tasks.begin(t.ID) {
		writeErr(w, http.StatusConflict, "it's already running")
		return
	}
	go s.runTask(t)
	writeJSON(w, http.StatusAccepted, s.taskView(t))
}
