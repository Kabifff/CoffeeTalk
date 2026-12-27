// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/mcp"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func everyDay(at string) map[string]any {
	return map[string]any{"kind": "weekly", "days": []int{0, 1, 2, 3, 4, 5, 6}, "time": at}
}

// taskSetup is a signed-in admin with a model, and a way to make a task that is due late ago.
func taskSetup(t *testing.T) (*harness, *client, func(in map[string]any, late time.Duration) taskView) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	return h, c, func(in map[string]any, late time.Duration) taskView {
		t.Helper()
		if in["schedule"] == nil {
			in["schedule"] = everyDay("07:00")
		}
		var v taskView
		if code := c.do("POST", "/api/tasks", in, &v); code != 200 {
			t.Fatalf("making a task: %d %+v", code, v)
		}
		if v.NextAt <= time.Now().Unix() {
			t.Fatalf("next run isn't ahead: %+v", v)
		}
		if _, err := h.st.DB.Exec(`UPDATE scheduled_tasks SET next_at=? WHERE id=?`, time.Now().Add(-late).Unix(), v.ID); err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func (c *client) task(id string) taskView {
	c.h.t.Helper()
	var list []taskView
	c.do("GET", "/api/tasks", nil, &list)
	for _, v := range list {
		if v.ID == id {
			return v
		}
	}
	c.h.t.Fatalf("no task %s in %+v", id, list)
	return taskView{}
}

func (c *client) taskChats(id string) []store.Chat {
	var all, out []store.Chat
	c.do("GET", "/api/chats", nil, &all)
	for _, x := range all {
		if x.TaskID == id {
			out = append(out, x)
		}
	}
	return out
}

func TestScheduledTaskRuns(t *testing.T) {
	h, c, add := taskSetup(t)
	v := add(map[string]any{"name": "Morning news", "prompt": "show your instructions"}, time.Minute)

	// What it's for isn't readable in the database.
	var name, prompt string
	h.st.DB.QueryRow(`SELECT name,prompt FROM scheduled_tasks`).Scan(&name, &prompt)
	if strings.Contains(name+prompt, "news") || strings.Contains(name+prompt, "instructions") {
		t.Fatalf("saved unencrypted: %q %q", name, prompt)
	}

	h.srv.runDueTasks(time.Now())
	got := c.task(v.ID)
	if got.LastState != store.TaskDone || got.LastChat == "" || got.NextAt <= time.Now().Unix() || !got.Enabled || got.Running {
		t.Fatalf("after a run: %+v", got)
	}
	chats := c.taskChats(v.ID)
	if len(chats) != 1 || !chats[0].Unread || !strings.HasPrefix(chats[0].Title, "Morning news · ") {
		t.Fatalf("chats: %+v", chats)
	}
	var d struct {
		Messages []store.Message `json:"messages"`
	}
	c.do("GET", "/api/chats/"+got.LastChat, nil, &d)
	if len(d.Messages) != 2 || !strings.Contains(d.Messages[1].Content, "scheduled task that runs by itself. It is now "+time.Now().Format("Monday")) {
		t.Fatalf("messages: %+v", d.Messages)
	}
	if c.taskChats(v.ID)[0].Unread {
		t.Fatal("still unread after opening it")
	}
	// Not due again until tomorrow.
	h.srv.runDueTasks(time.Now())
	if n := len(c.taskChats(v.ID)); n != 1 {
		t.Fatalf("%d chats after a second look", n)
	}
	// Deleting the task leaves its chats.
	if code := c.do("DELETE", "/api/tasks/"+v.ID, nil, nil); code != 200 {
		t.Fatal(code)
	}
	if code := c.do("GET", "/api/chats/"+got.LastChat, nil, nil); code != 200 {
		t.Fatalf("its chat is gone: %d", code)
	}
}

func TestScheduledTaskMissed(t *testing.T) {
	h, c, add := taskSetup(t)
	late := add(map[string]any{"prompt": "hello"}, 50*time.Hour)
	skip := add(map[string]any{"prompt": "hello", "catchUp": false}, 50*time.Hour)
	h.srv.runDueTasks(time.Now())
	if v := c.task(late.ID); v.LastState != store.TaskDone || len(c.taskChats(late.ID)) != 1 {
		t.Fatalf("should run once, late: %+v", v)
	}
	if v := c.task(skip.ID); v.LastState != store.TaskMissed || len(c.taskChats(skip.ID)) != 0 || v.NextAt <= time.Now().Unix() {
		t.Fatalf("should wait for its next time: %+v", v)
	}
}

func TestScheduledTaskOnce(t *testing.T) {
	h, c, add := taskSetup(t)
	tomorrow := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	v := add(map[string]any{"prompt": "hello", "schedule": map[string]any{"kind": "once", "date": tomorrow, "time": "09:00"}}, time.Minute)
	h.st.DB.Exec(`UPDATE scheduled_tasks SET schedule='{"kind":"once","date":"2026-01-01","time":"09:00"}'`)
	h.srv.runDueTasks(time.Now())
	got := c.task(v.ID)
	if got.LastState != store.TaskDone || got.Enabled || got.NextAt != 0 {
		t.Fatalf("after its only run: %+v", got)
	}
	if code := c.do("PATCH", "/api/tasks/"+v.ID, map[string]any{"enabled": true}, nil); code != 400 {
		t.Fatalf("turned on for a time that has passed: %d", code)
	}
}

// A conversation that's going on, or keys that aren't open, put a task off without losing it.
func TestScheduledTaskWaits(t *testing.T) {
	h, c, add := taskSetup(t)
	v := add(map[string]any{"prompt": "hello"}, time.Minute)
	h.srv.lastChat.Store(time.Now().Unix())
	h.srv.runDueTasks(time.Now())
	if n := len(c.taskChats(v.ID)); n != 0 {
		t.Fatal("ran in the middle of a conversation")
	}
	h.srv.replying.Add(1)
	h.srv.runDueTasks(time.Now().Add(time.Hour))
	h.srv.replying.Add(-1)
	if n := len(c.taskChats(v.ID)); n != 0 {
		t.Fatal("ran while a reply was being written")
	}
	h.srv.runDueTasks(time.Now().Add(taskPatience))
	if n := len(c.taskChats(v.ID)); n != 1 {
		t.Fatalf("waited too long: %d", n)
	}

	// Someone whose account is turned off gets nothing. After a restart nobody's keys are open until a
	// device has been in touch.
	h.st.DB.Exec(`UPDATE scheduled_tasks SET next_at=1`)
	h.st.DB.Exec(`UPDATE users SET disabled=1`)
	h.srv.lastChat.Store(0)
	if due, _ := h.st.DueTasks(time.Now().Unix()); len(due) != 0 {
		t.Fatalf("due for a disabled account: %+v", due)
	}
	again, err := store.Open(h.srv.Opts.DataDir + "/kp.db")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	h.st.DB.Exec(`UPDATE users SET disabled=0`)
	old := h.srv.St
	h.srv.St = again
	h.srv.runDueTasks(time.Now())
	due, _ := again.DueTasks(time.Now().Unix())
	h.srv.St = old
	if len(due) != 1 || !due[0].Locked || due[0].Prompt != "" {
		t.Fatalf("locked task: %+v", due)
	}
	h.srv.runDueTasks(time.Now())
	if n := len(c.taskChats(v.ID)); n != 2 {
		t.Fatalf("didn't run once its keys were open: %d", n)
	}
}

func TestScheduledTaskKeepsNewest(t *testing.T) {
	h, c, add := taskSetup(t)
	v := add(map[string]any{"prompt": "hello", "keep": 2}, time.Minute)
	var ids []string
	run := func() {
		h.st.DB.Exec(`UPDATE scheduled_tasks SET next_at=1`)
		h.srv.runDueTasks(time.Now())
		ids = append(ids, c.task(v.ID).LastChat)
	}
	run()
	run()
	c.do("PATCH", "/api/chats/"+ids[0], map[string]any{"pinned": true}, nil)
	run()
	run()
	have := map[string]bool{}
	for _, x := range c.taskChats(v.ID) {
		have[x.ID] = true
	}
	if len(have) != 3 || !have[ids[0]] || have[ids[1]] || !have[ids[2]] || !have[ids[3]] {
		t.Fatalf("kept %v of %v", have, ids)
	}
}

// Nobody is there to allow a tool: one that asks isn't offered, so the run doesn't hang.
func TestScheduledTaskTools(t *testing.T) {
	h, c, add := taskSetup(t)
	self, _ := os.Executable()
	cfg := mcp.Config{Name: "Clock", Transport: "stdio", Command: self, Env: map[string]string{"KP_FAKE_MCP": "1"}, Enabled: true}
	v := add(map[string]any{"prompt": "what time is it"}, time.Minute)
	for _, auto := range []bool{false, true} {
		cfg.AutoApprove = auto
		if _, err := h.srv.MCP.SaveConfigs([]mcp.Config{cfg}); err != nil {
			t.Fatal(err)
		}
		h.st.DB.Exec(`UPDATE scheduled_tasks SET next_at=1`)
		h.srv.runDueTasks(time.Now())
		msgs, _ := h.st.Messages(c.task(v.ID).LastChat)
		if len(msgs) != 2 {
			t.Fatalf("messages: %+v", msgs)
		}
		if used := strings.Contains(msgs[1].Content, "9:41 AM"); used != auto {
			t.Fatalf("runs without asking: %v, used: %v, answer %q", auto, used, msgs[1].Content)
		}
	}
}

func TestScheduledTaskFails(t *testing.T) {
	h, c, add := taskSetup(t)
	v := add(map[string]any{"prompt": "hello"}, time.Minute)
	h.st.DB.Exec(`DELETE FROM models`)
	h.srv.runDueTasks(time.Now())
	if got := c.task(v.ID); got.LastState != store.TaskFailed || !strings.Contains(got.LastError, "no model") || got.LastChat != "" || got.NextAt <= time.Now().Unix() {
		t.Fatalf("after a failed run: %+v", got)
	}
	if n := len(c.taskChats(v.ID)); n != 0 {
		t.Fatalf("left %d empty chats", n)
	}
}

func TestScheduledTaskAPI(t *testing.T) {
	h, c, add := taskSetup(t)
	v := add(map[string]any{"prompt": "hello there, tell me something nice about coffee"}, time.Minute)
	if v.Name != "hello there, tell me something nice about" {
		t.Fatalf("name: %q", v.Name)
	}
	for _, bad := range []map[string]any{
		{"prompt": " ", "schedule": everyDay("07:00")},
		{"prompt": "hi"},
		{"prompt": "hi", "schedule": everyDay("7 am")},
		{"prompt": "hi", "schedule": everyDay("07:00"), "model": "nope"},
		{"prompt": "hi", "schedule": everyDay("07:00"), "projectId": "nope"},
		{"prompt": "hi", "schedule": everyDay("07:00"), "keep": -1},
		{"prompt": "hi", "schedule": map[string]any{"kind": "once", "date": "2020-01-01", "time": "07:00"}},
	} {
		if code := c.do("POST", "/api/tasks", bad, nil); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
	// Someone else can't see or touch it.
	c.do("POST", "/api/admin/users", map[string]any{"username": "kari", "password": "kari-likes-coffee"}, nil)
	k := h.client()
	k.do("POST", "/api/login", map[string]string{"username": "kari", "password": "kari-likes-coffee"}, nil)
	var theirs []taskView
	if k.do("GET", "/api/tasks", nil, &theirs); len(theirs) != 0 {
		t.Fatalf("kari sees %+v", theirs)
	}
	for _, try := range [][2]string{{"PATCH", ""}, {"DELETE", ""}, {"POST", "/run"}} {
		if code := k.do(try[0], "/api/tasks/"+v.ID+try[1], map[string]any{"name": "mine"}, nil); code != 404 {
			t.Errorf("%s%s by someone else: %d", try[0], try[1], code)
		}
	}
	// Run now, from the page.
	next := c.task(v.ID).NextAt
	if code := c.do("POST", "/api/tasks/"+v.ID+"/run", nil, nil); code != 202 {
		t.Fatalf("run now: %d", code)
	}
	for i := 0; c.task(v.ID).LastState == "" || c.task(v.ID).Running; i++ {
		if i > 200 {
			t.Fatal("never finished")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := c.task(v.ID); got.LastState != store.TaskDone || got.NextAt != next {
		t.Fatalf("after running it now: %+v", got)
	}
	// Turned off, it isn't due.
	c.do("PATCH", "/api/tasks/"+v.ID, map[string]any{"enabled": false}, nil)
	if due, _ := h.st.DueTasks(time.Now().AddDate(1, 0, 0).Unix()); len(due) != 0 {
		t.Fatalf("due while off: %+v", due)
	}
	h.srv.StopReplies()
	if code := c.do("POST", "/api/tasks/"+v.ID+"/run", nil, nil); code != 409 {
		t.Fatalf("started while closing: %d", code)
	}
}
