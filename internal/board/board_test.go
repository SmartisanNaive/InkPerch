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

func TestBuildQuotas(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 26, 16, 0, 0, 0, loc)
	raw := []rawQuota{
		{
			Provider:     "api",
			Name:         "坏掉的接口",
			Error:        "sk-secret-token-should-not-leak-1234567890",
			LastServedAt: now.Add(-time.Minute),
		},
		{
			Provider:     "jiji-api",
			Name:         "Jiji API",
			Balance:      "$12.34",
			LastServedAt: now.Add(-5 * time.Minute),
		},
		{
			Provider:     "codex",
			Name:         "ChatGPT",
			Plan:         "plus",
			Last:         true,
			LastServedAt: now.Add(-10 * time.Minute),
			Windows: []rawQuotaWindow{
				{Name: "5 hours", Remaining: 0.4, ResetsAt: "2026-12-26T19:50:43+08:00"},
				{Name: "7 days", Remaining: 83.6, ResetsAt: "2027-01-02T14:50:43+08:00"},
			},
		},
	}
	got := BuildQuotas(raw, now)
	if len(got) != 2 {
		t.Fatalf("got %d quotas want 2: %#v", len(got), got)
	}
	if got[0].Name != "ChatGPT" || !got[0].Last || got[0].Plan != "plus" {
		t.Fatalf("unexpected first quota: %#v", got[0])
	}
	if len(got[0].Windows) != 2 || got[0].Windows[0].Label != "5h" || got[0].Windows[0].Remaining != 0 || got[0].Windows[0].Reset != "19:50" {
		t.Fatalf("unexpected window 0: %#v", got[0].Windows)
	}
	if got[0].Windows[1].Label != "7d" || got[0].Windows[1].Remaining != 84 || got[0].Windows[1].Reset != "01-02 14:50" {
		t.Fatalf("unexpected window 1: %#v", got[0].Windows[1])
	}
	if got[1].Name != "Jiji API" || got[1].Balance != "$12.34" {
		t.Fatalf("unexpected second quota: %#v", got[1])
	}
}

func TestSessionEndAndDeadProcessFiltered(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	livePID := 4242
	deadPID := 9999
	procs := map[int]ProcInfo{
		livePID: {PPID: 1, Start: "Sat Dec 26 17:00:00 2026", IsAgent: true},
	}

	if err := Collect(dir, strings.NewReader(`{"session_id":"live-1","hook_event_name":"UserPromptSubmit","prompt":"修复蓝牙扫描\n换行测试"}`), now); err != nil {
		t.Fatal(err)
	}
	// Stamp livePID directly onto the saved event file.
	pLive := filepath.Join(dir, Key("live-1"))
	var ev Event
	b, _ := os.ReadFile(pLive)
	_ = json.Unmarshal(b, &ev)
	ev.PID = livePID
	ev.ProcStart = "Sat Dec 26 17:00:00 2026"
	_ = Save(pLive, ev)

	// Dead PID event should be filtered out.
	if err := Save(filepath.Join(dir, Key("dead-1")), Event{State: "done", PID: deadPID, ProcStart: "Sat Dec 26 16:00:00 2026", At: now}); err != nil {
		t.Fatal(err)
	}

	// SessionEnd after done should mark Ended=true and hide the session.
	if err := Collect(dir, strings.NewReader(`{"session_id":"ended-1","hook_event_name":"Stop"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := Collect(dir, strings.NewReader(`{"session_id":"ended-1","hook_event_name":"SessionEnd"}`), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	sessions := []Session{
		{Agent: "claude", ID: "live-1", Cwd: ".", Title: "fallback title", Last: now},
		{Agent: "claude", ID: "dead-1", Cwd: ".", Last: now},
		{Agent: "claude", ID: "ended-1", Cwd: ".", Last: now},
		{Agent: "claude", ID: "stale-unknown", Cwd: ".", Title: "旧会话", Last: now.Add(-3 * time.Hour)},
	}
	snap, _ := BuildWithProcs(sessions, dir, nil, procs)
	if len(snap.Rows) != 1 || snap.Rows[0].Summary != "修复蓝牙扫描 换行测试" {
		t.Fatalf("unexpected rows: %#v", snap.Rows)
	}
}

func TestAntigravityHooksAndSessions(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	id := "ec33ebf9-0cba-4100-8142-c61503f6c587"
	events := []struct {
		payload string
		want    string
	}{
		{`{"conversationId":"` + id + `","hookEventName":"SessionStart"}`, "done"},
		{`{"conversationId":"` + id + `","hookEventName":"PreInvocation","lastUserInput":"整理 README 配图"}`, "run"},
		{`{"conversationId":"` + id + `","hookEventName":"PreToolUse","toolCall":{"name":"ask_question"},"lastUserInput":"整理 README 配图"}`, "reply"},
		{`{"conversationId":"` + id + `","hookEventName":"PostToolUse","toolCall":{"name":"ask_question"}}`, "run"},
		{`{"conversationId":"` + id + `","hookEventName":"Stop","terminationReason":"ERROR","error":"rate_limit"}`, "fail"},
		{`{"conversationId":"` + id + `","hookEventName":"Stop","terminationReason":"NO_TOOL_CALL"}`, "done"},
	}
	for i, ev := range events {
		isAgy, err := CollectHook(dir, strings.NewReader(ev.payload), now.Add(time.Duration(i)*time.Millisecond))
		if err != nil || !isAgy {
			t.Fatalf("step %d: isAgy=%v err=%v", i, isAgy, err)
		}
		b, err := os.ReadFile(filepath.Join(dir, Key(id)))
		if err != nil {
			t.Fatal(err)
		}
		var got Event
		_ = json.Unmarshal(b, &got)
		if got.State != ev.want {
			t.Fatalf("step %d: state=%s want=%s", i, got.State, ev.want)
		}
	}

	sessions := []Session{
		{Agent: "agy", ID: id, Cwd: ".", Last: now},
		{Agent: "antigravity", ID: "ide-1", Cwd: "", Title: "IDE 任务", Last: now},
	}
	snap, _ := Build(sessions, dir, nil)
	if len(snap.Rows) != 2 {
		t.Fatalf("got %d rows want 2: %#v", len(snap.Rows), snap.Rows)
	}
	if snap.Rows[0].Summary != "整理 README 配图" && snap.Rows[1].Summary != "整理 README 配图" {
		t.Fatalf("missing prompt summary in %#v", snap.Rows)
	}
	foundIDE := false
	for _, r := range snap.Rows {
		if r.Project == "Antigravity" && r.Summary == "IDE 任务" {
			foundIDE = true
		}
	}
	if !foundIDE {
		t.Fatalf("missing Antigravity IDE fallback in %#v", snap.Rows)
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
