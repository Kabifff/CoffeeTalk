// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Kabifff/CoffeeTalk/internal/schedule"
)

// Scheduled tasks are prompts that run by themselves at set times. Each run's answer is a chat of
// its own. A task's name and prompt are encrypted with its owner's key, like a project's, so a task
// can only run once its owner's keys are open. When it runs isn't encrypted.

// How a task's last run went.
const (
	TaskDone   = "done"
	TaskFailed = "failed"
	TaskMissed = "missed" // CoffeeTalk wasn't running then, and the task doesn't catch up
)

// Task is a scheduled task.
type Task struct {
	ID        string            `json:"id"`
	OwnerID   int64             `json:"-"`
	Name      string            `json:"name"`
	Prompt    string            `json:"prompt"`
	Schedule  schedule.Schedule `json:"schedule"`
	Model     string            `json:"model"`     // "" for the model new chats use
	ProjectID string            `json:"projectId"` // where its chats go, or ""
	Tools     bool              `json:"tools"`     // may use the tools that don't ask first
	CatchUp   bool              `json:"catchUp"`   // run late when CoffeeTalk wasn't running at the time
	Keep      int               `json:"keep"`      // how many results to keep; 0 for all of them
	Enabled   bool              `json:"enabled"`
	NextAt    int64             `json:"nextAt"` // 0 when it won't run by itself again
	LastAt    int64             `json:"lastAt"`
	LastState string            `json:"lastState"`
	LastError string            `json:"lastError"`
	LastChat  string            `json:"lastChat"`
	CreatedAt int64             `json:"createdAt"`
	Locked    bool              `json:"locked,omitempty"` // its owner's keys aren't open
}

// ErrTaskLocked means a task can't be opened or changed until its owner signs in.
var ErrTaskLocked = errors.New("this task is locked: sign in with your password once so CoffeeTalk can open it")

// MaxTasks is how many scheduled tasks one person can have.
const MaxTasks = 50

func (s *Store) taskKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return derive(uk.account, nil, "kaffeprat tasks")
	}
	return nil
}

const taskCols = `id,owner_id,name,prompt,schedule,model,project_id,tools,catch_up,keep,enabled,next_at,last_at,last_state,last_error,last_chat,created_at`

func (s *Store) scanTask(r interface{ Scan(...any) error }) (*Task, error) {
	var t Task
	var when string
	err := r.Scan(&t.ID, &t.OwnerID, &t.Name, &t.Prompt, &when, &t.Model, &t.ProjectID, &t.Tools, &t.CatchUp, &t.Keep, &t.Enabled,
		&t.NextAt, &t.LastAt, &t.LastState, &t.LastError, &t.LastChat, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(when), &t.Schedule)
	key := s.taskKey(t.OwnerID)
	name, ok1 := decryptText(key, t.Name, t.ID+"/name")
	prompt, ok2 := decryptText(key, t.Prompt, t.ID+"/prompt")
	if !ok1 || !ok2 {
		name, prompt, t.Locked = "🔒", "", true
	}
	t.Name, t.Prompt = name, prompt
	return &t, nil
}

