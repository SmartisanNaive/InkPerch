package board

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Only Row, Quota, and Snapshot cross the radio boundary.
type Row struct {
	ID      string `json:"i"`
	Project string `json:"p"`
	State   string `json:"s"`
	Time    string `json:"t"`
	Updated int64  `json:"u"`
	Branch  string `json:"b,omitempty"`
	Summary string `json:"m,omitempty"`
}
type QuotaWindow struct {
	Label     string `json:"l"`
	Remaining int    `json:"r"`
	Reset     string `json:"t,omitempty"`
}
type Quota struct {
	Name    string        `json:"n"`
	Plan    string        `json:"p,omitempty"`
	Balance string        `json:"b,omitempty"`
	Last    bool          `json:"c,omitempty"`
	Windows []QuotaWindow `json:"w,omitempty"`
}
type Snapshot struct {
	OK     bool    `json:"ok"`
	At     string  `json:"at"`
	Rows   []Row   `json:"rows"`
	Quotas []Quota `json:"quotas,omitempty"`
}

func (r Row) Pending() bool { return r.State == "auth" || r.State == "reply" }
func rank(r Row) int {
	switch {
	case r.Pending():
		return 0
	case r.State == "fail":
		return 1
	case r.State == "run":
		return 2
	}
	return 3
}
func (s Snapshot) Count() int {
	n := 0
	for _, r := range s.Rows {
		if r.Pending() {
			n++
		}
	}
	return n
}

type Session struct {
	Agent, ID, Cwd, Title string
	Last                  time.Time
}

func (s Session) IsSupported() bool {
	return s.ID != "" && (s.Agent == "claude" || s.Agent == "agy" || s.Agent == "antigravity")
}

func magpieBinary() string {
	if path := os.Getenv("INKPERCH_MAGPIE"); path != "" {
		return path
	}
	if _, err := os.Stat("/Applications/Magpie.app/Contents/MacOS/magpie"); err == nil {
		return "/Applications/Magpie.app/Contents/MacOS/magpie"
	}
	return "magpie"
}

func Magpie(ctx context.Context) ([]Session, error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, magpieBinary(), "sessions", "--limit", "100", "--json").Output()
	if err != nil {
		return nil, err
	}
	var sessions []Session
	if err := json.Unmarshal(data, &sessions); err != nil {
		return nil, err
	}
	if sessions == nil {
		return nil, errors.New("Magpie 未返回会话数组")
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	recent := sessions[:0]
	for _, session := range sessions {
		if session.Last.IsZero() || !session.Last.Before(cutoff) {
			recent = append(recent, session)
		}
	}
	return recent, nil
}

type rawQuotaWindow struct {
	Name      string  `json:"name"`
	Remaining float64 `json:"remaining"`
	ResetsAt  string  `json:"resetsAt"`
}

type rawQuota struct {
	Provider     string           `json:"provider"`
	Name         string           `json:"name"`
	Plan         string           `json:"plan"`
	Balance      string           `json:"balance"`
	Error        string           `json:"error"`
	Last         bool             `json:"last"`
	LastServedAt time.Time        `json:"lastServedAt"`
	Windows      []rawQuotaWindow `json:"windows"`
}

func cleanText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" || secret.MatchString(s) {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		count++
		if count >= maxRunes {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

var windowLabels = map[string]string{
	"5 hours":  "5h",
	"5 hour":   "5h",
	"7 days":   "7d",
	"7 day":    "7d",
	"1 day":    "1d",
	"24 hours": "1d",
	"30 days":  "30d",
	"monthly":  "月",
}

func formatWindowLabel(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	if short, ok := windowLabels[key]; ok {
		return short
	}
	return cleanText(name, 8)
}

func formatResetTime(raw string, now time.Time) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return ""
		}
	}
	local := t.In(now.Location())
	y1, m1, d1 := now.Date()
	y2, m2, d2 := local.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return local.Format("15:04")
	}
	return local.Format("01-02 15:04")
}

