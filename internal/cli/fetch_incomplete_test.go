package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// partnerRepo creates a repository with one requirement that uses the given partners.
func partnerRepo(t *testing.T, root, name string, partners ...string) {
	t.Helper()
	dir := filepath.Join(root, name)
	mustCLI(t, root, "init", name)
	mustCLI(t, dir, "new", "--text", name, "-m", "add")
	for _, p := range partners {
		mustCLI(t, dir, "remote", "add", p, "../"+p, "-m", "partner")
	}
}

// Checks:
// - wqqrtnsgmmphzjqj:76e569041bfe3688157d70de460eb8b845c07fa125a698d443e51678a19c9bec
func TestPlumbingFetchFailsWhilePartnersAreIncomplete(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	partnerRepo(t, root, "deep")
	partnerRepo(t, root, "near", "deep")
	partnerRepo(t, root, "other")
	partnerRepo(t, root, "main", "near", "other")
	dir := filepath.Join(root, "main")
	mustGit(t, root, "clone", "-q", "main", "copy")
	copyDir := filepath.Join(root, "copy")

	fails := func(t *testing.T, want, not string) {
		t.Helper()
		code, out, errOut := runCLI(t, copyDir, "", "plumbing", "fetch")
		if code != 2 {
			t.Fatalf("exit %d: %s%s", code, out, errOut)
		}
		for _, text := range []string{out, errOut} {
			if !strings.Contains(text, want) || strings.Contains(text, not) {
				t.Fatalf("output should name %q and not %q: %s", want, not, text)
			}
		}
	}
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("partner of a partner cannot be fetched", func(t *testing.T) {
		move("deep", "away")
		fails(t, `"deep"`, `"near"`)
		// What could be fetched is there.
		code, out, _ := runCLI(t, copyDir, "", "check")
		if code != 1 || strings.Contains(out, "other") {
			t.Errorf("exit %d: %s", code, out)
		}
		move("away", "deep")
	})
	mustCLI(t, copyDir, "plumbing", "fetch")

	t.Run("present but cannot be fetched", func(t *testing.T) {
		move("near", "away")
		fails(t, `"near"`, `"other"`)
		move("away", "near")
	})

	t.Run("commit is missing", func(t *testing.T) {
		mustCLI(t, filepath.Join(root, "other"), "new", "--text", "two", "-m", "two")
		mustCLI(t, dir, "remote", "update", "other", "-m", "follow")
		mustGit(t, copyDir, "pull", "-q", "--ff-only")
		mustGit(t, filepath.Join(root, "other"), "reset", "-q", "--hard", "HEAD~1")
		// a clone of a local repository would take the objects that no branch leads to
		mustGit(t, filepath.Join(root, "other"), "reflog", "expire", "--expire=now", "--all")
		mustGit(t, filepath.Join(root, "other"), "gc", "-q", "--prune=now")
		if err := os.RemoveAll(filepath.Join(copyDir, ".git", "shall", "partners")); err != nil {
			t.Fatal(err)
		}
		fails(t, `"other"`, `"near"`)
	})

	// Only a snapshot still uses it, so the checked-out state has all it needs.
	t.Run("partner of a snapshot is gone", func(t *testing.T) {
		mustCLI(t, dir, "remote", "add", "old", "../deep", "-m", "partner")
		mustCLI(t, dir, "snapshot", "new", "--name", "then")
		mustCLI(t, dir, "remote", "remove", "old", "-m", "gone")
		mustCLI(t, dir, "remote", "remove", "near", "-m", "gone")
		mustCLI(t, dir, "remote", "remove", "other", "-m", "gone")
		mustGit(t, copyDir, "pull", "-q", "--ff-only")
		move("deep", "away")
		mustCLI(t, copyDir, "plumbing", "fetch")
	})
}

// Checks:
// - gszhwrpzqpvkpnxp:2837439b7cf0ba121fa05f52b98580b6fa9872cdc01e98f47855613acf5e0e8a
func TestPlumbingFetchNoticesWhatOnlySnapshotsLack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	partnerRepo(t, root, "near")
	partnerRepo(t, root, "main", "near")
	near, dir := filepath.Join(root, "near"), filepath.Join(root, "main")
	mustCLI(t, near, "new", "--text", "two", "-m", "two")
	mustCLI(t, dir, "remote", "update", "near", "-m", "follow")
	mustCLI(t, dir, "snapshot", "new", "--name", "then")
	// the branch is rewound, the commit of the snapshot is gone
	mustGit(t, near, "reset", "-q", "--hard", "HEAD~1")
	mustGit(t, near, "reflog", "expire", "--expire=now", "--all")
	mustGit(t, near, "gc", "-q", "--prune=now")
	mustCLI(t, dir, "remote", "update", "near", "--accept-rewritten", "-m", "rewound")
	mustGit(t, root, "clone", "-q", "main", "copy")

	code, out, errOut := runCLI(t, filepath.Join(root, "copy"), "", "plumbing", "fetch", "--json")
	var res struct {
		Notices []struct{ Code, Message string }
	}
	mustUnmarshal(t, []byte(out), &res)
	if code != 0 || len(res.Notices) != 1 || res.Notices[0].Code != "remote-unreachable" ||
		!strings.Contains(res.Notices[0].Message, `"near"`) {
		t.Errorf("exit %d: %s%s", code, out, errOut)
	}
}
