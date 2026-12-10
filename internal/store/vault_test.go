package store

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func vaultStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kp.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, path
}

func mustUser(t *testing.T, st *Store, name string) *User {
	t.Helper()
	u, err := st.CreateUser(name, "", "hash", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUpKeys(u.ID, name+"-password"); err != nil {
		t.Fatal(err)
	}
	return u
}

// rawContains reports whether any stored chat title or message holds the text as plain text.
func rawContains(t *testing.T, st *Store, text string) bool {
	t.Helper()
	var n int
	if err := st.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM chats WHERE title LIKE '%'||?||'%' OR system_prompt LIKE '%'||?||'%')
 + (SELECT COUNT(*) FROM messages WHERE content LIKE '%'||?||'%' OR reasoning LIKE '%'||?||'%' OR images LIKE '%'||?||'%')`,
		text, text, text, text, text).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestChatsAreEncryptedAtRest(t *testing.T) {
	st, path := vaultStore(t)
	ann := mustUser(t, st, "ann")
	if err := st.UnlockWithPassword(ann.ID, "ann-password"); err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateChat(ann.ID, "Secret plans", "m", "", "Be secretive", "{}")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddMessage(&Message{ChatID: c.ID, UserID: ann.ID, Role: "user", Content: "the treasure is under the oak", Images: []string{"data:image/png;base64,AAAA"}}); err != nil {
		t.Fatal(err)
	}
	am := &Message{ChatID: c.ID, Role: "assistant", Content: "noted"}
	if err := st.AddMessage(am); err != nil {
		t.Fatal(err)
	}
	am.Content, am.Reasoning = "noted, the oak", "thinking about oaks"
	if err := st.UpdateMessage(am); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Secret plans", "Be secretive", "treasure", "the oak", "image/png"} { // "the oak": encrypted text has no spaces, so it can't turn up there by chance
		if rawContains(t, st, s) {
			t.Errorf("%q is stored as plain text", s)
		}
	}
	got, err := st.GetChat(ann.ID, c.ID)
	if err != nil || got.Title != "Secret plans" || got.SystemPrompt != "Be secretive" || got.Locked {
		t.Fatalf("chat = %+v, %v", got, err)
	}
	msgs, _ := st.Messages(c.ID)
	if len(msgs) != 2 || msgs[0].Content != "the treasure is under the oak" || len(msgs[0].Images) != 1 || msgs[1].Reasoning != "thinking about oaks" {
		t.Fatalf("messages = %+v", msgs)
	}
	if hits, _ := st.Search(ann.ID, "TREASURE"); len(hits) != 1 {
		t.Errorf("search found %d, want 1", len(hits))
	}

	// After a restart nothing can be opened until Ann signs in again: first with a device token.
	tok := "kps_device-token-for-ann"
	if err := st.CreateSession("h1", ann.ID, "phone", 3600e9); err != nil {
		t.Fatal(err)
	}
	st.UnlockWithSession(ann.ID, "h1", tok) // gives the device its copy
	st.Close()
	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	locked, _ := st2.GetChat(ann.ID, c.ID)
	if !locked.Locked || locked.Title != LockedTitle {
		t.Fatalf("after restart chat = %+v, want locked", locked)
	}
	if err := st2.AddMessage(&Message{ChatID: c.ID, Role: "user", Content: "x"}); err != ErrLocked {
		t.Fatalf("writing to a locked chat: %v, want ErrLocked", err)
	}
	st2.UnlockWithSession(ann.ID, "h1", "kps_wrong")
	if st2.HasKeys(ann.ID) {
		t.Fatal("a wrong token opened the keys")
	}
	st2.UnlockWithSession(ann.ID, "h1", tok)
	if got, _ := st2.GetChat(ann.ID, c.ID); got.Title != "Secret plans" {
		t.Fatalf("after the device signed in, title = %q", got.Title)
	}
}

func TestOldChatsGetEncryptedAndSharingHandsOutKeys(t *testing.T) {
	st, path := vaultStore(t)
	// Chats saved before encryption (or before the owner first signs in with it).
	ann, err := st.CreateUser("ann", "", "hash", false, "")
	if err != nil {
		t.Fatal(err)
	}
	bob := mustUser(t, st, "bob")
	c, _ := st.CreateChat(ann.ID, "Old chat", "m", "", "", "{}")
	_ = st.AddMessage(&Message{ChatID: c.ID, Role: "user", Content: "from before"})
	a := &Assistant{Name: "Helper", Instructions: "private instructions"}
	if err := st.SaveAssistant(ann.ID, a); err != nil {
		t.Fatal(err)
	}
	if !rawContains(t, st, "from before") {
		t.Fatal("test setup: expected plain text before the first sign-in")
	}
	if err := st.UnlockWithPassword(ann.ID, "ann-password"); err != nil {
		t.Fatal(err)
	}
	if rawContains(t, st, "from before") || rawContains(t, st, "Old chat") {
		t.Fatal("old chat still plain text after the owner signed in")
	}
	var instr string
	_ = st.DB.QueryRow(`SELECT instructions FROM assistants WHERE id=?`, a.ID).Scan(&instr)
	if !strings.HasPrefix(instr, encPrefix) {
		t.Fatalf("assistant instructions stored as %q", instr)
	}
	if got, _ := st.GetAssistant(ann.ID, a.ID); got.Instructions != "private instructions" {
		t.Fatalf("assistant instructions read back as %q", got.Instructions)
	}

	// Share with Bob, restart, and only Bob signs in: he can read it, Ann's other things stay locked.
	if err := st.SetChatShares(c.ID, ann.ID, []Share{{UserID: bob.ID}}); err != nil {
		t.Fatal(err)
	}
	c2, _ := st.CreateChat(ann.ID, "Not shared", "m", "", "", "{}")
	st.Close()
	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if err := st2.UnlockWithPassword(bob.ID, "bob-password"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st2.GetChat(bob.ID, c.ID); got.Title != "Old chat" {
		t.Fatalf("Bob sees title %q", got.Title)
	}
	if msgs, _ := st2.Messages(c.ID); msgs[0].Content != "from before" {
		t.Fatalf("Bob sees %q", msgs[0].Content)
	}
	if got, _ := st2.GetChat(ann.ID, c2.ID); !got.Locked {
		t.Fatal("Ann's unshared chat opened without Ann")
	}

	// Taking the share back takes Bob's key away.
	if err := st2.SetChatShares(c.ID, ann.ID, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = st2.DB.QueryRow(`SELECT COUNT(*) FROM chat_keys WHERE chat_id=? AND user_id=?`, c.ID, bob.ID).Scan(&n)
	if n != 0 {
		t.Fatal("Bob still holds the key after the share was removed")
	}
}

func TestPasswordChangeAndReset(t *testing.T) {
	st, path := vaultStore(t)
	ann := mustUser(t, st, "ann")
	bob := mustUser(t, st, "bob")
	_ = st.UnlockWithPassword(ann.ID, "ann-password")
	shared, _ := st.CreateChat(ann.ID, "Shared", "m", "", "", "{}")
	mine, _ := st.CreateChat(ann.ID, "Mine", "m", "", "", "{}")
	_ = st.SetChatShares(shared.ID, ann.ID, []Share{{UserID: bob.ID}})

	if err := st.ChangePassword(ann.ID, "hash2", "ann-new-password"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UnlockWithPassword(ann.ID, "ann-password"); err == nil {
		t.Fatal("the old password still opens the keys")
	}
	if err := st.UnlockWithPassword(ann.ID, "ann-new-password"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetChat(ann.ID, mine.ID); got.Title != "Mine" {
		t.Fatalf("after a password change: %q", got.Title)
	}

	// A reset while Ann's keys aren't open: what only she could open is gone, the shared chat
	// comes back to her once Bob signs in.
	st.Close()
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	removed, err := st.ResetPassword(ann.ID, "hash3", "ann-reset-password")
	if err != nil || removed != 1 {
		t.Fatalf("reset removed %d, %v; want 1", removed, err)
	}
	if _, err := st.GetChat(ann.ID, mine.ID); err != ErrNotFound {
		t.Fatalf("unrecoverable chat still there: %v", err)
	}
	_ = st.UnlockWithPassword(ann.ID, "ann-reset-password")
	if got, _ := st.GetChat(ann.ID, shared.ID); !got.Locked {
		t.Fatal("shared chat opened before Bob signed in")
	}
	_ = st.UnlockWithPassword(bob.ID, "bob-password")
	if got, _ := st.GetChat(ann.ID, shared.ID); got.Title != "Shared" {
		t.Fatalf("shared chat after Bob signed in: %q", got.Title)
	}
	// The key Bob handed back is Ann's own again after a restart.
	st.keys = keyring{}
	_ = st.UnlockWithPassword(ann.ID, "ann-reset-password")
	if got, _ := st.GetChat(ann.ID, shared.ID); got.Title != "Shared" {
		t.Fatalf("Ann alone after restart: %q", got.Title)
	}
}

// Two first sign-ins at once (phone and computer) must end up with one set of keys.
func TestFirstSignInsAtOnceMakeOneSetOfKeys(t *testing.T) {
	st, path := vaultStore(t)
	u, err := st.CreateUser("cat", "", "hash", false, "")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = st.UnlockWithPassword(u.ID, "cat-password") }()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := st.CreateChat(u.ID, "Kept", "m", "", "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UnlockWithPassword(u.ID, "cat-password"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetChat(u.ID, c.ID); got.Title != "Kept" {
		t.Fatalf("after a restart: %q", got.Title)
	}
}

// Editing an assistant while its owner's keys are closed keeps its instructions.
func TestLockedAssistantKeepsItsInstructions(t *testing.T) {
	st, path := vaultStore(t)
	ann := mustUser(t, st, "ann")
	_ = st.UnlockWithPassword(ann.ID, "ann-password")
	a := &Assistant{Name: "Coach", Instructions: "Be a roasting coach", Params: "{}"}
	if err := st.SaveAssistant(ann.ID, a); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.GetAssistant(ann.ID, a.ID)
	if err != nil || !got.Locked || got.Instructions != "" {
		t.Fatalf("closed keys: %+v %v", got, err)
	}
	got.Name = "Roast coach"
	if err := st.SaveAssistant(ann.ID, got); err != nil {
		t.Fatal(err)
	}
	_ = st.UnlockWithPassword(ann.ID, "ann-password")
	got, _ = st.GetAssistant(ann.ID, a.ID)
	if got.Name != "Roast coach" || got.Instructions != "Be a roasting coach" || got.Locked {
		t.Fatalf("after editing while locked: %+v", got)
	}
}

// Searching reads message text only, and still finds encrypted messages.
func TestSearchFindsEncryptedMessages(t *testing.T) {
	st, _ := vaultStore(t)
	ann := mustUser(t, st, "ann")
	_ = st.UnlockWithPassword(ann.ID, "ann-password")
	c, _ := st.CreateChat(ann.ID, "Weekend", "m", "", "", "{}")
	_ = st.AddMessage(&Message{ChatID: c.ID, UserID: ann.ID, Role: "user", Content: "Where is the Cathedral of Saint Paul?", Images: []string{"data:image/png;base64,AAAA"}})
	hits, err := st.Search(ann.ID, "cathedral")
	if err != nil || len(hits) != 1 || !strings.Contains(hits[0].Snippet, "Cathedral") {
		t.Fatalf("search: %+v %v", hits, err)
	}
}
