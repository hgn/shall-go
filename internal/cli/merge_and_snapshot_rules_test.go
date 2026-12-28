package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - szjvjtjpkryjmryg:3e2b61b7c8f2af00a76e82d577a546d860d8ebfabfbfd6e4d520285b7fea4448
// - strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a
// - ksgvygwyvmjgrgqp:e5c08b2f13ed1596041c1a38205bfb6bd98b060208b173bfcb52e69250627b3a
// - mvrqrknvrykvzmzh:0493e2a34ca245e237bed3312fb25fdb0a74540967afbf36444ac453aa989174
// - nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b
func TestBuild7SafetyAndJSONRules(t *testing.T) {
	t.Parallel()
	// 1. szjvjtjpkryjmryg:3e2b61b7c8f2af00a76e82d577a546d860d8ebfabfbfd6e4d520285b7fea4448: write command commits ONLY Shall files, leaving staged/unstaged/untracked foreign files untouched
	t.Run("write-command-preserves-staged-foreign-file", func(t *testing.T) {
		dir := initTestRepo(t)
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("v1\n"), 0644)
		_, _ = gitx.Run(dir, nil, "add", "README.md")
		_, _ = gitx.Run(dir, nil, "commit", "-m", "add readme")

		// Stage a change to README.md, leave unstaged change in notes.txt, and an untracked file
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("staged v2\n"), 0644)
		_, _ = gitx.Run(dir, nil, "add", "README.md")
		_ = os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("hi\n"), 0644)

		code, out, errOut := runCLI(t, dir, "", "new", "--text", "Req A", "-m", "add req", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		// README.md must NOT be in the commit created by `shall new`
		changedFiles, _ := gitx.Run(dir, nil, "show", "--name-only", "--format=", "HEAD")
		if strings.Contains(changedFiles, "README.md") {
			t.Fatalf("shall new committed foreign file README.md! files=%s", changedFiles)
		}
		// README.md must still be staged with "staged v2\n"
		staged, _ := gitx.Run(dir, nil, "show", ":README.md")
		if staged != "staged v2\n" {
			t.Fatalf("README.md staged content lost: got %q", staged)
		}
		// untracked.txt must still exist
		if b, err := os.ReadFile(filepath.Join(dir, "untracked.txt")); err != nil || string(b) != "hi\n" {
			t.Fatalf("untracked.txt lost: %q %v", string(b), err)
		}
	})

	// 2. strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a: invalid input -> only message (no errors); repo error (removing used group/label) -> includes errors
	t.Run("error-json-input-vs-repo-errors", func(t *testing.T) {
		dir := initTestRepo(t)
		runCLI(t, dir, "", "group", "add", "g1")
		runCLI(t, dir, "", "label", "add", "l1")
		runCLI(t, dir, "", "new", "--text", "Req", "--group", "g1", "--labels", "l1", "-m", "add")

		// Empty text (invalid in any repository) -> no "errors" key
		code, out, _ := runCLI(t, dir, "", "new", "--text", "", "-m", "empty", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d: %s", code, out)
		}
		validateJSONSchema(t, "error", []byte(out))
		if strings.Contains(out, `"errors"`) {
			t.Errorf("invalid input should not include error.errors: %s", out)
		}

		// Removing a group in use -> MUST include "errors"
		code, out, _ = runCLI(t, dir, "", "group", "remove", "g1", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d: %s", code, out)
		}
		validateJSONSchema(t, "error", []byte(out))
		if !strings.Contains(out, `"errors"`) {
			t.Errorf("removing used group must include error.errors: %s", out)
		}

		// Removing a label in use -> MUST include "errors"
		code, out, _ = runCLI(t, dir, "", "label", "remove", "l1", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d: %s", code, out)
		}
		validateJSONSchema(t, "error", []byte(out))
		if !strings.Contains(out, `"errors"`) {
			t.Errorf("removing used label must include error.errors: %s", out)
		}
	})

	// 3. ksgvygwyvmjgrgqp:e5c08b2f13ed1596041c1a38205bfb6bd98b060208b173bfcb52e69250627b3a: omitted names and finding IDs are sorted ascending in JSON
	t.Run("sorted-omitted-and-finding-ids", func(t *testing.T) {
		dir := initTestRepo(t)
		_, out1, _ := runCLI(t, dir, "", "new", "--text", "Req 1", "--rationale", "why", "-m", "add", "--json")
		var r1 struct {
			Changed []struct{ ID string }
		}
		_ = json.Unmarshal([]byte(out1), &r1)
		id1 := r1.Changed[0].ID

		_, listOut, _ := runCLI(t, dir, "", "list", "--json")
		var lr struct {
			Requirements []struct {
				Omitted []string `json:"omitted"`
			} `json:"requirements"`
		}
		_ = json.Unmarshal([]byte(listOut), &lr)
		if len(lr.Requirements) != 1 || !sort.StringsAreSorted(lr.Requirements[0].Omitted) {
			t.Errorf("omitted not sorted: %+v", lr.Requirements)
		}

		// Create a link cycle to get a multi-ID finding
		_, out2, _ := runCLI(t, dir, "", "new", "--text", "Req 2", "-m", "add", "--json")
		var r2 struct {
			Changed []struct{ ID string }
		}
		_ = json.Unmarshal([]byte(out2), &r2)
		id2 := r2.Changed[0].ID
		runCLI(t, dir, "", "link", id1, "depends-on", id2, "-m", "1->2")
		code, errOut, _ := runCLI(t, dir, "", "link", id2, "depends-on", id1, "-m", "2->1", "--json")
		if code != 2 {
			t.Fatalf("expected cycle failure, got %d: %s", code, errOut)
		}
		var er struct {
			Error struct {
				Errors []struct {
					IDs []string `json:"ids"`
				} `json:"errors"`
			} `json:"error"`
		}
		_ = json.Unmarshal([]byte(errOut), &er)
		for _, f := range er.Error.Errors {
			if !sort.StringsAreSorted(f.IDs) {
				t.Errorf("finding IDs not sorted: %v", f.IDs)
			}
		}
	})

	// 4. mvrqrknvrykvzmzh:0493e2a34ca245e237bed3312fb25fdb0a74540967afbf36444ac453aa989174: clone and plumbing fetch do not output sync-needed
	t.Run("clone-and-plumbing-fetch-no-sync-needed", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "remote.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		src := initTestRepo(t)
		runCLI(t, src, "", "new", "--text", "A", "-m", "a")
		_, _ = gitx.Run(src, nil, "remote", "add", "origin", bare)
		_, brOut, _ := runCLI(t, src, "", "plumbing", "branch", "--json")
		var br struct{ Current string }
		_ = json.Unmarshal([]byte(brOut), &br)
		_, _ = gitx.Run(src, nil, "push", "-u", "origin", br.Current)

		dst := filepath.Join(t.TempDir(), "cloned")
		code, out, _ := runCLI(t, t.TempDir(), "", "clone", bare, dst, "--json")
		if code != 0 {
			t.Fatalf("clone failed: %d %s", code, out)
		}
		if strings.Contains(out, "sync-needed") {
			t.Errorf("clone must not output sync-needed: %s", out)
		}
		// Add a local commit so sync-needed would otherwise be non-nil, then run plumbing fetch
		runCLI(t, dst, "", "new", "--text", "Local", "-m", "local")
		code, out, _ = runCLI(t, dst, "", "plumbing", "fetch", "--json")
		if code != 0 {
			t.Fatalf("plumbing fetch failed: %d %s", code, out)
		}
		if strings.Contains(out, "sync-needed") {
			t.Errorf("plumbing fetch must not output sync-needed: %s", out)
		}
	})

	// 5. nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b: check --history does NOT report history error if HEAD only has its own integrity error
	t.Run("history-no-duplicate-error-when-head-invalid", func(t *testing.T) {
		dir := initTestRepo(t)
		runCLI(t, dir, "", "new", "--text", "Valid", "-m", "add")
		// Break .gitattributes in a commit (nothing missing from ancestors!)
		_ = os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("bad\n"), 0644)
		_, _ = gitx.Run(dir, nil, "add", ".gitattributes")
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "bad gitattributes")

		code, out, _ := runCLI(t, dir, "", "check", "--history", "--json")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d: %s", code, out)
		}
		if strings.Contains(out, `"code":"history"`) {
			t.Errorf("check --history must not report redundant history error when nothing is missing: %s", out)
		}
		if !strings.Contains(out, `"code":"gitattributes"`) {
			t.Errorf("expected gitattributes error: %s", out)
		}
	})
}

