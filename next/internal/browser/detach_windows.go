//go:build windows

package browser

import (
	"os/exec"
	"syscall"
)

const createNewProcessGroup = 0x00000200

func detachCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}
