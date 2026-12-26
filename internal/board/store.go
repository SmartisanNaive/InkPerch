package board

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Settings struct {
	Device  string            `json:"device"`
	Aliases map[string]string `json:"aliases"`
}
type Store struct {
	mu    sync.Mutex
	Path  string
	Value Settings
}

func Open(path string) (*Store, error) {
	s := &Store{Path: path, Value: Settings{Aliases: map[string]string{}}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.Value); err != nil {
		return nil, err
	}
	if s.Value.Aliases == nil {
		s.Value.Aliases = map[string]string{}
	}
	return s, nil
}
func (s *Store) Save() error { s.mu.Lock(); defer s.mu.Unlock(); return Save(s.Path, s.Value) }
func (s *Store) Aliases() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := map[string]string{}
	for k, v := range s.Value.Aliases {
		a[k] = v
	}
	return a
}
func (s *Store) Alias(project, name string) {
	s.mu.Lock()
	if name == "" {
		delete(s.Value.Aliases, project)
	} else {
		s.Value.Aliases[project] = name
	}
	s.mu.Unlock()
}
func (s *Store) Device(id string) { s.mu.Lock(); s.Value.Device = id; s.mu.Unlock() }
func (s *Store) ID() string       { s.mu.Lock(); defer s.mu.Unlock(); return s.Value.Device }
func EventsDir() string           { return filepath.Join(Home(), "events") }

// Clean only expired event records, never unknown files, symlinks or directories.
func CleanEvents(dir string) {
	lock, err := os.OpenFile(filepath.Join(dir, ".events.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return
	}
	defer lock.Close()
	if lockEvents(lock) != nil {
		return
	}
	es, _ := os.ReadDir(dir)
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, entry := range es {
		name := entry.Name()
		if len(name) != 64 || !entry.Type().IsRegular() {
			continue
		}
		if _, err := hex.DecodeString(name); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
			continue
		}
		path := filepath.Join(dir, name)
		var event Event
		if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &event) == nil && !event.At.IsZero() && event.At.Before(cutoff) && event.State != "" {
			_ = os.Remove(path)
		}
	}
}
