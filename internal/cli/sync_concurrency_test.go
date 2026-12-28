package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - hjqmsktynsymtpwm:27ba0978dbe5d6e297f6914cb68b10f1ee4d4d2f2d8160a011298b305d79189c
// - pqstrnpryqytnsrp:d9dad8f703d8a2df32a98fd8fa4120eec4178746796c48fd314877a48221190c
// - kxghnyxtnytgrwyn:f23f23f8273bc56b17bc7c13266f679c0bbc25c53e9afd87d701d42a645f7a0b
// - gqjszpqzsszpswxq:deebc8e2a51a317106fd402106095047e5206cb7803fbe2e6c91831376e1984e
func TestConcurrentSyncAndPushFailureScenarios(t *testing.T) {
	t.Parallel()
	// 1. Push failure keeps finished merge locally, next sync sends it (hjqmsktynsymtpwm, pqstrnpryqytnsrp)
	t.Run("push-failure-keeps-merge-and-next-sync-sends", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)

		dirA := initTestRepo(t)
		runCLI(t, dirA, "", "new", "--text", "Base", "-m", "base")
		runCLI(t, dirA, "", "sync", bare)

		dirB := filepath.Join(t.TempDir(), "cloneB")
		runCLI(t, t.TempDir(), "", "clone", bare, dirB)
		mustGit(t, dirB, "config", "user.name", "B")
		mustGit(t, dirB, "config", "user.email", "b@example.com")
		runCLI(t, dirB, "", "new", "--text", "From B", "-m", "b")
		runCLI(t, dirB, "", "sync")

		runCLI(t, dirA, "", "new", "--text", "From A", "-m", "a")
		headBefore := mustHeadCommit(t, dirA)

		// Install a pre-receive hook on bare that rejects push
		hookPath := filepath.Join(bare, "hooks", "pre-receive")
		mustWriteFile(t, hookPath, []byte("#!/bin/sh\necho 'rejecting push' >&2\nexit 1\n"), 0755)

		code, out, _ := runCLI(t, dirA, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 when push is rejected, got %d: %s", code, out)
		}
		// Merge commit MUST be kept locally on dirA
		headAfter := mustHeadCommit(t, dirA)
		if headAfter == headBefore {
			t.Fatalf("finished merge was not kept locally after push failure")
		}
		_, listOut, _ := runCLI(t, dirA, "", "list", "--json")
		if !strings.Contains(listOut, "From A") || !strings.Contains(listOut, "From B") {
			t.Errorf("kept merge missing requirements: %s", listOut)
		}

		// Remove hook and sync again -> sends the kept merge
		mustRemove(t, hookPath)
		code, out, errOut := runCLI(t, dirA, "", "sync", "--json")
		if code != 0 {
			t.Fatalf("second sync failed: %d %s %s", code, out, errOut)
		}
		if !strings.Contains(out, `"sent":2`) && !strings.Contains(out, `"sent":1`) {
			t.Errorf("expected sent > 0 on retry sync: %s", out)
		}
	})

	// 2. Origin changes before push -> sync retries and succeeds (kxghnyxtnytgrwyn)
	t.Run("origin-changes-before-push-retries", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)

		dirA := initTestRepo(t)
		runCLI(t, dirA, "", "new", "--text", "Base", "-m", "base")
		runCLI(t, dirA, "", "sync", bare)
		_, brOut, _ := runCLI(t, dirA, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		mustUnmarshal(t, []byte(brOut), &br)

		// Clone C makes a commit and pushes to a staging ref in bare so pre-receive can fast-forward branch once
		dirC := filepath.Join(t.TempDir(), "cloneC")
		runCLI(t, t.TempDir(), "", "clone", bare, dirC)
		mustGit(t, dirC, "config", "user.name", "C")
		mustGit(t, dirC, "config", "user.email", "c@example.com")
		if code, out, errOut := runCLI(t, dirC, "", "new", "--text", "From C", "-m", "c", "--json"); code != 0 {
			t.Fatalf("new C failed: %d %s %s", code, out, errOut)
		}
		cHead, err := gitx.HeadCommit(dirC)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := gitx.Run(dirC, nil, "push", bare, "HEAD:refs/tmp/c-commit"); err != nil {
			t.Fatalf("push C tmp ref failed: %v", err)
		}

		runCLI(t, dirA, "", "new", "--text", "From A", "-m", "a")

		// Pre-receive hook: on first push, advance refs/heads/<br> to cHead and exit 1 with "non-fast-forward"
		marker := filepath.Join(bare, "raced-once")
		markerSh := filepath.ToSlash(marker)
		hookPath := filepath.Join(bare, "hooks", "pre-receive")
		hookScript := "#!/bin/sh\n" +
			"if [ ! -f \"" + markerSh + "\" ]; then\n" +
			"  touch \"" + markerSh + "\"\n" +
			"  unset GIT_QUARANTINE_PATH\n" +
			"  git update-ref refs/heads/" + br.Current + " " + cHead + "\n" +
			"  echo 'non-fast-forward' >&2\n" +
			"  exit 1\n" +
			"fi\n" +
			"exit 0\n"
		if err := os.WriteFile(hookPath, []byte(hookScript), 0755); err != nil {
			t.Fatal(err)
		}

		code, out, errOut := runCLI(t, dirA, "", "sync", "--json")
		if code != 0 {
			t.Fatalf("expected sync retry to succeed, got %d: out=%s err=%s", code, out, errOut)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("pre-receive hook did not run: %v", err)
		}
		_, listOut, _ := runCLI(t, dirA, "", "list", "--json")
		if !strings.Contains(listOut, "From A") || !strings.Contains(listOut, "From C") {
			t.Errorf("retried sync missing From A or From C: %s", listOut)
		}
	})

	// 3. Other write commands do not wait while interactive sync waits for answer;
	//    if one changes a requirement in conflict, sync fails and discards decisions (gqjszpqzsszpswxq)
	t.Run("concurrent-write-during-interactive-sync", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)

		dirA := initTestRepo(t)
		_, newOut, _ := runCLI(t, dirA, "", "new", "--text", "Base", "-m", "base", "--json")
		var r struct {
			Changed []struct{ ID string }
		}
		mustUnmarshal(t, []byte(newOut), &r)
		id := r.Changed[0].ID
		runCLI(t, dirA, "", "sync", bare)

		dirB := filepath.Join(t.TempDir(), "cloneB")
		runCLI(t, t.TempDir(), "", "clone", bare, dirB)
		mustGit(t, dirB, "config", "user.name", "B")
		mustGit(t, dirB, "config", "user.email", "b@example.com")
		runCLI(t, dirB, "", "modify", id, "--text", "Side B", "-m", "b")
		runCLI(t, dirB, "", "sync")

		runCLI(t, dirA, "", "modify", id, "--text", "Side A", "-m", "a")

		master, slave := openPTY(t)
		var outBuf safeBuffer
		var errBuf bytes.Buffer
		app := &App{
			WorkDir: dirA,
			Stdin:   slave,
			Stdout:  slave,
			Stderr:  &errBuf,
		}

		readDone := make(chan struct{})
		go func() {
			defer close(readDone)
			tmp := make([]byte, 4096)
			for {
				n, err := master.Read(tmp)
				if n > 0 {
					appendSafeBuffer(&outBuf, tmp[:n])
				}
				if err != nil {
					break
				}
			}
		}()

		doneCh := make(chan int, 1)
		go func() {
			code := app.Run([]string{"sync"})
			closeIgnoreErr(slave)
			doneCh <- code
		}()

		// Wait until interactive prompt appears (lock has been released!)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if strings.Contains(outBuf.String(), "Choose [m]ine") {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !strings.Contains(outBuf.String(), "Choose [m]ine") {
			closeIgnoreErr(master)
			<-readDone
			t.Fatalf("interactive sync did not prompt in time: out=%q err=%q", outBuf.String(), errBuf.String())
		}

		// Concurrent write command must NOT block and must succeed
		cCode, cOut, cErr := runCLI(t, dirA, "", "modify", id, "--text", "Concurrent edit", "-m", "concurrent", "--json")
		if cCode != 0 {
			closeIgnoreErr(master)
			<-readDone
			t.Fatalf("concurrent modify failed: %d %s %s", cCode, cOut, cErr)
		}

		// Now answer the interactive sync prompt
		if _, err := master.Write([]byte("m\nmy decision\n")); err != nil {
			t.Fatalf("write prompt reply: %v", err)
		}

		syncCode := <-doneCh
		<-readDone
		if syncCode != 2 {
			t.Fatalf("expected interactive sync to fail with exit 2 after concurrent write, got %d: out=%s err=%s", syncCode, outBuf.String(), errBuf.String())
		}
		_, showOut, _ := runCLI(t, dirA, "", "show", id, "--json")
		if !strings.Contains(showOut, "Concurrent edit") {
			t.Errorf("concurrent edit was lost: %s", showOut)
		}
	})
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// Checks:
// - grjmxsxskwqmwmpj:ee8c03ceb67bd043caadc1b2469e4140891272acd83cf1e4ebd24942df21817d
// - vjmpvzymgwmypswv:5e248095edfea3d6808a162713a4ebce7b781e84c2c72a930f56a94927bf4870
func TestNewReqIDFormatAndUniqueness(t *testing.T) {
	t.Parallel()
	partner := initTestRepo(t)
	_, pOut, _ := runCLI(t, partner, "", "new", "--text", "Partner req", "-m", "p", "--json")
	var pr struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(pOut), &pr)
	partnerID := pr.Changed[0].ID
	if !core.IsValidReqID(core.StripReqIDPrefix(partnerID)) {
		t.Fatalf("partner req ID %q is not a valid 16-letter ID", partnerID)
	}

	dir := initTestRepo(t)
	runCLI(t, dir, "", "remote", "add", "up", partner)
	seen := map[string]bool{partnerID: true}
	for i := 0; i < 10; i++ {
		code, out, errOut := runCLI(t, dir, "", "new", "--text", "Req", "-m", "add", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var r struct {
			Changed []struct{ ID string }
		}
		mustUnmarshal(t, []byte(out), &r)
		id := r.Changed[0].ID
		if !core.IsValidReqID(core.StripReqIDPrefix(id)) {
			t.Fatalf("generated ID %q is not valid 16-letter ID", id)
		}
		if seen[id] {
			t.Fatalf("duplicate ID generated: %s", id)
		}
		seen[id] = true
	}
}
