package link

import (
	"bytes"
	"encoding/binary"
	"os/exec"
	"testing"
	"time"

	"inkperch/internal/board"
)

// Feed the actual sender's length-prefixed GATT writes to the production Lua
// receiver. Its mock JSON decoder compares the exact bytes before decoding.
func TestLuaInterop(t *testing.T) {
	lua, err := exec.LookPath("lua")
	if err != nil {
		t.Skip("install Lua with mise install to run the cross-language test")
	}
	snap := board.Snapshot{
		OK: true,
		Rows: []board.Row{
			{ID: "a1b2c3", Project: "阅读器", State: "auth", Time: "14:31", Updated: 123, Branch: "main", Summary: "修复蓝牙重连"},
		},
		Quotas: []board.Quota{
			{
				Name: "ChatGPT",
				Plan: "plus",
				Last: true,
				Windows: []board.QuotaWindow{
					{Label: "5h", Remaining: 18, Reset: "19:50"},
					{Label: "7d", Remaining: 84, Reset: "01-02 14:50"},
				},
			},
		},
	}
	for _, limit := range []int{20, 23, 512} {
		var writes packets
		s := sender{writer: &writes, limit: limit}
		if _, err := s.send(t.Context(), snap, time.Date(2026, 1, 1, 14, 32, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		var stream bytes.Buffer
		for _, p := range writes {
			stream.Write(binary.BigEndian.AppendUint16(nil, uint16(len(p))))
			stream.Write(p)
		}
		cmd := exec.CommandContext(t.Context(), lua, "../../xtapp/interop_test.lua")
		cmd.Stdin = &stream
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("limit %d: %v\n%s", limit, err, out)
		}
	}
}
