//go:build !windows

package board

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type ProcInfo struct {
	PPID    int
	Start   string
	IsAgent bool
}

// LiveProcs reads the running process table so closed agent windows can be hidden.
func LiveProcs() map[int]ProcInfo {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-eo", "pid=,ppid=,lstart=,comm=")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	procs := map[int]ProcInfo{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil || pid <= 0 {
			continue
		}
		start := strings.Join(fields[2:7], " ")
		comm := strings.Join(fields[7:], " ")
		base := strings.ToLower(filepath.Base(comm))
		procs[pid] = ProcInfo{
			PPID:    ppid,
			Start:   start,
			IsAgent: strings.Contains(base, "claude") || base == "agy" || strings.Contains(base, "antigravity"),
		}
	}
	return procs
}

func findClaudeAncestor() (int, string) {
	procs := LiveProcs()
	if len(procs) == 0 {
		return 0, ""
	}
	cur := os.Getppid()
	for range 6 {
		info, ok := procs[cur]
		if !ok {
			break
		}
		if info.IsAgent {
			return cur, info.Start
		}
		if info.PPID <= 1 || info.PPID == cur {
			break
		}
		cur = info.PPID
	}
	return 0, ""
}
