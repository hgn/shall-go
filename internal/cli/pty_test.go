//go:build linux || darwin

package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/hgn/shall-go/internal/gitx"
)

func closeIgnoreErr(c io.Closer) {
	//nolint:errcheck // best-effort close in test helper (may already be closed)
	_ = c.Close()
}

func appendSafeBuffer(buf *safeBuffer, data []byte) {
	//nolint:errcheck // bytes.Buffer.Write never fails
	_, _ = buf.Write(data)
}

func buildShallBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "shall")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, "../../cmd/shall")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build shall binary: %v\n%s", err, out)
	}
	return binPath
}

func setWinsize(f *os.File, rows, cols uint16) {
	ws := struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}{Row: rows, Col: cols}
	//nolint:errcheck // best-effort terminal size setup in test
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCSWINSZ), uintptr(unsafe.Pointer(&ws)))
}

func startInPTY(t *testing.T, binPath, dir string, env []string, args ...string) (*exec.Cmd, *os.File, *safeBuffer) {
	t.Helper()
	master, slave := openPTY(t)
	setWinsize(slave, 24, 80)

	cmd := exec.CommandContext(t.Context(), binPath, args...)
	cmd.Dir = dir
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s %v in PTY: %v", binPath, args, err)
	}
	// Close slave in parent after starting so reads from master see EIO when child exits.
	closeIgnoreErr(slave)

	var buf safeBuffer
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tmp := make([]byte, 4096)
		for {
			n, err := master.Read(tmp)
			if n > 0 {
				appendSafeBuffer(&buf, tmp[:n])
			}
			if err != nil {
				break
			}
		}
	}()
	t.Cleanup(func() {
		wg.Wait()
	})
	return cmd, master, &buf
}

func waitForPTYOutput(t *testing.T, buf *safeBuffer, substr string, timeout time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(buf.String(), substr) {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return false
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// Checks:
// - mwjnrvmkrskwvrpw:506bbd7f504a2e5afbfcc552016ab52c87bbe153bdace9f414753f0882c82a77
// - vhjjwpstkptkqsxm:99fc7b58ddb96cfb5757911cab4b4b29998be561093f2dccd6130900e9211f3d
func TestTerminalDetectionOnRealPTY(t *testing.T) {
	binPath := buildShallBinary(t)

	t.Run("refuses-binary-attachment-on-terminal", func(t *testing.T) {
		dir := initTestRepo(t)
		code, out, errOut := runCLI(t, dir, "", "new", "--text", "one", "-m", "add", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var nr struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(out), &nr)
		id := nr.Changed[0].ID

		code, out, errOut = runCLI(t, dir, "a\x01b\n", "attach", id, "-", "--name", "binary", "--type", "application/x-data", "--description", "d", "-m", "m")
		if code != 0 {
			t.Fatalf("attach binary failed: %d %s %s", code, out, errOut)
		}
		code, out, errOut = runCLI(t, dir, "hello\n", "attach", id, "-", "--name", "plain", "--type", "text/plain", "--description", "d", "-m", "m")
		if code != 0 {
			t.Fatalf("attach plain failed: %d %s %s", code, out, errOut)
		}

		// Binary attachment on real PTY MUST exit 2 and refuse to print binary bytes.
		cmd, _, buf := startInPTY(t, binPath, dir, nil, "show", id, "--attachment", "binary")
		err := cmd.Wait()
		if exitCodeOf(err) != 2 {
			t.Fatalf("expected exit 2 for binary attachment on PTY, got %d (output=%q)", exitCodeOf(err), buf.String())
		}

		// Plain text attachment on real PTY MUST succeed and print hello.
		cmd2, _, buf2 := startInPTY(t, binPath, dir, nil, "show", id, "--attachment", "plain")
		err2 := cmd2.Wait()
		if exitCodeOf(err2) != 0 {
			t.Fatalf("expected exit 0 for plain attachment on PTY, got %d (output=%q)", exitCodeOf(err2), buf2.String())
		}
		if !strings.Contains(buf2.String(), "hello") {
			t.Errorf("expected plain attachment output to contain hello, got %q", buf2.String())
		}
	})

	t.Run("sync-prompts-interactively-on-real-pty", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)

		dirA := initTestRepo(t)
		_, newOut, _ := runCLI(t, dirA, "", "new", "--text", "Base", "-m", "base", "--json")
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(newOut), &r)
		id := r.Changed[0].ID
		if code, out, errOut := runCLI(t, dirA, "", "sync", bare); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}

		dirB := filepath.Join(t.TempDir(), "cloneB")
		if code, out, errOut := runCLI(t, t.TempDir(), "", "clone", bare, dirB); code != 0 {
			t.Fatalf("clone failed: %d %s %s", code, out, errOut)
		}
		setupGitConfig(t, dirB)
		runCLI(t, dirB, "", "modify", id, "--text", "Side B", "-m", "b")
		if code, out, errOut := runCLI(t, dirB, "", "sync"); code != 0 {
			t.Fatalf("sync B failed: %d %s %s", code, out, errOut)
		}

		runCLI(t, dirA, "", "modify", id, "--text", "Side A", "-m", "a")

		cmd, master, buf := startInPTY(t, binPath, dirA, []string{"SHALL_AGENT="}, "sync")
		if !waitForPTYOutput(t, buf, "Choose [m]ine", 5*time.Second) {
			if err := cmd.Process.Kill(); err != nil {
				t.Errorf("kill hung sync: %v", err)
			}
			if err := cmd.Wait(); err != nil {
				t.Logf("wait after kill: %v", err)
			}
			t.Fatalf("sync did not prompt interactively on real PTY: %q", buf.String())
		}
		if _, err := io.WriteString(master, "m\nkeep mine\n"); err != nil {
			t.Fatalf("write to PTY: %v", err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("sync failed after answering prompt: %v (output=%q)", err, buf.String())
		}
		_, showOut, _ := runCLI(t, dirA, "", "show", id, "--json")
		if !strings.Contains(showOut, "Side A") {
			t.Errorf("expected Side A after choosing mine on PTY, got: %s", showOut)
		}
		if _, err := gitx.HeadCommit(dirA); err != nil {
			t.Fatalf("HeadCommit: %v", err)
		}
	})
}

