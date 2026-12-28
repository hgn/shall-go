package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - xptskngzxmppmhyy:a76a85baa061016a4aff9ff2b6d0e9ac1cebdf123f184fbc6efe32132c00395b
// - ptjrhvztzjxtrynx:7497891a1dc848b5b8df2b7165d0555239592b7292d8b90b26ccacc80a31a67e
// - ptvmgkwgjvqyjnqp:f4de2c77bc68ccd80356e4c42366974259a62a2110966a09f092db4194b2d584
// - rjvkpwzpzzrrvvvy:ba9871ed7cc888a4c5a75331e99081063f9c6435ba9234ed7be2968756cb5b85
// - xqxxgjxqthgprgxy:985200e799f8eb03682cb9e27d2c05d2d673f3c3ec361878e7e0d00b11ce7b4f
// - yjvwjkypxzzrnzpq:b283f042ad8c231684c6632946762cd4b36d584ec40d569370329ff7c6265915
func TestClarificationsD69E(t *testing.T) {
	t.Parallel()
	// 1. xptskngzxmppmhyy: plumbing branch refuses a name starting with origin/
	t.Run("plumbing-branch-refuses-origin-prefix", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		code, out, _ := runCLI(t, dir, "", "plumbing", "branch", "origin/feature", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 for branch starting with origin/, got %d: %s", code, out)
		}
		validateJSONSchema(t, "error", []byte(out))
	})

	// 2. ptjrhvztzjxtrynx: default merge commit message for plumbing merge starts with "plumbing merge <branch>"
	t.Run("plumbing-merge-default-commit-message", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		origBranch := mustCurrentBranch(t, dir)
		runCLI(t, dir, "", "new", "--text", "Base req", "-m", "base")
		runCLI(t, dir, "", "plumbing", "branch", "side")
		runCLI(t, dir, "", "new", "--text", "Side req", "-m", "side")
		runCLI(t, dir, "", "plumbing", "branch", origBranch)
		runCLI(t, dir, "", "new", "--text", "Main req", "-m", "main")

		code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
		if code != 0 {
			t.Fatalf("plumbing merge failed: %d %s %s", code, out, errOut)
		}
		logMsg, err := gitx.Run(dir, nil, "log", "-1", "--format=%s")
		if err != nil {
			t.Fatalf("git log: %v", err)
		}
		if !strings.HasPrefix(strings.TrimSpace(logMsg), "plumbing merge side") {
			t.Errorf("expected default commit message starting with 'plumbing merge side', got %q", strings.TrimSpace(logMsg))
		}
	})

	// 3. ptvmgkwgjvqyjnqp: branches fetched by Git count just like branches fetched by shall
	t.Run("git-fetched-branch-works-in-diff-and-merge", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		if _, err := gitx.Run("", nil, "init", "--bare", bare); err != nil {
			t.Fatalf("init bare: %v", err)
		}
		w1 := filepath.Join(t.TempDir(), "w1")
		code, out, errOut := runCLI(t, filepath.Dir(w1), "", "init", w1, "--json")
		if code != 0 {
			t.Fatalf("init w1: %d %s %s", code, out, errOut)
		}
		origBranch := mustCurrentBranch(t, w1)
		runCLI(t, w1, "", "new", "--text", "Initial", "-m", "init")
		mustGit(t, w1, "remote", "add", "origin", bare)
		mustGit(t, w1, "push", "-u", "origin", origBranch)

		w2 := filepath.Join(t.TempDir(), "w2")
		code, out, errOut = runCLI(t, filepath.Dir(w2), "", "clone", bare, w2, "--json")
		if code != 0 {
			t.Fatalf("clone w2: %d %s %s", code, out, errOut)
		}

		// Create a new branch in w1 and push it to origin
		runCLI(t, w1, "", "plumbing", "branch", "remote-feat")
		runCLI(t, w1, "", "new", "--text", "From remote feature", "-m", "feat")
		mustGit(t, w1, "push", "origin", "remote-feat")

		// Fetch using plain Git (NOT shall) in w2
		if _, err := gitx.Run(w2, nil, "fetch", "origin"); err != nil {
			t.Fatalf("git fetch origin: %v", err)
		}

		// shall diff --since-branch origin/remote-feat and bare remote-feat must both work
		code, out, errOut = runCLI(t, w2, "", "diff", "--since-branch", "origin/remote-feat", "--json")
		if code != 0 {
			t.Fatalf("diff --since-branch origin/remote-feat failed: %d %s %s", code, out, errOut)
		}
		code, out, errOut = runCLI(t, w2, "", "diff", "--since-branch", "remote-feat", "--json")
		if code != 0 {
			t.Fatalf("diff --since-branch remote-feat failed: %d %s %s", code, out, errOut)
		}
	})

	// 4. rjvkpwzpzzrrvvvy: shall init in existing Shall repo renews outdated Git hooks without changing files or committing
	t.Run("init-in-existing-repo-renews-outdated-hooks", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		headBefore := mustHeadCommit(t, dir)
		hookPath := filepath.Join(dir, ".git", "hooks", "pre-commit")
		// Write an outdated shall hook (exact earlier version without "terms")
		oldHook := "#!/bin/sh\n# BEGIN SHALL HOOK\nif [ -z \"${SHALL_COMMIT:-}\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n"
		if err := os.WriteFile(hookPath, []byte(oldHook), 0755); err != nil {
			t.Fatalf("write old hook: %v", err)
		}

		code, out, errOut := runCLI(t, dir, "", "init", "--json")
		if code != 0 {
			t.Fatalf("init in existing repo failed: %d %s %s", code, out, errOut)
		}
		headAfter := mustHeadCommit(t, dir)
		if headAfter != headBefore {
			t.Errorf("init in existing repo must not create a commit: before=%s after=%s", headBefore, headAfter)
		}
		data, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatalf("read hook: %v", err)
		}
		if !strings.Contains(string(data), "terms") {
			t.Errorf("expected shall init to renew outdated hook to include terms, got:\n%s", string(data))
		}
	})

	// 5. xqxxgjxqthgprgxy: all commands look for snapshots in the checked-out commit (HEAD), not uncommitted working tree
	t.Run("snapshots-looked-up-in-head-commit", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Snap req", "-m", "add", "--json")
		var nr struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(newOut), &nr)
		id := nr.Changed[0].ID
		_, showOut, _ := runCLI(t, dir, "", "show", id, "--json")
		var sr struct {
			Requirement struct {
				Version string `json:"version"`
			} `json:"requirement"`
		}
		mustUnmarshal(t, []byte(showOut), &sr)
		ver := sr.Requirement.Version

		code, snapOut, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "rel-1", "-m", "snap", "--json")
		if code != 0 {
			t.Fatalf("snapshot new: %d %s %s", code, snapOut, errOut)
		}

		// Delete snapshots/ from working tree (uncommitted) — commands must still find rel-1 in HEAD
		mustRemoveAll(t, filepath.Join(dir, "snapshots"))

		code, out, errOut := runCLI(t, dir, "", "list", "--snapshot", "rel-1", "--json")
		if code != 0 {
			t.Fatalf("list --snapshot rel-1 should find snapshot in HEAD even if deleted in working tree: %d %s %s", code, out, errOut)
		}
		if !strings.Contains(out, id) {
			t.Errorf("expected requirement %s in snapshot list, got: %s", id, out)
		}
		code, out, errOut = runCLI(t, dir, "", "show", id, "--snapshot", "rel-1", "--json")
		if code != 0 {
			t.Fatalf("show --snapshot rel-1 should find snapshot in HEAD: %d %s %s", code, out, errOut)
		}
		code, out, errOut = runCLI(t, dir, "", "diff", "--since-snapshot", "rel-1", "--json")
		if code != 0 {
			t.Fatalf("diff --since-snapshot rel-1 should find snapshot in HEAD: %d %s %s", code, out, errOut)
		}
		code, out, errOut = runCLI(t, dir, "", "outdated", "--snapshot", "rel-1", id+":"+ver, "--json")
		if code != 0 {
			t.Fatalf("outdated --snapshot rel-1 should find snapshot in HEAD: %d %s %s", code, out, errOut)
		}
	})

	// 6. yjvwjkypxzzrnzpq: shall term reports errors of damaged partner terms and still succeeds
	t.Run("term-reports-damaged-partner-term-errors", func(t *testing.T) {
		t.Parallel()
		partner := initTestRepo(t)
		runCLI(t, partner, "", "term", "add", "PartnerTerm", "--description", "From partner.", "-m", "add")
		// Corrupt the partner's term file with an unknown key and commit with --no-verify
		h := core.TermHash("PartnerTerm")
		pTermPath := filepath.Join(partner, "terms", h+".toml")
		orig := mustReadFile(t, pTermPath)
		mustWriteFile(t, pTermPath, append(orig, []byte("\nunknown_key = \"bad\"\n")...), 0644)
		mustGit(t, partner, "add", "-A", "--", "terms")
		mustGit(t, partner, "commit", "--no-verify", "-m", "corrupt partner term")
		mainRepo := initTestRepo(t)
		code, out, errOut := runCLI(t, mainRepo, "", "remote", "add", "partner", partner, "-m", "add partner", "--json")
		if code != 0 {
			t.Fatalf("remote add partner failed: %d %s %s", code, out, errOut)
		}

		code, termOut, errOut := runCLI(t, mainRepo, "", "term", "--json")
		if code != 0 {
			t.Fatalf("shall term must still succeed with damaged partner term, got %d: %s %s", code, termOut, errOut)
		}
		validateJSONSchema(t, "term", []byte(termOut))
		if !strings.Contains(termOut, `"errors"`) || !strings.Contains(termOut, "PartnerTerm") {
			t.Errorf("shall term must report damaged partner term error, got: %s", termOut)
		}
	})
}
