package cli

import (
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

// crosswise builds two branches that have each merged the other, so that they have two best common
// ancestors. The dates decide which of the two git merge-base names first. before runs on each
// branch ahead of the crossing.
func crosswise(t *testing.T, firstDate, secondDate string, before func(dir, branch string)) (dir, ours string) {
	t.Helper()
	dir = initTestRepo(t)
	ours = mustCurrentBranch(t, dir)
	mustCLI(t, dir, "plumbing", "branch", "b")
	at := func(branch, date string) {
		mustCLI(t, dir, "plumbing", "branch", branch)
		before(dir, branch)
		mustGit(t, dir, "commit", "-q", "--amend", "--no-edit", "--date", date, "--no-verify")
		redate(t, dir, date)
		mustCLI(t, dir, "plumbing", "branch", "old-"+branch)
	}
	at(ours, firstDate)
	at("b", secondDate)
	mustCLI(t, dir, "plumbing", "branch", ours)
	mustCLI(t, dir, "plumbing", "merge", "old-b")
	mustCLI(t, dir, "plumbing", "branch", "b")
	mustCLI(t, dir, "plumbing", "merge", "old-"+ours)
	mustCLI(t, dir, "plumbing", "branch", ours)
	if n := len(strings.Fields(mustGit(t, dir, "merge-base", "--all", ours, "b"))); n != 2 {
		t.Fatalf("expected 2 best common ancestors, got %d", n)
	}
	return dir, ours
}

// redate sets the committer date of HEAD, by which Git orders common ancestors.
func redate(t *testing.T, dir, date string) {
	t.Helper()
	tree := strings.TrimSpace(mustGit(t, dir, "rev-parse", "HEAD^{tree}"))
	parent := strings.TrimSpace(mustGit(t, dir, "rev-parse", "HEAD^"))
	out, err := gitx.Run(dir, []string{"GIT_COMMITTER_DATE=" + date, "GIT_AUTHOR_DATE=" + date},
		"commit-tree", tree, "-p", parent, "-m", "dated")
	if err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "reset", "-q", "--hard", strings.TrimSpace(out))
}

const earlier, later = "2040-01-01T10:00:00Z", "2040-01-01T11:00:00Z"

// Checks:
// - trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71
// - hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e
func TestMergeWithSeveralCommonAncestors(t *testing.T) {
	t.Parallel()
	for name, dates := range map[string][2]string{"own first": {later, earlier}, "other first": {earlier, later}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// every branch declares something before the crossing
			dir, ours := crosswise(t, dates[0], dates[1], func(dir, branch string) {
				mustCLI(t, dir, "group", "add", "g-"+branch)
				mustCLI(t, dir, "label", "add", "l-"+branch)
				mustCLI(t, dir, "field", "add", "x-"+branch, "--type", "string", "--default", "d")
			})
			// afterwards only the other branch takes these declarations away again
			mustCLI(t, dir, "plumbing", "branch", "b")
			for _, branch := range []string{ours, "b"} {
				mustCLI(t, dir, "group", "remove", "g-"+branch)
				mustCLI(t, dir, "label", "remove", "l-"+branch)
				mustCLI(t, dir, "field", "remove", "x-"+branch)
			}
			mustCLI(t, dir, "plumbing", "branch", ours)
			mustCLI(t, dir, "group", "add", "own")
			mustCLI(t, dir, "plumbing", "merge", "b")

			for _, kind := range []string{"group", "label", "field"} {
				if out := mustCLI(t, dir, kind, "--json"); strings.Contains(out, "-b") || strings.Contains(out, "-"+ours) {
					t.Errorf("removed %s is back: %s", kind, out)
				}
			}
			mustCLI(t, dir, "check", "--history")
		})
	}
}

// Checks:
// - trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71
func TestOneSidedChangeWithSeveralCommonAncestors(t *testing.T) {
	t.Parallel()
	for name, dates := range map[string][2]string{"own first": {later, earlier}, "other first": {earlier, later}} {
		for _, changer := range []string{"ours", "theirs"} {
			t.Run(name+", changed by "+changer, func(t *testing.T) {
				t.Parallel()
				ids := map[string]string{}
				dir, ours := crosswise(t, dates[0], dates[1], func(dir, branch string) {
					var res struct{ Changed []struct{ ID string } }
					mustUnmarshal(t, []byte(mustCLI(t, dir, "new", "--text", branch, "-m", "add", "--json")), &res)
					ids[branch] = res.Changed[0].ID
				})
				// both branches know both requirements, one of them goes on with each
				branch := ours
				if changer == "theirs" {
					branch = "b"
				}
				mustCLI(t, dir, "plumbing", "branch", branch)
				for _, id := range ids {
					mustCLI(t, dir, "modify", id, "--rationale", "went on", "-m", "m")
				}
				mustCLI(t, dir, "plumbing", "branch", ours)
				mustCLI(t, dir, "new", "--text", "own work", "-m", "m")

				mustCLI(t, dir, "plumbing", "merge", "b")

				for _, id := range ids {
					if show := mustCLI(t, dir, "show", id, "--full", "--json"); !strings.Contains(show, "went on") {
						t.Errorf("the change is lost: %s", show)
					}
				}
				mustCLI(t, dir, "check", "--history")
			})
		}
	}
}
