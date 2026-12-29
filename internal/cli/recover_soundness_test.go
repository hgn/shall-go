package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// A merge that silently drops what the other side brought is unsound. recover --history must not
// commit an older state on top of it that still lacks what the dropped side contains.
//
// Checks:
// - ynwkzqkxmprhggyv:225478d7734c9555660459e69d88538459c2d1dedf40bc6189b362b9cffd04da
// - ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0
func TestRecoverHistoryRefusesToLeaveAMergedSideBehind(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, dir, id string){
		"a requirement": func(t *testing.T, dir, _ string) {
			mustCLI(t, dir, "new", "--text", "from the side", "-m", "side")
		},
		"a log entry": func(t *testing.T, dir, id string) {
			mustCLI(t, dir, "modify", id, "--text", "changed on the side", "-m", "side")
		},
		"a term": func(t *testing.T, dir, _ string) {
			mustCLI(t, dir, "term", "add", "widget", "--description", "A thing.", "-m", "side")
		},
		"a term log entry": func(t *testing.T, dir, _ string) {
			mustCLI(t, dir, "term", "modify", "base term", "--description", "Changed.", "-m", "side")
		},
		"a snapshot": func(t *testing.T, dir, _ string) {
			mustCLI(t, dir, "snapshot", "new", "--name", "side", "-m", "side")
		},
	}
	for name, onSide := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			var res struct{ Changed []struct{ ID string } }
			added := mustCLI(t, dir, "new", "--text", "base", "-m", "add", "--json")
			mustUnmarshal(t, []byte(added), &res)
			mustCLI(t, dir, "term", "add", "base term", "--description", "Known.", "-m", "term")
			main := mustCurrentBranch(t, dir)
			mustGit(t, dir, "checkout", "-q", "-b", "side")
			onSide(t, dir, res.Changed[0].ID)
			mustGit(t, dir, "checkout", "-q", main)
			mustGit(t, dir, "merge", "--no-ff", "--no-commit", "-s", "ours", "side")
			commitWithoutRequirements(t, dir)
			// an edit that --discard would throw away, and a file that is staged
			mustWriteFile(t, filepath.Join(dir, "shall.index"), []byte("edited\n"), 0644)
			mustWriteFile(t, filepath.Join(dir, "notes.txt"), []byte("notes\n"), 0644)
			mustGit(t, dir, "add", "notes.txt")
			state := func() string {
				return mustHeadCommit(t, dir) + "\n" +
					mustGit(t, dir, "status", "--porcelain", "-uall") +
					mustGit(t, dir, "ls-files", "--stage") +
					string(mustReadFile(t, filepath.Join(dir, "shall.index")))
			}
			before := state()

			code, out, errOut := runCLI(t, dir, "", "recover", "--history", "--discard")
			if code != 2 || !strings.Contains(errOut, "would still not be sound") {
				t.Errorf("want a refusal, got exit %d\n%s%s", code, out, errOut)
			}
			if after := state(); after != before {
				t.Errorf("repository changed from\n%s\nto\n%s", before, after)
			}
		})
	}
}

// A merged side that holds nothing beyond the restored state is no reason to refuse.
//
// Checks:
// - ynwkzqkxmprhggyv:225478d7734c9555660459e69d88538459c2d1dedf40bc6189b362b9cffd04da
// - pmjxnyvskzqrpsry:d5323d023749b1e6f5303227729bad4074a5ada9420204bcdd6f4e82cceda547
func TestRecoverHistoryAcceptsASideThatLosesNothing(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	var res struct{ Changed []struct{ ID string } }
	added := mustCLI(t, dir, "new", "--text", "base", "-m", "add", "--json")
	mustUnmarshal(t, []byte(added), &res)
	main := mustCurrentBranch(t, dir)
	mustGit(t, dir, "checkout", "-q", "-b", "side")
	mustWriteFile(t, filepath.Join(dir, "notes.txt"), []byte("side\n"), 0644)
	mustGit(t, dir, "add", "notes.txt")
	mustGit(t, dir, "commit", "-q", "-m", "notes")
	mustGit(t, dir, "checkout", "-q", main)
	mustGit(t, dir, "merge", "--no-ff", "--no-commit", "side")
	commitWithoutRequirements(t, dir)

	mustCLI(t, dir, "recover", "--history")
	out := mustCLI(t, dir, "show", res.Changed[0].ID, "--json")
	if !strings.Contains(out, `"text":"base"`) {
		t.Errorf("requirement not restored: %s", out)
	}
	mustCLI(t, dir, "check", "--history")
}

// commitWithoutRequirements concludes a merge with a result that has lost all requirements, so that
// recover has something to restore and would commit it if nothing stopped it.
func commitWithoutRequirements(t *testing.T, dir string) {
	t.Helper()
	mustGit(t, dir, "rm", "-q", "-r", "requirements")
	mustWriteFile(t, filepath.Join(dir, "shall.index"), nil, 0644)
	mustGit(t, dir, "add", "shall.index")
	mustGit(t, dir, "commit", "--no-verify", "-q", "-m", "drop the requirements")
}
