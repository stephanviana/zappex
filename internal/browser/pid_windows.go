//go:build windows

package browser

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// IsProcessRunning probes Windows PID liveness via OpenProcess / tasklist.
func IsProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err == nil {
		defer windows.CloseHandle(handle)
		var exitCode uint32
		return windows.GetExitCodeProcess(handle, &exitCode) != nil || exitCode == 259
	}
	if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return true
	}
	out, tErr := exec.Command("tasklist.exe", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output()
	if tErr != nil {
		return false
	}
	return strings.Contains(string(out), `"`+strconv.Itoa(pid)+`"`)
}
