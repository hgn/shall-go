package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// raceRepo is a copy that is about to send one change to an origin, together with a second change
// that the origin can take over while the first one is being sent.
type raceRepo struct {
	bare, dir, branch, other string
}

func setupRace(t *testing.T) raceRepo {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", bare)
	dir := initTestRepo(t)
	mustCLI(t, dir, "new", "--text", "base", "-m", "base")
	mustCLI(t, dir, "sync", bare)

	other := filepath.Join(t.TempDir(), "other")
	mustCLI(t, t.TempDir(), "clone", bare, other)
	setupGitConfig(t, other)
	mustCLI(t, other, "new", "--text", "from elsewhere", "-m", "other")
	mustGit(t, other, "push", "-q", bare, "HEAD:refs/heads/other")
	mustCLI(t, dir, "new", "--text", "from here", "-m", "here")
	return raceRepo{bare: bare, dir: dir, branch: mustCurrentBranch(t, dir), other: mustHeadCommit(t, other)}
}

func mustCLI(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out, errOut := runCLI(t, dir, "", args...)
	if code != 0 {
		t.Fatalf("shall %v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out
}

// preReceive installs a hook at the origin. The script runs outside of the quarantine of the push,
// so that it can change the branch that is being pushed, as a concurrent push does.
func preReceive(t *testing.T, bare, script string) {
	t.Helper()
	head := "#!/bin/sh\nunset GIT_QUARANTINE_PATH GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES\n"
	mustWriteFile(t, filepath.Join(bare, "hooks", "pre-receive"), []byte(head+script), 0755)
}

// Checks:
// - kxghnyxtnytgrwyn:f23f23f8273bc56b17bc7c13266f679c0bbc25c53e9afd87d701d42a645f7a0b
func TestSyncStartsOverWhenOriginMoved(t *testing.T) {
	t.Parallel()

	// Git refuses with "incorrect old value provided" or "failed to update ref" here, not with
	// "non-fast-forward".
	t.Run("whatever git says", func(t *testing.T) {
		t.Parallel()
		r := setupRace(t)
		marker := filepath.ToSlash(filepath.Join(r.bare, "raced"))
		preReceive(t, r.bare, "[ -f '"+marker+"' ] && exit 0\ntouch '"+marker+"'\n"+
			"git update-ref refs/heads/"+r.branch+" "+r.other+"\n")

		out := mustCLI(t, r.dir, "sync", "--json")
		var res struct{ Received, Sent int }
		mustUnmarshal(t, []byte(out), &res)
		if res.Received != 1 || res.Sent == 0 {
			t.Errorf("expected 1 received and something sent: %s", out)
		}
		list := mustCLI(t, r.dir, "list", "--json")
		if !strings.Contains(list, "from here") || !strings.Contains(list, "from elsewhere") {
			t.Errorf("a requirement is missing: %s", list)
		}
	})

	t.Run("refused and origin unchanged", func(t *testing.T) {
		t.Parallel()
		r := setupRace(t)
		preReceive(t, r.bare, "echo 'not allowed here' >&2\nexit 1\n")

		code, out, _ := runCLI(t, r.dir, "", "sync", "--json")
		if code != 2 || !strings.Contains(out, "not allowed here") {
			t.Errorf("expected exit 2 with the reason of the refusal, got %d: %s", code, out)
		}
	})

	t.Run("refused while the origin keeps moving", func(t *testing.T) {
		t.Parallel()
		r := setupRace(t)
		runs := filepath.ToSlash(filepath.Join(r.bare, "runs"))
		preReceive(t, r.bare, "echo run >>'"+runs+"'\n"+
			"tip=$(git rev-parse refs/heads/"+r.branch+")\n"+
			"new=$(git -c user.name=h -c user.email=h@example.org commit-tree -p $tip -m moved $tip^{tree})\n"+
			"git update-ref refs/heads/"+r.branch+" $new\n"+
			"echo 'not allowed here' >&2\nexit 1\n")

		code, out := runSyncLimited(t, r.dir, 5)
		if code != 2 || !strings.Contains(out, "not allowed here") {
			t.Errorf("expected exit 2 with the reason of the refusal, got %d: %s", code, out)
		}
		if n := strings.Count(string(mustReadFile(t, runs)), "run"); n != 5 {
			t.Errorf("expected 5 attempts, got %d", n)
		}
	})

	// The decision is part of the merge of the first attempt, the second one has nothing to decide.
	t.Run("after a decision", func(t *testing.T) {
		t.Parallel()
		r := setupRace(t)
		var created struct{ Changed []struct{ ID string } }
		mustUnmarshal(t, []byte(mustCLI(t, r.dir, "new", "--text", "both", "-m", "both", "--json")), &created)
		id := created.Changed[0].ID
		mustCLI(t, r.dir, "sync")
		other := filepath.Join(t.TempDir(), "second")
		mustCLI(t, t.TempDir(), "clone", r.bare, other)
		setupGitConfig(t, other)
		mustCLI(t, other, "modify", id, "--rationale", "theirs", "-m", "theirs")
		mustCLI(t, other, "sync")
		mustCLI(t, other, "new", "--text", "later", "-m", "later")
		mustGit(t, other, "push", "-q", r.bare, "HEAD:refs/heads/later")
		mustCLI(t, r.dir, "modify", id, "--rationale", "mine", "-m", "mine")

		// The conflict has to be seen before it can be decided.
		if code, out, _ := runCLI(t, r.dir, "", "sync", "--json"); code != 1 {
			t.Fatalf("expected the conflict, got %d: %s", code, out)
		}
		marker := filepath.ToSlash(filepath.Join(r.bare, "raced"))
		preReceive(t, r.bare, "[ -f '"+marker+"' ] && exit 0\ntouch '"+marker+"'\n"+
			"git update-ref refs/heads/"+r.branch+" "+mustHeadCommit(t, other)+"\n")

		mustCLI(t, r.dir, "sync", "--theirs", id, "-m", "decided", "--json")
		list := mustCLI(t, r.dir, "list", "--json", "--full")
		if !strings.Contains(list, "later") || !strings.Contains(list, `"rationale":"theirs"`) {
			t.Errorf("expected the decision and the later change: %s", list)
		}
	})
}

func runSyncLimited(t *testing.T, dir string, attempts int) (int, string) {
	t.Helper()
	var stdout bytes.Buffer
	app := &App{
		WorkDir:      dir,
		Stdin:        strings.NewReader(""),
		Stdout:       &stdout,
		Stderr:       &stdout,
		syncAttempts: attempts,
	}
	return app.Run([]string{"sync", "--json"}), stdout.String()
}
