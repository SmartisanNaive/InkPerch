package main

import (
	"context"
	"errors"
	"inkperch/internal/board"
	"inkperch/internal/link"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type View struct {
	OK        bool              `json:"ok"`
	Rows      []board.Row       `json:"rows"`
	Quotas    []board.Quota     `json:"quotas"`
	Pending   int               `json:"pending"`
	Bluetooth link.Status       `json:"bluetooth"`
	Devices   []link.DeviceInfo `json:"devices"`
	Message   string            `json:"message"`
	Hooks     bool              `json:"hooks"`
	Projects  map[string]string `json:"projects"`
}
type App struct {
	mu           sync.Mutex
	poll         sync.Mutex
	home, helper string
	store        *board.Store
	radio        *link.Radio
	sessions     []board.Session
	quotas       []board.Quota
	lastQuota    time.Time
	loaded       bool
	view         View
	ctx          context.Context
	cancel       context.CancelFunc
	hook         *board.Manager
	onChange     func(int)
}

func NewApp(home, helper string, adapter link.Adapter) (*App, error) {
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil, err
	}
	store, err := board.Open(filepath.Join(home, "settings.json"))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{home: home, helper: helper, store: store, radio: link.New(adapter), ctx: ctx, cancel: cancel, view: View{Rows: []board.Row{}, Quotas: []board.Quota{}, Devices: []link.DeviceInfo{}, Projects: map[string]string{}, Message: "正在读取 Magpie…"}}
	config := os.Getenv("CLAUDE_CONFIG_DIR")
	if config == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			cancel()
			return nil, err
		}
		config = filepath.Join(user, ".claude")
	}
	a.hook = board.NewManager(config, "'"+strings.ReplaceAll(filepath.ToSlash(helper), "'", `'\''`)+"' hook # InkPerch:v1")
	a.view.Hooks = a.hook.Enabled()
	a.radio.Remember(store.ID())
	return a, nil
}
func (a *App) View() View {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.view
	v.Bluetooth = a.radio.Status()
	return v
}
func (a *App) Refresh() {
	a.mu.Lock()
	a.lastQuota = time.Time{}
	a.mu.Unlock()
	a.Reload()
}

func (a *App) Reload() {
	if !a.poll.TryLock() {
		return
	}
	defer a.poll.Unlock()
	ss, err := board.Magpie(a.ctx)
	a.mu.Lock()
	needQuota := a.lastQuota.IsZero() || time.Since(a.lastQuota) >= 30*time.Second
	a.mu.Unlock()
	var qs []board.Quota
	var qErr error
	if needQuota {
		qs, qErr = board.MagpieQuotas(a.ctx)
	}
	a.mu.Lock()
	a.loaded = true
	a.view.OK = err == nil
	if err != nil {
		a.view.Message = "数据源不可用，请检查 Magpie 命令行。"
	} else {
		a.sessions = ss
		a.view.Message = ""
	}
	if needQuota {
		a.lastQuota = time.Now()
		if qErr == nil {
			if qs == nil {
				qs = []board.Quota{}
			}
			a.quotas = qs
		}
	}
	a.mu.Unlock()
	a.refresh()
}
func (a *App) refresh() {
	a.mu.Lock()
	// Don't replace the reader's last screen with an empty error while Magpie starts.
	if !a.loaded {
		a.mu.Unlock()
		return
	}
	snap, projects := board.Build(a.sessions, filepath.Join(a.home, "events"), a.store.Aliases())
	snap.OK = a.view.OK
	if len(a.quotas) > 0 {
		snap.Quotas = append([]board.Quota(nil), a.quotas...)
	}
	names := map[string]string{}
	for _, row := range snap.Rows {
		names[projects[row.ID]] = row.Project
	}
	a.view.Projects = names
	a.view.Rows = snap.Rows
	a.view.Quotas = append([]board.Quota{}, a.quotas...)
	n := snap.Count()
	changed := a.view.Pending != n
	a.view.Pending = n
	a.radio.Push(snap)
	a.mu.Unlock()
	if changed && a.onChange != nil {
		a.onChange(n)
	}
}
func (a *App) run() {
	go a.radio.Run(a.ctx)
	go a.Reload()
	events := filepath.Join(a.home, "events")
	go board.CleanEvents(events)
	cleanup := time.NewTicker(24 * time.Hour)
	defer cleanup.Stop()
	fast := time.NewTicker(350 * time.Millisecond)
	slow := time.NewTicker(8 * time.Second)
	defer fast.Stop()
	defer slow.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-cleanup.C:
			go board.CleanEvents(events)
		case <-fast.C:
			a.refresh()
		case <-slow.C:
			go a.Reload()
		}
	}
}
func (a *App) Scan() error {
	d, err := a.radio.Scan(a.ctx)
	a.mu.Lock()
	a.view.Devices = append([]link.DeviceInfo{}, d...)
	a.mu.Unlock()
	if err == nil && len(d) == 0 {
		return errors.New("未发现 InkPerch，请确认 X4 Classic 已打开看板且未连接其他电脑")
	}
	return err
}
func (a *App) Connect(id string) error {
	if err := a.radio.Connect(id); err != nil {
		return err
	}
	a.store.Device(id)
	return a.store.Save()
}
func (a *App) Disconnect() { a.radio.Disconnect(true) }
func (a *App) Forget() error {
	a.radio.Forget()
	a.store.Device("")
	a.mu.Lock()
	a.view.Devices = []link.DeviceInfo{}
	a.mu.Unlock()
	return a.store.Save()
}
func (a *App) Hooks(enable bool) error {
	if enable {
		if _, err := os.Stat(a.helper); err != nil {
			return errors.New("找不到 InkPerch Hook，请重新打包应用")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.hook.Configure(enable); err != nil {
		return err
	}
	a.view.Hooks = enable
	return nil
}
func (a *App) Alias(project, name string) error {
	a.mu.Lock()
	_, known := a.view.Projects[project]
	a.mu.Unlock()
	if !known {
		return errors.New("项目已不在列表中")
	}
	if board.Label(name) != name {
		return errors.New("别名仅限 20 个字以内的文字、数字和常用符号")
	}
	a.store.Alias(project, name)
	if err := a.store.Save(); err != nil {
		return err
	}
	a.refresh()
	return nil
}
func (a *App) close() { a.cancel(); a.radio.Disconnect(true) }
