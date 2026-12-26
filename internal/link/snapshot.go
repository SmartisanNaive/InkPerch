package link

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"inkperch/internal/board"
	"io"
	"slices"
	"sync"
	"time"
	"unicode/utf8"
)

type latestSnapshot struct {
	mu    sync.Mutex
	value board.Snapshot
	due   time.Time
	dirty bool
}

// u is only a sort key. The rows are already sorted; a change within the same
// display minute needs no write unless it changed the order or a visible field.
func same(a, b board.Snapshot) bool {
	return a.OK == b.OK &&
		slices.EqualFunc(a.Rows, b.Rows, func(x, y board.Row) bool {
			x.Updated, y.Updated = 0, 0
			return x == y
		}) &&
		slices.EqualFunc(a.Quotas, b.Quotas, func(x, y board.Quota) bool {
			return x.Name == y.Name && x.Plan == y.Plan && x.Balance == y.Balance && x.Last == y.Last && slices.Equal(x.Windows, y.Windows)
		})
}

const maxPayload = 16 * 1024

// Keep every session and its state. Trim long labels only for unusually large
// boards, never split a UTF-8 character or mutate the desktop's copy.
func encodeSnapshot(v board.Snapshot) ([]byte, error) {
	if len(v.Rows) > 100 {
		return nil, errors.New("会话数超出协议范围")
	}
	if v.Rows == nil {
		v.Rows = []board.Row{}
	}
	data, err := json.Marshal(v)
	if err != nil || len(data) <= maxPayload {
		return data, err
	}
	v.Rows = slices.Clone(v.Rows)
	for i := range v.Rows {
		row := &v.Rows[i]
		row.Branch = shorten(row.Branch, 24)
		row.Summary = shorten(row.Summary, 48)
		row.Project = shorten(row.Project, 48)
	}
	data, err = json.Marshal(v)
	if err != nil || len(data) <= maxPayload {
		return data, err
	}
	v.Quotas = slices.Clone(v.Quotas)
	for i := range v.Quotas {
		v.Quotas[i].Name = shorten(v.Quotas[i].Name, 24)
	}
	for i := range v.Rows {
		row := &v.Rows[i]
		row.Branch = shorten(row.Branch, 12)
		row.Summary = shorten(row.Summary, 24)
		row.Project = shorten(row.Project, 30)
	}
	data, err = json.Marshal(v)
	if err != nil || len(data) <= maxPayload {
		return data, err
	}
	for i := range v.Rows {
		v.Rows[i].Summary = ""
		v.Rows[i].Branch = ""
	}
	return json.Marshal(v)
}

func shorten(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	end := limit - len("…")
	for !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…"
}
func (r *Radio) Push(s board.Snapshot) {
	q := &r.latest
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.due.IsZero() && same(q.value, s) {
		return
	}
	now := time.Now()
	if !q.dirty {
		q.due = now.Add(250 * time.Millisecond)
	}
	if s.Count() > 0 {
		q.due = now
	}
	q.value = s
	q.dirty = true
}
func (q *latestSnapshot) ready(now time.Time, force bool) (board.Snapshot, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.due.IsZero() || (!force && (!q.dirty || now.Before(q.due))) {
		return board.Snapshot{}, false
	}
	q.dirty = false
	return q.value, true
}

type sender struct {
	writer io.Writer
	limit  int
	seq    uint32
	last   board.Snapshot
}

func (s *sender) send(ctx context.Context, v board.Snapshot, now time.Time) (bool, error) {
	if s.seq != 0 && same(s.last, v) {
		return false, nil
	}
	v.At = now.Format("15:04")
	data, err := encodeSnapshot(v)
	if err != nil {
		return false, err
	}
	size := min(s.limit, 512) - 8
	if size <= 0 || len(data) > maxPayload || len(data) > 2048*size || s.seq == ^uint32(0) {
		return false, errors.New("快照或分片超出协议范围")
	}
	total := (len(data) + size - 1) / size
	for i := 0; i < total; i++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		part := data[i*size : min((i+1)*size, len(data))]
		p := make([]byte, 8+len(part))
		binary.BigEndian.PutUint32(p, s.seq+1)
		binary.BigEndian.PutUint16(p[4:], uint16(i))
		binary.BigEndian.PutUint16(p[6:], uint16(total))
		copy(p[8:], part)
		n, e := s.writer.Write(p)
		if e != nil {
			return false, e
		}
		if n != len(p) {
			return false, io.ErrShortWrite
		}
	}
	s.seq++
	s.last = v
	return true, nil
}
