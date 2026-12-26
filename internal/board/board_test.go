package board

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStateLifecycle(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	id := "12345678-1234-1234-1234-123456789abc"
	events := []struct{ name, want string }{{"UserPromptSubmit", "run"}, {"PermissionRequest", "auth"}, {"PreToolUse", "run"}, {"Notification", "reply"}, {"Stop", "done"}, {"PostToolUseFailure", "run"}, {"StopFailure", "fail"}, {"Stop", "done"}}
	for i, e := range events {
		payload := map[string]any{"session_id": id, "hook_event_name": e.name, "tool_name": "Bash"}
		if e.name == "Notification" {
			payload["notification_type"] = "elicitation_dialog"
		}
		b, _ := json.Marshal(payload)
		if err := Collect(dir, strings.NewReader(string(b)), now.Add(time.Duration(i)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(filepath.Join(dir, Key(id)))
		var v Event
		_ = json.Unmarshal(data, &v)
		if v.State != e.want {
			t.Errorf("%s = %s want %s", e.name, v.State, e.want)
		}
	}
}
func TestConcurrentHooksKeepNewest(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	results := make(chan error, 32)
	start := make(chan struct{})
	for i := 0; i < 32; i++ {
		go func() {
			<-start
			results <- Collect(dir, strings.NewReader(`{"session_id":"same","hook_event_name":"PreToolUse","tool_name":"Read"}`), now.Add(time.Duration(i)*time.Millisecond))
		}()
	}
	close(start)
	for range 32 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, Key("same")))
	if err != nil {
		t.Fatal(err)
	}
	var got Event
	if json.Unmarshal(data, &got) != nil || !got.At.Equal(now.Add(31*time.Millisecond)) {
		t.Fatal("stale hook won", got)
	}
}

func TestStableShortIDOnReorder(t *testing.T) {
	dir := t.TempDir()
	a := Session{ID: "4163", Agent: "claude", Cwd: "a"}
	b := Session{ID: "8864", Agent: "claude", Cwd: "b"}
	first, _ := Build([]Session{a, b}, dir, nil)
	next, _ := Build([]Session{b, a}, dir, nil)
	if first.Rows[0] != next.Rows[0] || first.Rows[1] != next.Rows[1] || first.Rows[0].ID == first.Rows[1].ID {
		t.Fatal("short ID changed with Magpie order")
	}
}

func TestSubagentDoesNotChangeMainSession(t *testing.T) {
	dir := t.TempDir()
	in := `{"session_id":"a","hook_event_name":"Stop","agent_id":"child"}`
	if err := Collect(dir, strings.NewReader(in), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, Key("a"))); !os.IsNotExist(err) {
		t.Fatal("子任务不应结束主会话")
	}
}
func TestBuildPrivacyAndPriority(t *testing.T) {
	dir := t.TempDir()
	at := time.Now()
	sessions := []Session{{Agent: "claude", ID: "a", Cwd: "/private/Users/test/project", Last: at}, {Agent: "claude", ID: "b", Cwd: "/private/Users/test/other", Last: at.Add(time.Second)}, {Agent: "other", ID: "c", Cwd: "/private"}}
	if err := Save(filepath.Join(dir, Key("a")), Event{State: "auth", At: at}); err != nil {
		t.Fatal(err)
	}
	snap, _ := Build(sessions, dir, map[string]string{Key(sessions[0].Cwd): "别名"})
	if len(snap.Rows) != 2 || snap.Rows[0].State != "auth" || snap.Rows[0].Project != "别名" {
		t.Fatalf("快照: %#v", snap)
	}
	b, _ := json.Marshal(snap)
	s := string(b)
	for _, forbidden := range []string{"/private/Users", `"project"`, `"cwd"`, "12345678"} {
		if strings.Contains(s, forbidden) {
			t.Errorf("泄露 %q: %s", forbidden, s)
		}
	}
}
func TestCleanOnlyExpiredEvents(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	for _, name := range []string{Key("expired"), Key("fresh"), Key("other"), "notes"} {
		path := filepath.Join(dir, name)
		var data any = Event{State: "done", At: old}
		if name == Key("fresh") {
			data = Event{State: "auth", At: time.Now()}
		}
		if name == Key("other") {
			data = "unrelated"
		}
		if err := Save(path, data); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	CleanEvents(dir)
	for _, name := range []string{Key("expired"), Key("fresh"), Key("other"), "notes"} {
		_, err := os.Stat(filepath.Join(dir, name))
		if os.IsNotExist(err) != (name == Key("expired")) {
			t.Fatal(name, err)
		}
	}
}

func TestHooksPreserveUserSettings(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "settings.json")
	original := `{"permissions":{"allow":["Bash(ls *)"]},"hooks":{"Stop":[{"matcher":"*","hooks":[{"type":"command","command":"my-own-hook"}]}]}}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(home, "inkperch hook")
	if err := m.Configure(true); err != nil {
		t.Fatal(err)
	}
	if !m.Enabled() {
		t.Fatal("未安装")
	}
	if err := m.Configure(false); err != nil {
		t.Fatal(err)
	}
	if m.Enabled() {
		t.Fatal("未移除")
	}
	b, _ := os.ReadFile(path)
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "my-own-hook") || !strings.Contains(string(b), "Bash(ls *)") {
		t.Fatal("覆盖用户配置")
	}
	for _, name := range []string{"UserPromptSubmit", "PreToolUse"} {
		if len(groups(v, name)) != 0 {
			t.Errorf("遗留 %s", name)
		}
	}
}
