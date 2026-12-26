//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package board

import (
	"os"
	"syscall"
)

// The kernel releases the lock on close, including if the helper is killed.
func lockEvents(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}
