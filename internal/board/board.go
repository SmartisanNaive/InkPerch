package board

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Only Row and Snapshot cross the radio boundary.
type Row struct {
	ID      string `json:"i"`
	Project string `json:"p"`
	State   string `json:"s"`
	Time    string `json:"t"`
	Updated int64  `json:"u"`
	Tool    string `json:"x,omitempty"`
}
type Snapshot struct {
	OK   bool   `json:"ok"`
	At   string `json:"at"`
	Rows []Row  `json:"rows"`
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
	Agent, ID, Cwd string
	Last           time.Time
}

func (s Session) IsClaude() bool { return s.Agent == "claude" && s.ID != "" }

func Magpie(ctx context.Context) ([]Session, error) {
	path := os.Getenv("INKPERCH_MAGPIE")
	if path == "" {
		path = "magpie"
		if _, err := os.Stat("/Applications/Magpie.app/Contents/MacOS/magpie"); err == nil {
			path = "/Applications/Magpie.app/Contents/MacOS/magpie"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, path, "sessions", "--limit", "100", "--json").Output()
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
func Build(sessions []Session, dir string, aliases map[string]string) (Snapshot, map[string]string) {
	snap := Snapshot{OK: true, Rows: []Row{}}
	projects := map[string]string{}
	// Magpie changes list order as sessions run. Assign colliding prefixes
	// deterministically so that selection never switches to a different task.
	ordered := append([]Session(nil), sessions...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	seen := map[string]bool{}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, s := range ordered {
		if !s.IsClaude() || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		key := Key(s.ID)
		id := key[:6]
		for n := 7; ; n++ {
			if _, ok := projects[id]; !ok {
				break
			}
			id = key[:n]
		}
		project := Key(s.Cwd)
		if s.Cwd == "" {
			project = key
		}
		projects[id] = project
		name := Label(filepath.Base(s.Cwd))
		if a := Label(aliases[project]); a != "" {
			name = a
		}
		r := Row{ID: id, Project: name, State: "unknown"}
		at := s.Last
		var event Event
		if b, e := os.ReadFile(filepath.Join(dir, key)); e == nil && json.Unmarshal(b, &event) == nil && event.At.After(cutoff) {
			switch event.State {
			case "auth", "reply", "run", "fail", "done", "unknown":
				r.State = event.State
				r.Tool = Label(event.Tool)
				at = event.At
			}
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
	State, Tool string
	At          time.Time
}
type input struct {
	ID     string `json:"session_id"`
	Name   string `json:"hook_event_name"`
	Tool   string `json:"tool_name"`
	Agent  string `json:"agent_id"`
	Notice string `json:"notification_type"`
}

func Collect(dir string, in io.Reader, at time.Time) error {
	var h input
	if err := json.NewDecoder(io.LimitReader(in, 8<<20)).Decode(&h); err != nil {
		return err
	}
	if h.ID == "" || h.Agent != "" {
		return nil
	}
	e := Event{At: at, State: "run"}
	switch h.Name {
	case "UserPromptSubmit", "PostToolUse", "PostToolUseFailure", "PermissionDenied", "ElicitationResult":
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
			return nil
		}
	case "Elicitation":
		e.State = "reply"
	case "Stop":
		e.State = "done"
	case "StopFailure":
		e.State = "fail"
	case "SessionEnd":
		e.State = "unknown"
	default:
		return nil
	}
	// Async hooks run in separate processes. Serialize the entire read/compare/replace,
	// not just the final rename. A single lock file also keeps disk usage bounded.
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".events.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := lockEvents(lock); err != nil {
		return err
	}
	path := filepath.Join(dir, Key(h.ID))
	var prev Event
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &prev) == nil {
		if !prev.At.Before(at) || h.Name == "SessionEnd" && (prev.State == "done" || prev.State == "fail") {
			return nil
		}
		if h.Name == "Notification" {
			if prev.State == "reply" && e.State == "auth" {
				return nil
			}
			e.Tool = prev.Tool
		}
	}
	return Save(path, e)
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
