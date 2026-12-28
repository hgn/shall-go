//go:build !windows

package cli

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
// - ktqjkksgmrkwppnt:da09b195606e02871f99cdae7cb254aae12f327e294a9fc21204e2ee51af52c9
func TestInterruptWriteCommandLeavesRepoClean(t *testing.T) {
	// Build a fresh binary in a temp dir so tests always exercise current code
	binPath := filepath.Join(t.TempDir(), "shall")
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, "../../cmd/shall")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build shall binary: %v\n%s", err, out)
	}

	dir := initTestRepo(t)
	_, out, _ := runCLI(t, dir, "", "new", "--text", "Initial text", "-m", "add", "--json")
	var nr struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(out), &nr)
	id := nr.Changed[0].ID

	runs := 40
	if envRuns := os.Getenv("SHALL_INTERRUPT_RUNS"); envRuns != "" {
		var n int
		if err := json.Unmarshal([]byte(envRuns), &n); err == nil && n > 0 {
			runs = n
		}
	}

	// Measure baseline modify duration so delays cover before, during, and after commit.
	baseStart := time.Now()
	baseCmd := exec.CommandContext(t.Context(), binPath, "modify", id, "--text", "Baseline text", "-m", "baseline")
	baseCmd.Dir = dir
	if out, err := baseCmd.CombinedOutput(); err != nil {
		t.Fatalf("baseline modify failed: %v\n%s", err, out)
	}
	baseline := time.Since(baseStart)
	if baseline < 20*time.Millisecond {
		baseline = 20 * time.Millisecond
	}
	maxDelay := time.Duration(float64(baseline) * 1.15)

	committed := 0
	rolledBack := 0

	for i := 0; i < runs; i++ {
		headBefore, err := gitx.HeadCommit(dir)
		if err != nil {
			t.Fatalf("run %d: HeadCommit before: %v", i, err)
		}

		cmd := exec.CommandContext(t.Context(), binPath, "modify", id, "--text", "Updated text "+string(rune('A'+i%26))+" "+time.Now().Format(time.RFC3339Nano), "-m", "interrupt test")
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		var outBuf strings.Builder
		cmd.Stdout = &outBuf
		cmd.Stderr = &outBuf
		if err := cmd.Start(); err != nil {
			t.Fatalf("run %d: start: %v", i, err)
		}

		// Spread delays evenly across 0% to ~115% of the baseline modify duration.
		delay := maxDelay * time.Duration(i) / time.Duration(max(runs-1, 1))
		if delay > 0 {
			time.Sleep(delay)
		}

		// Alternate SIGINT to whole process group (-pid, simulating Ctrl-C) and SIGTERM to process.
		// Process may already have exited before the signal arrives; ignore ESRCH (and EPERM on macOS).
		sigName := "SIGINT"
		if i%2 == 0 {
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil && !errors.Is(err, syscall.ESRCH) && !errors.Is(err, syscall.EPERM) {
				t.Fatalf("run %d: kill SIGINT: %v", i, err)
			}
		} else {
			sigName = "SIGTERM"
			if err := syscall.Kill(cmd.Process.Pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) && !errors.Is(err, syscall.EPERM) {
				t.Fatalf("run %d: kill SIGTERM: %v", i, err)
			}
		}
		waitErr := cmd.Wait()

		// 1. No .git/index.lock or .git/HEAD.lock left behind
		for _, lockName := range []string{"index.lock", "HEAD.lock"} {
			if _, err := os.Stat(filepath.Join(dir, ".git", lockName)); err == nil {
				t.Fatalf("run %d (%s after %v): .git/%s left behind (waitErr=%v, output=%q)", i, sigName, delay, lockName, waitErr, outBuf.String())
			}
		}

		// 2. No uncommitted Shall files left behind
		dirty, err := gitx.ShallUncommittedFiles(dir)
		if err != nil {
			t.Fatalf("run %d: ShallUncommittedFiles: %v", i, err)
		}
		if len(dirty) > 0 {
			t.Fatalf("run %d: dirty Shall files left behind after interruption: %s", i, strings.Join(dirty, ", "))
		}

		headAfter, err := gitx.HeadCommit(dir)
		if err != nil {
			t.Fatalf("run %d: HeadCommit after: %v", i, err)
		}
		if headAfter != headBefore {
			committed++
		} else {
			rolledBack++
		}
	}

	// Verify the next write command succeeds cleanly
	code, out, errOut := runCLI(t, dir, "", "modify", id, "--text", "Final clean text", "-m", "final", "--json")
	if code != 0 {
		t.Fatalf("modify after %d interruptions failed: %d %s %s", runs, code, out, errOut)
	}
	t.Logf("interrupt test: %d runs clean (committed=%d, rolledBack=%d)", runs, committed, rolledBack)
}

// Checks:
// - ktqjkksgmrkwppnt:da09b195606e02871f99cdae7cb254aae12f327e294a9fc21204e2ee51af52c9
func TestGitCommitLeavesNoHeadLockOnSIGINT(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "shall")
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, "../../cmd/shall")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build shall binary: %v\n%s", err, out)
	}

	dir := initTestRepo(t)
	// Interrupt 30 rapid `shall new` runs across the commit window and verify no HEAD.lock/index.lock or dirty files remain.
	for i := range 30 {
		cmd := exec.CommandContext(t.Context(), binPath, "new", "--text", "Req "+string(rune('A'+i%26)), "-m", "add")
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		var outBuf strings.Builder
		cmd.Stdout = &outBuf
		cmd.Stderr = &outBuf
		if err := cmd.Start(); err != nil {
			t.Fatalf("run %d: start: %v", i, err)
		}
		time.Sleep(time.Duration(i) * time.Millisecond)
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil && !errors.Is(err, syscall.ESRCH) && !errors.Is(err, syscall.EPERM) {
			t.Fatalf("run %d: kill -SIGINT: %v", i, err)
		}
		waitErr := cmd.Wait()

		for _, lockName := range []string{"HEAD.lock", "index.lock"} {
			if _, err := os.Stat(filepath.Join(dir, ".git", lockName)); err == nil {
				t.Fatalf("run %d: .git/%s left behind (waitErr=%v, output=%q)", i, lockName, waitErr, outBuf.String())
			}
		}
		dirty, err := gitx.ShallUncommittedFiles(dir)
		if err != nil || len(dirty) > 0 {
			t.Fatalf("run %d: dirty Shall files after SIGINT: %v (err=%v)", i, dirty, err)
		}
	}
	if code, out, errOut := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Fatalf("check after SIGINT runs failed: %d %s %s", code, out, errOut)
	}
}