// Checks:
// - yprmyrmnvvsgntqw:de3141aba02857035e9c0343c88ddb24a5907a8eac2744d52b7b180fd2607164
// - yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163
// - hjvgxvwqqskhkgrg:8149ea0a94ef5f4feb21ddf0370ad7982e27e91d4be79b56730d473be42ba1eb
// - mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1
// - mjvytzrrqtvxsqhp:ffc791d9426cdbf9ddf55f7b039e22a7757eaa5cd311b531ef5508126b4d64e4
// - mynyxtpsrxjmttmj:7016e931e0038b890e57a90d0ea75465066b85c95a4041f503aee99408b613e4
// - gtpnjzytstjvhhtz:5b7ada49dcb1baad42b6e7fdad4f3e627186c18043d5ec2396dc201a5c022c57
// - kzsgjjxjqjgktzwx:5047d3e78dd25fccf4f2ec4372432d7720869b9306f1bde13706319430cc026c
// - zrzngyqqxpzmpqsn:228b2e475d75837f414b24fbbf1ab04630b5ddeecdc1939666af721d454fa6af
// - sxnzkjvzktvvpnsr:ee1ffe4fe582f42a03abf771be350164c674b72e2013f67eb72ab82f6f9fb9e3
// - tyjxqvtxzhxyvpns:f14116e1571574e6b82c419d5dbffacce2aff50d871ef49b55a620d547a67e18
// - hpjzxypshvmrxzsy:890f749322432a38c9094eb2ac6a08122d986ad687eb35859cbf6d70cd1e2a45
func TestDiffAndOutdatedCommitAndBranchOptions(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	// Create a pre-shall commit? Already initialized; create a branch with a non-shall orphan commit to test hjvgxvwqqskhkgrg:8149ea0a94ef5f4feb21ddf0370ad7982e27e91d4be79b56730d473be42ba1eb
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "A v1", "-m", "a1", "--json")
	var rA struct {
		Changed []struct{ ID, To string }
	}
	_ = json.Unmarshal([]byte(outA), &rA)
	idA, verA1 := rA.Changed[0].ID, rA.Changed[0].To
	c1, _ := gitx.HeadCommit(dir)

	runCLI(t, dir, "", "snapshot", "new", "--name", "s1")
	_, outMod, _ := runCLI(t, dir, "", "modify", idA, "--text", "A v2", "-m", "a2", "--json")
	var rMod struct {
		Changed []struct{ To string }
	}
	_ = json.Unmarshal([]byte(outMod), &rMod)
	verA2 := rMod.Changed[0].To
	c2, _ := gitx.HeadCommit(dir)

	// 1. diff --since-commit c1 --until-commit c2 -> from.commit == c1, to.commit == c2
	code, out, errOut := runCLI(t, dir, "", "diff", "--since-commit", c1, "--until-commit", c2, "--json")
	if code != 0 {
		t.Fatalf("diff --since-commit --until-commit failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	if !strings.Contains(out, `"commit":"`+c1+`"`) || !strings.Contains(out, `"commit":"`+c2+`"`) {
		t.Errorf("expected commit objects in diff JSON: %s", out)
	}

	// 2. diff --since-snapshot s1 --until-commit c2 (snapshot compared with commit)
	code, out, errOut = runCLI(t, dir, "", "diff", "--since-snapshot", "s1", "--until-commit", c2, "--json")
	if code != 0 {
		t.Fatalf("diff snapshot vs commit failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "diff", []byte(out))
	if !strings.Contains(out, `"snapshot":`) || !strings.Contains(out, `"commit":"`+c2+`"`) {
		t.Errorf("expected snapshot and commit objects: %s", out)
	}

	// 3. Reject conflicting or mixed diff options (yqqhpyttzmrvqmgz:76c7a8c8222bcb1e2f19f8750f08e6821389330a9901519c7878c5e8890a4163, mysvssjtspntjzsh:6bf0d217d23eb77792bf31257449acb8f279329aa70d5268f4126e1ae782ada1)
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-snapshot", "s1", "--since-commit", c1); code != 2 {
		t.Errorf("expected exit 2 for both --since-snapshot and --since-commit")
	}
	if code, _, _ := runCLI(t, dir, "", "diff", "--since-snapshot", "s1", idA+":"+verA1, idA+":"+verA2); code != 2 {
		t.Errorf("expected exit 2 combining state option with anchors")
	}

	// 4. outdated --commit c1 -> A:v1 is current, compared-with.commit == c1
	code, out, errOut = runCLI(t, dir, "", "outdated", idA+":"+verA1, "--commit", c1, "--json")
	if code != 0 {
		t.Fatalf("outdated --commit c1 failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "outdated", []byte(out))
	if !strings.Contains(out, `"compared-with":{"commit":"`+c1+`"}`) {
		t.Errorf("expected compared-with.commit=%s, got: %s", c1, out)
	}

	// 5. outdated --branch <current> -> compared-with has key "commit" (hpjzxypshvmrxzsy:890f749322432a38c9094eb2ac6a08122d986ad687eb35859cbf6d70cd1e2a45)
	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)
	code, out, errOut = runCLI(t, dir, "", "outdated", idA+":"+verA2, "--branch", br.Current, "--json")
	if code != 0 {
		t.Fatalf("outdated --branch failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "outdated", []byte(out))
	if !strings.Contains(out, `"compared-with":{"commit":"`+c2+`"}`) {
		t.Errorf("expected compared-with.commit=%s for --branch, got: %s", c2, out)
	}

	// 6. outdated rejects multiple state options (sxnzkjvzktvvpnsr:ee1ffe4fe582f42a03abf771be350164c674b72e2013f67eb72ab82f6f9fb9e3)
	if code, _, _ := runCLI(t, dir, "", "outdated", idA+":"+verA1, "--snapshot", "s1", "--commit", c1); code != 2 {
		t.Errorf("expected exit 2 when combining --snapshot and --commit")
	}

	// 7. Commit without Shall repository fails (hjvgxvwqqskhkgrg:8149ea0a94ef5f4feb21ddf0370ad7982e27e91d4be79b56730d473be42ba1eb)
	emptyTree, _ := gitx.Run(dir, nil, "hash-object", "-t", "tree", "/dev/null")
	nonShallCommit, err := gitx.Run(dir, nil, "commit-tree", strings.TrimSpace(emptyTree), "-m", "no shall")
	if err == nil {
		nonShallCommit = strings.TrimSpace(nonShallCommit)
		if code, _, _ := runCLI(t, dir, "", "diff", "--since-commit", nonShallCommit, "--json"); code != 2 {
			t.Errorf("expected exit 2 for diff --since-commit on non-shall commit")
		}
		if code, _, _ := runCLI(t, dir, "", "outdated", idA+":"+verA1, "--commit", nonShallCommit, "--json"); code != 2 {
			t.Errorf("expected exit 2 for outdated --commit on non-shall commit")
		}
	}
}