func (s *Store) tasks(where string, args ...any) ([]Task, error) {
	rows, err := s.DB.Query(`SELECT `+taskCols+` FROM scheduled_tasks WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := s.scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// ListTasks returns a person's scheduled tasks, oldest first.
func (s *Store) ListTasks(userID int64) ([]Task, error) {
	return s.tasks(`owner_id=? ORDER BY created_at, rowid`, userID)
}

// DueTasks returns everyone's tasks whose time has come, longest waiting first.
func (s *Store) DueTasks(at int64) ([]Task, error) {
	return s.tasks(`enabled=1 AND next_at>0 AND next_at<=? AND owner_id IN (SELECT id FROM users WHERE disabled=0) ORDER BY next_at, rowid`, at)
}

// GetTask returns one of a person's tasks.
func (s *Store) GetTask(userID int64, id string) (*Task, error) {
	return s.scanTask(s.DB.QueryRow(`SELECT `+taskCols+` FROM scheduled_tasks WHERE id=? AND owner_id=?`, id, userID))
}

// SaveTask creates (no ID) or updates a task, except how its runs went. Its owner's keys must be open.
func (s *Store) SaveTask(userID int64, t *Task) error {
	key := s.taskKey(userID)
	if key == nil {
		return ErrTaskLocked
	}
	when, _ := json.Marshal(t.Schedule)
	if t.ID == "" {
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM scheduled_tasks WHERE owner_id=?`, userID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxTasks {
			return errors.New("that's as many scheduled tasks as one person can have: delete one first")
		}
		id := NewID()
		created := now()
		_, err := s.DB.Exec(`INSERT INTO scheduled_tasks(id,owner_id,name,prompt,schedule,model,project_id,tools,catch_up,keep,enabled,next_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, userID, encryptText(key, t.Name, id+"/name"), encryptText(key, t.Prompt, id+"/prompt"), string(when),
			t.Model, t.ProjectID, t.Tools, t.CatchUp, t.Keep, t.Enabled, t.NextAt, created)
		if err == nil {
			t.ID, t.OwnerID, t.CreatedAt = id, userID, created
		}
		return err
	}
	res, err := s.DB.Exec(`UPDATE scheduled_tasks SET name=?,prompt=?,schedule=?,model=?,project_id=?,tools=?,catch_up=?,keep=?,enabled=?,next_at=? WHERE id=? AND owner_id=?`,
		encryptText(key, t.Name, t.ID+"/name"), encryptText(key, t.Prompt, t.ID+"/prompt"), string(when),
		t.Model, t.ProjectID, t.Tools, t.CatchUp, t.Keep, t.Enabled, t.NextAt, t.ID, userID)
	return changed(res, err)
}

// MoveTaskOn says when a task runs next (0: never again), before a run starts, so a run that
// CoffeeTalk doesn't survive isn't started over and over. It changes nothing, and reports false,
// when the task was changed since it was read.
func (s *Store) MoveTaskOn(t *Task, next int64) (bool, error) {
	res, err := s.DB.Exec(`UPDATE scheduled_tasks SET next_at=?,enabled=? WHERE id=? AND next_at=? AND enabled=1`, next, next > 0, t.ID, t.NextAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// TaskRan notes how a run went.
func (s *Store) TaskRan(id, state, problem, chatID string) error {
	_, err := s.DB.Exec(`UPDATE scheduled_tasks SET last_at=?,last_state=?,last_error=?,last_chat=? WHERE id=?`, now(), state, problem, chatID, id)
	return err
}

// DeleteTask removes a task. The chats it made stay, as ordinary chats.
func (s *Store) DeleteTask(userID int64, id string) error {
	if err := changed(s.DB.Exec(`DELETE FROM scheduled_tasks WHERE id=? AND owner_id=?`, id, userID)); err != nil {
		return err
	}
	_, err := s.DB.Exec(`UPDATE chats SET task_id='' WHERE task_id=? AND owner_id=?`, id, userID)
	return err
}

func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetChatTask marks a chat as one a task made.
func (s *Store) SetChatTask(ownerID int64, chatID, taskID string) error {
	return changed(s.DB.Exec(`UPDATE chats SET task_id=? WHERE id=? AND owner_id=?`, taskID, chatID, ownerID))
}

// SetChatUnread marks a chat its owner hasn't opened since a task wrote it, or (false) has. It
// reports whether that changed anything.
func (s *Store) SetChatUnread(ownerID int64, chatID string, unread bool) bool {
	return changed(s.DB.Exec(`UPDATE chats SET unread=? WHERE id=? AND owner_id=? AND unread<>?`, unread, chatID, ownerID, unread)) == nil
}

// OldTaskChats lists a task's results beyond the newest keep. Ones its owner did something with
// (pinned, shared, or wrote more in) don't count and are never listed.
func (s *Store) OldTaskChats(ownerID int64, taskID string, keep int) ([]string, error) {
	rows, err := s.DB.Query(`SELECT id FROM chats c WHERE owner_id=? AND task_id=? AND pinned=0
  AND NOT EXISTS(SELECT 1 FROM chat_shares cs WHERE cs.chat_id=c.id)
  AND (SELECT COUNT(*) FROM messages m WHERE m.chat_id=c.id AND m.role='user')<=1
  ORDER BY created_at DESC, rowid DESC LIMIT -1 OFFSET ?`, ownerID, taskID, keep)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
