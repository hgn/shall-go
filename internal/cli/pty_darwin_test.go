//go:build darwin

package cli

import (
	"bytes"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

const (
	tiocptygrant = 0x20007454
	tiocptyunlk  = 0x20007452
	tiocptygname = 0x40807453
)

func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open /dev/ptmx: %v", err)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), tiocptygrant, 0); errno != 0 {
		closeIgnoreErr(master)
		t.Fatalf("TIOCPTYGRANT: %v", errno)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), tiocptyunlk, 0); errno != 0 {
		closeIgnoreErr(master)
		t.Fatalf("TIOCPTYUNLK: %v", errno)
	}
	var name [128]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), tiocptygname, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		closeIgnoreErr(master)
		t.Fatalf("TIOCPTYGNAME: %v", errno)
	}
	n := bytes.IndexByte(name[:], 0)
	if n < 0 {
		n = len(name)
	}
	slavePath := string(name[:n])
	slave, err = os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		closeIgnoreErr(master)
		t.Fatalf("open %s: %v", slavePath, err)
	}
	t.Cleanup(func() {
		closeIgnoreErr(slave)
		closeIgnoreErr(master)
	})
	return master, slave
}
