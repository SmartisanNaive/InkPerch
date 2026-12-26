package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Manager struct{ Home, Command string }

func NewManager(home, cmd string) *Manager { return &Manager{home, cmd} }
func (m *Manager) path() string            { return filepath.Join(m.Home, "settings.json") }

var events = []string{"UserPromptSubmit", "PreToolUse", "PostToolUse", "PostToolUseFailure", "PermissionRequest", "PermissionDenied", "Notification", "Elicitation", "ElicitationResult", "Stop", "StopFailure", "SessionEnd"}
var errBadHooks = errors.New("Claude Code 配置格式不正确，未修改")

func (m *Manager) read() (map[string]any, []byte, error) {
	b, err := os.ReadFile(m.path())
	if os.IsNotExist(err) {
		return map[string]any{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var root map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if !json.Valid(b) || d.Decode(&root) != nil || root == nil {
		return nil, nil, errBadHooks
	}
	return root, b, nil
}
func groups(root map[string]any, event string) []any {
	h, _ := root["hooks"].(map[string]any)
	g, _ := h[event].([]any)
	return g
}
func (m *Manager) owned(v any) bool {
	c, _ := v.(map[string]any)
	cmd, _ := c["command"].(string)
	return c["type"] == "command" && (cmd == m.Command || strings.HasSuffix(cmd, "/inkperch-hook' hook # InkPerch:v1"))
}
func (m *Manager) Configure(enable bool) error {
	root, before, err := m.read()
	if err != nil {
		return err
	}
	h, ok := root["hooks"].(map[string]any)
	if _, exists := root["hooks"]; exists && !ok {
		return errBadHooks
	}
	if h == nil {
		h = map[string]any{}
	}
	changed := false
	for _, e := range events {
		list, ok := h[e].([]any)
		if _, exists := h[e]; exists && !ok {
			return errBadHooks
		}
		out := []any{}
		removed := false
		for _, item := range list {
			g, _ := item.(map[string]any)
			hs, _ := g["hooks"].([]any)
			keep := []any{}
			for _, v := range hs {
				if !m.owned(v) {
					keep = append(keep, v)
				}
			}
			if len(keep) == len(hs) {
				out = append(out, item)
				continue
			}
			removed = true
			if len(keep) > 0 {
				g["hooks"] = keep
				out = append(out, g)
			}
		}
		if enable {
			out = append(out, map[string]any{"hooks": []any{map[string]any{"type": "command", "command": m.Command, "async": true, "timeout": 5}}})
		}
		if removed || enable {
			changed = true
			if len(out) > 0 {
				h[e] = out
			} else {
				delete(h, e)
			}
		}
	}
	if !changed {
		return nil
	}
	if len(h) > 0 {
		root["hooks"] = h
	} else {
		delete(root, "hooks")
	}
	if info, err := os.Lstat(m.path()); err == nil && !info.Mode().IsRegular() {
		return errors.New("设置文件不是普通文件，未修改")
	}
	current, err := os.ReadFile(m.path())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !bytes.Equal(current, before) {
		return errors.New("配置已改变，请重试")
	}
	return Save(m.path(), root)
}
func (m *Manager) Enabled() bool {
	root, _, err := m.read()
	if err != nil {
		return false
	}
	for _, item := range groups(root, "UserPromptSubmit") {
		g, _ := item.(map[string]any)
		hs, _ := g["hooks"].([]any)
		for _, v := range hs {
			if m.owned(v) {
				return true
			}
		}
	}
	return false
}
