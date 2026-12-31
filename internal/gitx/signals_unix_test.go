//go:build !windows

package gitx

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const (
	markerEnv = "SHALL_TEST_SIGNAL_MARKER"
	orderEnv  = "SHALL_TEST_SIGNAL_ORDER"
)

// signalSelf sends SIGTERM to the own process and returns when it has been delivered, while the
// handler is kept from acting on it. The child ends with exit code 4 if it cannot send.
func signalSelf() {
	sigMu.Lock()
	defer sigMu.Unlock()
	seen := make(chan os.Signal, 1)
	signal.Notify(seen, syscall.SIGTERM)
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		os.Exit(4)
	}
	<-seen
}

// Checks:
// - ktqjkksgmrkwppnt:da09b195606e02871f99cdae7cb254aae12f327e294a9fc21204e2ee51af52c9
func TestSignalAroundGuard(t *testing.T) {
	switch os.Getenv(orderEnv) {
	case "before":
		HandleSignals()
		signalSelf()
		GuardSignals()
		os.Exit(0) // the change would have begun
	case "within":
		release := GuardSignals()
		signalSelf()
		release()
		if IsInterrupted() {
			os.Exit(3)
		}
		os.Exit(0)
	}
	t.Parallel()
	for _, tc := range []struct{ order, want string }{
		{"before", "signal: terminated"},
		{"within", "exit status 3"},
	} {
		t.Run(tc.order, func(t *testing.T) {
			t.Parallel()
			for range 20 {
				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSignalAroundGuard$")
				cmd.Env = append(os.Environ(), orderEnv+"="+tc.order)
				if err := cmd.Run(); err == nil || err.Error() != tc.want {
					t.Fatalf("got %v, want %s", err, tc.want)
				}
			}
		})
	}
}

// guardForever makes one guarded change after the other, the marker being the half of a change.
func guardForever(marker string) {
	for i := 0; ; i++ {
		release := GuardSignals()
		if err := os.WriteFile(marker, nil, 0o600); err != nil {
			os.Exit(4)
		}
		if err := os.Remove(marker); err != nil {
			os.Exit(4)
		}
		release()
		if IsInterrupted() {
			os.Exit(3)
		}
		if i == 0 {
			if _, err := os.Stdout.WriteString("ready\n"); err != nil {
				os.Exit(4)
			}
		}
	}
}

// A signal that arrives just before a guard must end the program before the change begins, or
// wait until it is complete. Where it arrives is up to the scheduler, so try many times.
//
// Checks:
// - ktqjkksgmrkwppnt:da09b195606e02871f99cdae7cb254aae12f327e294a9fc21204e2ee51af52c9
func TestSignalNeverEndsGuardedChange(t *testing.T) {
	if marker := os.Getenv(markerEnv); marker != "" {
		guardForever(marker)
	}
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "half")
	deadline := time.Now().Add(1500 * time.Millisecond)
	for run := 0; time.Now().Before(deadline); run++ {
		// a child that lost the signal would go on for ever
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSignalNeverEndsGuardedChange$")
		cmd.Env = append(os.Environ(), markerEnv+"="+marker)
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatalf("pipe: %v", err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("start: %v", err)
		}
		if _, err := bufio.NewReader(out).ReadString('\n'); err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("run %d: read: %v", run, err)
		}
		time.Sleep(time.Duration(run%20) * 100 * time.Microsecond)
		// SIGTERM, since SIGINT may be ignored where the tests run
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatalf("run %d: signal: %v", run, err)
		}
		// the exit status is the signal or 3, both are fine
		var exit *exec.ExitError
		err = cmd.Wait()
		if ctx.Err() != nil {
			t.Fatalf("run %d: the signal was lost", run)
		}
		if !errors.As(err, &exit) || exit.ExitCode() == 4 {
			t.Fatalf("run %d: %v", run, err)
		}
		cancel()
		if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("run %d: ended in the middle of a change (%v, stat: %v)", run, exit, err)
		}
	}
}
