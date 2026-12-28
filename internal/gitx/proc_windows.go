//go:build windows

package gitx

import (
	"os/exec"
	"syscall"
)

func setProtectedProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