// BuildQuotas normalizes Magpie quota entries into a compact, privacy-safe list.
func BuildQuotas(raw []rawQuota, now time.Time) []Quota {
	type ranked struct {
		q      Quota
		served time.Time
		idx    int
	}
	var items []ranked
	for i, item := range raw {
		name := cleanText(item.Name, 20)
		if name == "" {
			name = cleanText(item.Provider, 20)
		}
		if name == "" {
			continue
		}
		q := Quota{
			Name:    name,
			Plan:    cleanText(item.Plan, 12),
			Balance: cleanText(item.Balance, 16),
			Last:    item.Last,
		}
		for _, w := range item.Windows {
			lbl := formatWindowLabel(w.Name)
			if lbl == "" {
				continue
			}
			rem := int(math.Round(w.Remaining))
			if rem < 0 {
				rem = 0
			} else if rem > 100 {
				rem = 100
			}
			q.Windows = append(q.Windows, QuotaWindow{
				Label:     lbl,
				Remaining: rem,
				Reset:     formatResetTime(w.ResetsAt, now),
			})
			if len(q.Windows) >= 4 {
				break
			}
		}
		if len(q.Windows) == 0 && q.Balance == "" {
			continue
		}
		items = append(items, ranked{q: q, served: item.LastServedAt, idx: i})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].q.Last != items[j].q.Last {
			return items[i].q.Last
		}
		if !items[i].served.Equal(items[j].served) {
			return items[i].served.After(items[j].served)
		}
		return items[i].idx < items[j].idx
	})
	if len(items) > 8 {
		items = items[:8]
	}
	out := make([]Quota, len(items))
	for i, item := range items {
		out[i] = item.q
	}
	return out
}

func MagpieQuotas(ctx context.Context) ([]Quota, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, magpieBinary(), "quota", "--json").Output()
	if err != nil {
		return nil, err
	}
	var raw []rawQuota
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	return BuildQuotas(raw, time.Now()), nil
}
func Key(id string) string { sum := sha256.Sum256([]byte(id)); return hex.EncodeToString(sum[:]) }

var label = regexp.MustCompile(`^[\pL\pN ._()-]+$`)
var secret = regexp.MustCompile(`(?i)(sk-|gh[pousr]_|github_pat_|AKIA|xox[baprs]-|[A-Za-z0-9]{28})`)

func Label(s string) string {
	s = strings.TrimSpace(s)
	if !label.MatchString(s) || secret.MatchString(s) || s == "." || s == ".." {
		return ""
	}
	r := []rune(s)
	return string(r[:min(len(r), 20)])
}

type gitInfo struct {
	Repo, Branch string
}

func resolveGit(cwd string, cache map[string]gitInfo) gitInfo {
	if cwd == "" {
		return gitInfo{}
	}
	if info, ok := cache[cwd]; ok {
		return info
	}
	var info gitInfo
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", cwd, "rev-parse", "--path-format=absolute", "--git-common-dir", "--abbrev-ref", "HEAD").Output()
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) >= 2 {
			common := strings.TrimSpace(lines[0])
			if common != "" {
				info.Repo = Label(filepath.Base(filepath.Dir(common)))
			}
			br := cleanText(lines[1], 24)
			if br != "" && br != "HEAD" {
				info.Branch = br
			}
		}
	}
	cache[cwd] = info
	return info
}

func cleanSummary(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	return cleanText(s, maxRunes)
}

var failureLabels = map[string]string{
	"rate_limit":            "触发限流",
	"authentication_failed": "认证失败",
	"billing_error":         "余额不足",
	"server_error":          "服务异常",
}

func Build(sessions []Session, dir string, aliases map[string]string) (Snapshot, map[string]string) {
	return BuildWithProcs(sessions, dir, aliases, nil)
}

