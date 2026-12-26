package link

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"inkperch/internal/board"
	"io"
	"testing"
	"time"
)

type packets [][]byte

func (p *packets) Write(b []byte) (int, error) { *p = append(*p, b); return len(b), nil }
func TestSnapshot(t *testing.T) {
	v := board.Snapshot{OK: true, Rows: []board.Row{{ID: "a1b2c3", Project: "墨水屏项目", State: "reply"}}}
	now := time.Now()
	for _, limit := range []int{20, 23, 120, 512} {
		var frames packets
		s := sender{writer: &frames, limit: limit}
		if sent, err := s.send(context.Background(), v, now); err != nil || !sent {
			t.Fatal(err)
		}
		var body []byte
		for i, f := range frames {
			if len(f) > limit || binary.BigEndian.Uint32(f) != 1 || int(binary.BigEndian.Uint16(f[4:])) != i || int(binary.BigEndian.Uint16(f[6:])) != len(frames) {
				t.Fatal("分片头错误")
			}
			body = append(body, f[8:]...)
		}
		var received board.Snapshot
		if json.Unmarshal(body, &received) != nil || !same(received, v) || received.At != now.Format("15:04") {
			t.Fatal(string(body))
		}
		if sent, err := s.send(context.Background(), v, now.Add(time.Hour)); sent || err != nil {
			t.Fatal("时间变化不应重发")
		}
		if sent, err := s.send(context.Background(), board.Snapshot{Rows: []board.Row{}}, now); !sent || err != nil || s.seq != 2 {
			t.Fatal("不可用状态没有推送")
		}
	}
}

type short struct{}

func (short) Write([]byte) (int, error) { return 0, nil }
func TestWriteFailure(t *testing.T) {
	s := sender{writer: short{}, limit: 20}
	sent, err := s.send(context.Background(), board.Snapshot{}, time.Now())
	if sent || !errors.Is(err, io.ErrShortWrite) || s.seq != 0 {
		t.Fatal("未完整写入不应记为成功")
	}
}
func TestPendingPreemptsDebounce(t *testing.T) {
	r := New(nil)
	r.Push(board.Snapshot{OK: true})
	if _, ok := r.latest.ready(time.Now(), false); ok {
		t.Fatal("普通刷新应合并")
	}
	r.Push(board.Snapshot{OK: true, Rows: []board.Row{{State: "auth"}, {State: "reply"}}})
	if v, ok := r.latest.ready(time.Now(), false); !ok || v.Count() != 2 {
		t.Fatal("应优先发送最新待处理状态")
	}
	if _, ok := r.latest.ready(time.Now(), true); !ok {
		t.Fatal("重连必须重新发送")
	}
}
func TestManualDisconnect(t *testing.T) {
	r := New(nil)
	r.Remember("device")
	r.Disconnect(true)
	r.Resume()
	if !r.Status().Manual || r.Status().Saved == "" {
		t.Fatal("唤醒应尊重手动断开")
	}
	r.Forget()
	if r.Status().Saved != "" {
		t.Fatal("设备没有忘记")
	}
}
