//go:build windows

package gitx

import (
	"os"
	"os/exec"
	"syscall"
)

func setProtectedProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// probeSignal is a signal that Windows never delivers.
const probeSignal = syscall.SIGHUP

// endBySignal ends the program with the exit code of a program that Ctrl-C ends by default.
func endBySignal(os.Signal) {
	code := uint32(0xC000013A) // STATUS_CONTROL_C_EXIT
	os.Exit(int(code))
}