func BuildWithProcs(sessions []Session, dir string, aliases map[string]string, procs map[int]ProcInfo) (Snapshot, map[string]string) {
	snap := Snapshot{OK: true, Rows: []Row{}}
	projects := map[string]string{}
	gitCache := map[string]gitInfo{}
	hasLiveAgent := false
	for _, p := range procs {
		if p.IsAgent {
			hasLiveAgent = true
			break
		}
	}
	// Magpie changes list order as sessions run. Assign colliding prefixes
	// deterministically so that selection never switches to a different task.
	ordered := append([]Session(nil), sessions...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	seen := map[string]bool{}
	now := time.Now()
	cutoff := now.Add(-24 * time.Hour)
	for _, s := range ordered {
		if !s.IsSupported() || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		key := Key(s.ID)
		var event Event
		hasEvent := false
		if b, e := os.ReadFile(filepath.Join(dir, key)); e == nil && json.Unmarshal(b, &event) == nil && event.At.After(cutoff) {
			hasEvent = true
		}
		if hasEvent && event.Ended {
			continue
		}
		if hasEvent && procs != nil && event.PID > 0 {
			p, alive := procs[event.PID]
			if !alive || (event.ProcStart != "" && p.Start != event.ProcStart) {
				continue
			}
		}

		state := "unknown"
		at := s.Last
		if hasEvent {
			switch event.State {
			case "auth", "reply", "run", "fail", "done", "unknown":
				state = event.State
				at = event.At
			}
		}
		if state == "unknown" && procs != nil {
			if !hasLiveAgent || (!s.Last.IsZero() && now.Sub(s.Last) > 2*time.Hour) {
				continue
			}
		}

		id := key[:6]
		for n := 7; ; n++ {
			if _, ok := projects[id]; !ok {
				break
			}
			id = key[:n]
		}
		git := resolveGit(s.Cwd, gitCache)
		project := Key(s.Cwd)
		if s.Cwd == "" {
			project = key
		}
		projects[id] = project
		name := git.Repo
		if name == "" {
			name = Label(filepath.Base(s.Cwd))
		}
		if name == "" {
			switch s.Agent {
			case "antigravity":
				name = "Antigravity"
			case "agy":
				name = "Antigravity CLI"
			}
		}
		if a := Label(aliases[project]); a != "" {
			name = a
		}
		summary := ""
		if state == "fail" && event.Error != "" {
			if mapped, ok := failureLabels[event.Error]; ok {
				summary = mapped
			} else {
				summary = cleanSummary(event.Error, 24)
			}
		}
		if summary == "" {
			summary = cleanSummary(event.Prompt, 28)
		}
		if summary == "" {
			summary = cleanSummary(s.Title, 28)
		}
		if summary == "" && (state == "auth" || state == "reply") && event.Tool != "" {
			summary = "确认 " + Label(event.Tool)
		}
		r := Row{
			ID:      id,
			Project: name,
			State:   state,
			Branch:  git.Branch,
			Summary: summary,
		}
		if !at.IsZero() {
			r.Time = at.Local().Format("15:04")
			r.Updated = at.Unix()
		}
		snap.Rows = append(snap.Rows, r)
	}
	sort.Slice(snap.Rows, func(i, j int) bool {
		a, b := snap.Rows[i], snap.Rows[j]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		if a.Updated != b.Updated {
			return a.Updated > b.Updated
		}
		return a.ID < b.ID
	})
	return snap, projects
}

type Event struct {
	State, Tool, Prompt, Error string
	PID                        int
	ProcStart                  string
	Ended                      bool
	At                         time.Time
}
type agyToolCall struct {
	Name string `json:"name"`
}

type input struct {
	ID     string `json:"session_id"`
	Name   string `json:"hook_event_name"`
	Tool   string `json:"tool_name"`
	Agent  string `json:"agent_id"`
	Notice string `json:"notification_type"`
	Prompt string `json:"prompt"`
	Error  string `json:"error"`

	ConversationID    string       `json:"conversationId"`
	HookEventName     string       `json:"hookEventName"`
	LastUserInput     string       `json:"lastUserInput"`
	ToolCall          *agyToolCall `json:"toolCall"`
	TerminationReason string       `json:"terminationReason"`
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func Collect(dir string, in io.Reader, at time.Time) error {
	_, err := CollectHook(dir, in, at)
	return err
}

func CollectHook(dir string, in io.Reader, at time.Time) (bool, error) {
	var h input
	if err := json.NewDecoder(io.LimitReader(in, 8<<20)).Decode(&h); err != nil {
		return false, err
	}
	isAgy := h.HookEventName != "" || h.ConversationID != ""
	id := firstNonEmpty(h.ID, h.ConversationID)
	if id == "" || h.Agent != "" {
		return isAgy, nil
	}
	e := Event{At: at, State: "run"}
	if isAgy {
		switch h.HookEventName {
		case "SessionStart":
			e.State = "done"
		case "PreInvocation", "PostInvocation":
		case "PreToolUse":
			if h.ToolCall != nil {
				e.Tool = cleanText(h.ToolCall.Name, 20)
				if h.ToolCall.Name == "ask_question" {
					e.State = "reply"
				}
			}
		case "PostToolUse":
			if h.ToolCall != nil {
				e.Tool = cleanText(h.ToolCall.Name, 20)
			}
		case "Stop":
			if h.TerminationReason == "ERROR" || h.Error != "" {
				e.State = "fail"
				e.Error = cleanText(firstNonEmpty(h.Error, h.TerminationReason), 24)
			} else {
				e.State = "done"
			}
		default:
			return true, nil
		}
		if h.LastUserInput != "" {
			e.Prompt = cleanSummary(h.LastUserInput, 32)
		}
	} else {
		switch h.Name {
		case "UserPromptSubmit":
			e.Prompt = cleanSummary(h.Prompt, 32)
		case "PostToolUse", "PostToolUseFailure", "PermissionDenied", "ElicitationResult":
		case "PreToolUse", "PermissionRequest":
			e.Tool = Label(h.Tool)
			if h.Name == "PermissionRequest" {
				e.State = "auth"
			}
			if h.Tool == "AskUserQuestion" {
				e.State = "reply"
			}
		case "Notification":
			switch h.Notice {
			case "permission_prompt":
				e.State = "auth"
			case "elicitation_dialog":
				e.State = "reply"
			default:
				return false, nil
			}
		case "Elicitation":
			e.State = "reply"
		case "Stop":
			e.State = "done"
		case "StopFailure":
			e.State = "fail"
			e.Error = cleanText(h.Error, 24)
		case "SessionEnd":
			e.State = "unknown"
			e.Ended = true
		default:
			return false, nil
		}
	}
	if !e.Ended {
		e.PID, e.ProcStart = findClaudeAncestor()
	}
	// Async hooks run in separate processes. Serialize the entire read/compare/replace,
	// not just the final rename. A single lock file also keeps disk usage bounded.
	if err := os.MkdirAll(dir, 0700); err != nil {
		return isAgy, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".events.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return isAgy, err
	}
	defer lock.Close()
	if err := lockEvents(lock); err != nil {
		return isAgy, err
	}
	path := filepath.Join(dir, Key(id))
	var prev Event
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &prev) == nil {
		if !prev.At.Before(at) {
			return isAgy, nil
		}
		if e.Ended && (prev.State == "done" || prev.State == "fail") {
			e.State = prev.State
		}
		if e.Prompt == "" {
			e.Prompt = prev.Prompt
		}
		if e.PID == 0 {
			e.PID, e.ProcStart = prev.PID, prev.ProcStart
		}
		if !isAgy && h.Name == "Notification" {
			if prev.State == "reply" && e.State == "auth" {
				return false, nil
			}
			e.Tool = prev.Tool
		}
	}
	return isAgy, Save(path, e)
}
func Save(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".inkperch-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(v)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func Home() string { home, _ := os.UserHomeDir(); return filepath.Join(home, ".inkperch") }
