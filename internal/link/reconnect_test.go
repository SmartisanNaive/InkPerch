package link

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"inkperch/internal/board"
)

func TestFullBoardFitsReader(t *testing.T) {
	long := strings.Repeat("阅读", 10)
	v := board.Snapshot{OK: true, At: "12:30"}
	for i := 0; i < 100; i++ {
		v.Rows = append(v.Rows, board.Row{ID: fmt.Sprintf("%06x", i), Project: long, Branch: "main", Summary: long, Time: "12:29", State: "reply", Updated: 1798200000})
	}
	var p packets
	s := sender{writer: &p, limit: 20}
	if sent, err := s.send(t.Context(), v, time.Now()); err != nil || !sent {
		t.Fatal(sent, err)
	}
	var b bytes.Buffer
	for _, part := range p {
		b.Write(part[8:])
	}
	var got board.Snapshot
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if b.Len() > 16384 || got.Count() != 100 || got.Rows[99].ID != "000063" || strings.Contains(b.String(), "�") || v.Rows[0].Project != long || v.Rows[0].Summary != long {
		t.Fatal("incomplete snapshot or mutated desktop")
	}
}

func TestVisibleChanges(t *testing.T) {
	a := board.Snapshot{Rows: []board.Row{{ID: "1", Time: "10:10", Updated: 1}, {ID: "2"}}}
	b := board.Snapshot{Rows: []board.Row{{ID: "1", Time: "10:10", Updated: 2}, {ID: "2"}}}
	if !same(a, b) {
		t.Fatal("invisible seconds trigger a write")
	}
	b.Rows[0], b.Rows[1] = b.Rows[1], b.Rows[0]
	if same(a, b) {
		t.Fatal("visible reorder ignored")
	}
}

type fakePeripheral struct {
	packets
	online bool
}

func (p *fakePeripheral) Connected() (bool, error) { return p.online, nil }
func (p *fakePeripheral) Disconnect() error        { p.online = false; return nil }

type fakeAdapter struct{ connections []*fakePeripheral }

func (a *fakeAdapter) Scan(context.Context) ([]DeviceInfo, error) {
	return []DeviceInfo{{ID: "reader"}}, nil
}
func (a *fakeAdapter) Connect(string) (Connection, int, error) {
	p := &fakePeripheral{online: true}
	a.connections = append(a.connections, p)
	return p, 20, nil
}

func TestReconnectResendsAllParts(t *testing.T) {
	adapter := &fakeAdapter{}
	r := New(adapter)
	r.Remember("reader")
	r.Push(board.Snapshot{OK: true, Rows: []board.Row{{ID: "123456", State: "auth", Project: "阅读器"}}})
	now := time.Now()
	step := func() { now = now.Add(2 * time.Second); r.step(t.Context(), now) }
	step()
	step()
	if len(adapter.connections) != 1 || r.Status().Synced == nil {
		t.Fatal("missing initial sync")
	}
	first := adapter.connections[0]
	first.online = false
	step()
	step()
	step()
	if len(adapter.connections) != 2 {
		t.Fatal("missing automatic reconnect")
	}
	second := adapter.connections[1]
	for _, p := range []*fakePeripheral{first, second} {
		if len(p.packets) < 2 {
			t.Fatal("missing full snapshot")
		}
		for i, b := range p.packets {
			if binary.BigEndian.Uint32(b) != 1 || int(binary.BigEndian.Uint16(b[4:])) != i || int(binary.BigEndian.Uint16(b[6:])) != len(p.packets) {
				t.Fatal("invalid sequence on reconnect")
			}
		}
	}
	r.Disconnect(true)
	r.Resume()
	step()
	if len(adapter.connections) != 2 || second.online {
		t.Fatal("manual disconnect ignored")
	}
	if err := r.Connect("reader"); err != nil {
		t.Fatal(err)
	}
	step()
	r.Forget()
	step()
	if len(adapter.connections) != 3 || adapter.connections[2].online || r.Status().Saved != "" {
		t.Fatal("forget did not release device")
	}
}
