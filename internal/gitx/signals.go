package gitx

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
)

// ErrInterrupted is returned when a write operation is interrupted by SIGINT or SIGTERM.
var ErrInterrupted = errors.New("interrupted by signal")

var (
	sigMu          sync.Mutex
	sigGuardCount  int
	sigChan        chan os.Signal
	sigDone        chan struct{}
	sigInterrupted atomic.Bool
)

// GuardSignals catches SIGINT and SIGTERM for the duration of a critical write section
// so the process can cleanly finish atomic Git operations or roll back changes instead
// of terminating mid-write and leaving dirty Shall files or index.lock behind.
// Call the returned release function via defer.
// Ref: gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
func GuardSignals() func() {
	sigMu.Lock()
	if sigGuardCount == 0 {
		sigInterrupted.Store(false)
		sigChan = make(chan os.Signal, 4)
		sigDone = make(chan struct{})
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		ch := sigChan
		done := sigDone
		go func() {
			for {
				select {
				case <-ch:
					sigInterrupted.Store(true)
				case <-done:
					return
				}
			}
		}()
	}
	sigGuardCount++
	sigMu.Unlock()

	released := false
	return func() {
		sigMu.Lock()
		defer sigMu.Unlock()
		if released {
			return
		}
		released = true
		sigGuardCount--
		if sigGuardCount == 0 {
			signal.Stop(sigChan)
			close(sigDone)
			sigChan = nil
			sigDone = nil
		}
	}
}

// IsInterrupted reports whether SIGINT or SIGTERM was received during the active signal guard.
func IsInterrupted() bool {
	return sigInterrupted.Load()
}
