//go:build windows

package board

type ProcInfo struct {
	PPID    int
	Start   string
	IsAgent bool
}

func LiveProcs() map[int]ProcInfo       { return nil }
func findClaudeAncestor() (int, string) { return 0, "" }
