//go:build !windows

package gitx

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

func setProtectedProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// probeSignal is a signal that nothing else here listens to.
const probeSignal = syscall.SIGWINCH

// endBySignal ends the program the way s does by default, so that a shell sees the signal.
func endBySignal(s os.Signal) {
	number, ok := s.(syscall.Signal)
	if !ok {
		os.Exit(2)
	}
	signal.Reset(s)
	if err := syscall.Kill(os.Getpid(), number); err == nil {
		time.Sleep(time.Second) // the signal takes a moment
	}
	os.Exit(128 + int(number)) // the signal could not end it, as for process 1
}