func TestUnwrapOSFileInIsTerminalAndWidth(t *testing.T) {
	var buf bytes.Buffer
	ew := &errWriter{w: &buf}
	if IsTerminal(ew) {
		t.Errorf("IsTerminal on wrapped bytes.Buffer must be false")
	}
	if w := TerminalWidth(ew); w != 100 {
		t.Errorf("TerminalWidth on wrapped bytes.Buffer = %d, want 100", w)
	}
	master, slave := openPTY(t)
	_ = master
	setWinsize(slave, 24, 72)
	ewTTY := &errWriter{w: slave}
	if !IsTerminal(ewTTY) {
		t.Errorf("IsTerminal on wrapped PTY *os.File must be true")
	}
	if w := TerminalWidth(ewTTY); w != 72 {
		t.Errorf("TerminalWidth on wrapped PTY *os.File = %d, want 72", w)
	}
}

// Checks:
// - gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
func TestGitSSHTerminalAccessAndCtrlCOnRealPTY(t *testing.T) {
	binPath := buildShallBinary(t)

	t.Run("git-ssh-reads-passphrase-from-tty", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)

		dir := initTestRepo(t)
		runCLI(t, dir, "", "new", "--text", "SSH req", "-m", "add")
		// Configure origin via fake ssh URL; our GIT_SSH script prompts on /dev/tty and runs the local git command.
		mustGit(t, dir, "remote", "add", "origin", "git@example.invalid:"+bare)

		sshScript := filepath.Join(t.TempDir(), "fake-ssh.sh")
		script := `#!/bin/sh
# Prompt and read passphrase directly from /dev/tty.
printf "SSH_PASS_PROMPT\n" > /dev/tty
IFS= read -r pass < /dev/tty || exit 1
if [ "$pass" != "secret" ]; then
  echo "wrong passphrase: $pass" >&2
  exit 1
fi
# Strip host argument ($1) and execute git-upload-pack/git-receive-pack locally.
shift
exec sh -c "$*"
`
		mustWriteFile(t, sshScript, []byte(script), 0755)

		cmd, master, buf := startInPTY(t, binPath, dir, []string{"GIT_SSH=" + sshScript}, "sync")
		doneCh := make(chan error, 1)
		go func() { doneCh <- cmd.Wait() }()

		answered := 0
		deadline := time.After(5 * time.Second)
	loop:
		for {
			prompts := strings.Count(buf.String(), "SSH_PASS_PROMPT")
			for answered < prompts {
				if _, err := io.WriteString(master, "secret\n"); err != nil {
					t.Fatalf("write passphrase #%d to PTY: %v", answered+1, err)
				}
				answered++
			}
			select {
			case err := <-doneCh:
				if err != nil {
					t.Fatalf("shall sync with GIT_SSH reading /dev/tty failed (answered=%d): %v (output=%q)", answered, err, buf.String())
				}
				if answered < 1 {
					t.Fatalf("GIT_SSH never prompted on /dev/tty (output=%q)", buf.String())
				}
				break loop
			case <-deadline:
				if err := cmd.Process.Kill(); err != nil {
					t.Errorf("kill hung ssh sync: %v", err)
				}
				if err := <-doneCh; err != nil {
					t.Logf("wait after kill: %v", err)
				}
				t.Fatalf("timed out waiting for GIT_SSH sync (answered=%d, output=%q)", answered, buf.String())
			case <-time.After(15 * time.Millisecond):
			}
		}
	})

	t.Run("ctrl-c-interrupts-hanging-git-ssh-promptly", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)

		dir := initTestRepo(t)
		runCLI(t, dir, "", "new", "--text", "Hang req", "-m", "add")
		mustGit(t, dir, "remote", "add", "origin", "git@example.invalid:"+bare)

		sshScript := filepath.Join(t.TempDir(), "hang-ssh.sh")
		script := `#!/bin/sh
echo "ssh-started" > /dev/tty
sleep 60
`
		mustWriteFile(t, sshScript, []byte(script), 0755)

		cmd, master, buf := startInPTY(t, binPath, dir, []string{"GIT_SSH=" + sshScript}, "sync")
		if !waitForPTYOutput(t, buf, "ssh-started", 5*time.Second) {
			if err := cmd.Process.Kill(); err != nil {
				t.Errorf("kill hung ssh sync: %v", err)
			}
			if err := cmd.Wait(); err != nil {
				t.Logf("wait after kill: %v", err)
			}
			t.Fatalf("hanging GIT_SSH script did not start: %q", buf.String())
		}

		start := time.Now()
		if _, err := master.Write([]byte{0x03}); err != nil {
			t.Fatalf("send Ctrl-C to PTY: %v", err)
		}
		doneCh := make(chan error, 1)
		go func() { doneCh <- cmd.Wait() }()
		select {
		case err := <-doneCh:
			elapsed := time.Since(start)
			if err == nil {
				t.Fatalf("expected non-zero exit after Ctrl-C, got 0")
			}
			if elapsed > 2*time.Second {
				t.Errorf("shall sync took %v to terminate after Ctrl-C (want <= 2s)", elapsed)
			}
		case <-time.After(3 * time.Second):
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
				t.Errorf("kill hung process group: %v", err)
			}
			if err := <-doneCh; err != nil {
				t.Logf("wait after sigkill: %v", err)
			}
			t.Fatalf("shall sync did not terminate promptly after Ctrl-C (output=%q)", buf.String())
		}
	})
}

