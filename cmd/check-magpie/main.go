// Command check-magpie checks the same local data source as the desktop app.
// Never print CLI output, paths, session identifiers or upstream error strings.
package main

import (
	"context"
	"fmt"
	"os"

	"inkperch/internal/board"
)

func main() {
	sessions, err := board.Magpie(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "Magpie 不可用：请检查安装路径、INKPERCH_MAGPIE 和 CLI 版本。详见 docs/magpie.md。")
		os.Exit(1)
	}
	ids := make(map[string]struct{})
	for _, s := range sessions {
		if s.IsClaude() {
			ids[s.ID] = struct{}{}
		}
	}
	fmt.Printf("Magpie 可用，符合看板条件的 Claude Code 会话：%d\n", len(ids))
	if len(ids) == 0 {
		fmt.Println("请检查 Magpie 的 Claude 会话读取权限，并确认最近 24 小时内有本地会话。")
	}
}
