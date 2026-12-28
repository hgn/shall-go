package cli

import (
	"encoding/json"
	"errors"
	"math/rand"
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

	rng := rand.New(rand.NewSource(42))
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
		if err := cmd.Start(); err != nil {
			t.Fatalf("run %d: start: %v", i, err)
		}

		// Random delay between 1ms and 45ms to hit every stage of write/stage/commit
		delay := time.Duration(1+rng.Intn(45)) * time.Millisecond
		time.Sleep(delay)

		// Alternate SIGINT to whole process group (-pid, simulating Ctrl-C) and SIGTERM to process.
		// Process may already have exited before the signal arrives; ignore ESRCH.
		if i%2 == 0 {
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil && !errors.Is(err, syscall.ESRCH) {
				t.Fatalf("run %d: kill SIGINT: %v", i, err)
			}
		} else {
			if err := syscall.Kill(cmd.Process.Pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
				t.Fatalf("run %d: kill SIGTERM: %v", i, err)
			}
		}
		if waitErr := cmd.Wait(); waitErr != nil {
			// Interrupted exit is expected.
			_ = waitErr.Error()
		}

		// 1. No .git/index.lock left behind
		if _, err := os.Stat(filepath.Join(dir, ".git", "index.lock")); err == nil {
			t.Fatalf("run %d: .git/index.lock left behind after interruption", i)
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
// - tnmxqnykgzmyjwwv:9cb7fa4f08517ad5d8e456df193c2410442df8069813b69507a93d0669536b24
func TestFailedRollbackNamesShallRecover(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	// Create .git/index.lock so both StageAndCommit and RollbackShallFiles fail to acquire the Git index lock.
	lockFile := filepath.Join(dir, ".git", "index.lock")
	if err := os.WriteFile(lockFile, []byte("locked"), 0644); err != nil {
		t.Fatalf("create index.lock: %v", err)
	}
	defer func() {
		if err := os.Remove(lockFile); err != nil && !os.IsNotExist(err) {
			t.Errorf("remove lockFile: %v", err)
		}
	}()

	code, out, _ := runCLI(t, dir, "", "new", "--text", "Will fail commit and rollback", "-m", "add", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 when index.lock blocks commit and rollback, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))
	if !strings.Contains(out, "shall recover") {
		t.Errorf("failed rollback error must name 'shall recover', got: %s", out)
	}
}