// Checks:
// - gnpkkmvmysvpyynj:11c0dbd045c6f965c8a74b3cc32b3274df96ab9b79c38180d370609714d04c33
// - ykxyszswwxvjzwnr:613b3eb4c79e770e24b6eeb1c037ac12c76f0f9ad2c9489736616d23cdc0aad4
// - zzqzppzpmpjpzvxp:0d24f55d98b4d95a8b7743477a5eaf71418586de14630062f0afa29bd422a380
func TestSyncDialogCtrlCActsLikeQuit(t *testing.T) {
	binPath := buildShallBinary(t)

	setupConflict := func(t *testing.T) string {
		t.Helper()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)
		dirA := initTestRepo(t)
		_, newOut, _ := runCLI(t, dirA, "", "new", "--text", "Base", "-m", "base", "--json")
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(newOut), &r)
		id := r.Changed[0].ID
		if code, out, errOut := runCLI(t, dirA, "", "sync", bare); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		dirB := filepath.Join(t.TempDir(), "cloneB")
		if code, out, errOut := runCLI(t, t.TempDir(), "", "clone", bare, dirB); code != 0 {
			t.Fatalf("clone failed: %d %s %s", code, out, errOut)
		}
		setupGitConfig(t, dirB)
		runCLI(t, dirB, "", "modify", id, "--text", "Side B", "-m", "b")
		if code, out, errOut := runCLI(t, dirB, "", "sync"); code != 0 {
			t.Fatalf("sync B failed: %d %s %s", code, out, errOut)
		}
		runCLI(t, dirA, "", "modify", id, "--text", "Side A", "-m", "a")
		return dirA
	}

	t.Run("ctrl-c-on-answer-exits-1", func(t *testing.T) {
		dirA := setupConflict(t)
		cmd, master, buf := startInPTY(t, binPath, dirA, []string{"SHALL_AGENT="}, "sync")
		if !waitForPTYOutput(t, buf, "Choose [m]ine", 5*time.Second) {
			t.Fatalf("did not prompt: %q", buf.String())
		}
		if _, err := master.Write([]byte{0x03}); err != nil {
			t.Fatalf("write Ctrl-C: %v", err)
		}
		err := cmd.Wait()
		if code := exitCodeOf(err); code != 1 {
			t.Fatalf("expected exit 1 on Ctrl-C during answer prompt, got %d (err=%v, out=%q)", code, err, buf.String())
		}
	})

	t.Run("ctrl-c-on-message-after-empty-reprompt-exits-1", func(t *testing.T) {
		dirA := setupConflict(t)
		cmd, master, buf := startInPTY(t, binPath, dirA, []string{"SHALL_AGENT="}, "sync")
		if !waitForPTYOutput(t, buf, "Choose [m]ine", 5*time.Second) {
			t.Fatalf("did not prompt: %q", buf.String())
		}
		// Choose mine, send empty message (must re-prompt), then send Ctrl-C.
		if _, err := io.WriteString(master, "m\n\n"); err != nil {
			t.Fatalf("write m + empty msg: %v", err)
		}
		if !waitForPTYOutput(t, buf, "Reason must not be empty.", 5*time.Second) {
			t.Fatalf("did not re-prompt on empty reason: %q", buf.String())
		}
		if _, err := master.Write([]byte{0x03}); err != nil {
			t.Fatalf("write Ctrl-C: %v", err)
		}
		err := cmd.Wait()
		if code := exitCodeOf(err); code != 1 {
			t.Fatalf("expected exit 1 on Ctrl-C during message prompt, got %d (err=%v, out=%q)", code, err, buf.String())
		}
	})
}
