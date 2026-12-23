//go:build !windows

package browser

import (
	"errors"
	"syscall"
)

// IsProcessRunning probes POSIX PID liveness via signal 0 without killing the process.
func IsProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
