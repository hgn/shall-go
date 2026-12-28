package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - hnqqpnyhykgtqrnq:ba2bb9c8a197d1934e93e24deddc0a3c8ba9e7a160d88b3114f1545212c897d3
// - pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57
func TestSyncRefusesMissingTermOrTermLogEntry157765e1(t *testing.T) {
	t.Parallel()
	t.Run("local-deleted-term-not-sent", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Widget", "--description", "A widget.", "-m", "add widget")
		if code, out, errOut := runCLI(t, dir, "", "sync", bare, "--json"); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		originBefore := mustGit(t, bare, "rev-parse", "HEAD")

		// Locally delete the term file and commit with --no-verify (valid on its own, unsound in history!)
		h := core.TermHash("Widget")
		mustRemove(t, filepath.Join(dir, "terms", h+".toml"))
		mustGit(t, dir, "add", "-A", "--", "terms")
		mustGit(t, dir, "commit", "--no-verify", "-m", "delete widget")

		code, out, _ := runCLI(t, dir, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing to send missing term, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"Widget"`) {
			t.Errorf("expected history error naming Widget, got: %s", out)
		}
		originAfter := mustGit(t, bare, "rev-parse", "HEAD")
		if strings.TrimSpace(originAfter) != strings.TrimSpace(originBefore) {
			t.Errorf("origin was updated despite missing term!")
		}
	})

	t.Run("local-dropped-term-log-entry-not-sent", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Gadget", "--description", "v1.", "-m", "v1")
		runCLI(t, dir, "", "term", "modify", "Gadget", "--description", "v2.", "-m", "v2")
		if code, out, errOut := runCLI(t, dir, "", "sync", bare, "--json"); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		originBefore := mustGit(t, bare, "rev-parse", "HEAD")

		// Locally revert term file to v1 (dropping the v2 log entry, valid on its own, unsound in history!)
		h := core.TermHash("Gadget")
		mustGit(t, dir, "checkout", "HEAD~1", "--", "terms/"+h+".toml")
		mustGit(t, dir, "commit", "--no-verify", "-m", "drop v2 term log entry")

		code, out, _ := runCLI(t, dir, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing to send dropped term log entry, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"Gadget"`) {
			t.Errorf("expected history error naming Gadget, got: %s", out)
		}
		originAfter := mustGit(t, bare, "rev-parse", "HEAD")
		if strings.TrimSpace(originAfter) != strings.TrimSpace(originBefore) {
			t.Errorf("origin was updated despite dropped term log entry!")
		}
	})

	t.Run("remote-deleted-term-not-taken-over", func(t *testing.T) {
		t.Parallel()
		bare := filepath.Join(t.TempDir(), "origin.git")
		mustGit(t, "", "init", "--bare", bare)
		dirA := initTestRepo(t)
		runCLI(t, dirA, "", "term", "add", "Gizmo", "--description", "A gizmo.", "-m", "add gizmo")
		runCLI(t, dirA, "", "sync", bare)

		dirB := filepath.Join(t.TempDir(), "cloneB")
		runCLI(t, t.TempDir(), "", "clone", bare, dirB)
		mustGit(t, dirB, "config", "user.name", "B")
		mustGit(t, dirB, "config", "user.email", "b@example.com")

		// B tampers and pushes directly via git to bare
		h := core.TermHash("Gizmo")
		mustRemove(t, filepath.Join(dirB, "terms", h+".toml"))
		mustGit(t, dirB, "add", "-A", "--", "terms")
		mustGit(t, dirB, "commit", "--no-verify", "-m", "delete gizmo")
		mustGit(t, dirB, "push", "origin", "HEAD")

		headBefore := mustHeadCommit(t, dirA)
		code, out, _ := runCLI(t, dirA, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing remote missing term, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, dirA)
		if headAfter != headBefore {
			t.Errorf("dirA HEAD changed on unsound remote sync")
		}
	})
	_ = json.Unmarshal
}

// Checks:
// - strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a
func TestErrorIncludesFindingsForInvalidResultingRepo9a8a674a(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "a:b")
	_, out, _ := runCLI(t, dir, "", "new", "--text", "Req", "-m", "add", "--json")
	var r struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(out), &r)
	id := r.Changed[0].ID

	cases := []struct {
		name string
		args []string
		code string
	}{
		{"new-undeclared-group", []string{"new", "--text", "X", "--group", "nope", "-m", "m", "--json"}, "undeclared"},
		{"new-undeclared-label", []string{"new", "--text", "X", "--labels", "nope", "-m", "m", "--json"}, "undeclared"},
		{"new-undeclared-field", []string{"new", "--text", "X", "--x-nope", "1", "-m", "m", "--json"}, "undeclared"},
		{"modify-undeclared-group", []string{"modify", id, "--group", "nope", "-m", "m", "--json"}, "undeclared"},
		{"modify-undeclared-label", []string{"modify", id, "--labels", "nope", "-m", "m", "--json"}, "undeclared"},
		{"group-remove-with-subgroup", []string{"group", "remove", "a", "--json"}, "format"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, _ := runCLI(t, dir, "", tc.args...)
			if code != 2 {
				t.Fatalf("expected exit 2, got %d: %s", code, out)
			}
			validateJSONSchema(t, "error", []byte(out))
			if !strings.Contains(out, `"errors"`) || !strings.Contains(out, `"code":"`+tc.code+`"`) {
				t.Errorf("expected error.errors with code %q, got: %s", tc.code, out)
			}
		})
	}
}

// Checks:
// - xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5
// - nkzzkxmmzywnmzyt:81f20fb66b8991d2e19442078eab891cfd234961555786f6db6db3d7c4437d6f
func TestTermFindingsNameTermsD1d5541c(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First.", "--abbreviation", "A", "-m", "add")
	h := core.TermHash("Alpha")
	p := filepath.Join(dir, "terms", h+".toml")
	orig := mustReadFile(t, p)

	// 1. Unknown key in term file -> format finding MUST include terms:["Alpha"]
	t.Run("unknown-key", func(t *testing.T) {
		mustWriteFile(t, p, append(append([]byte(nil), orig...), []byte("\nextra = 1\n")...), 0644)
		defer func() { mustWriteFile(t, p, orig, 0644) }()
		code, out, _ := runCLI(t, dir, "", "check", "--json")
		if code != 1 || !strings.Contains(out, `"terms":["Alpha"]`) {
			t.Errorf("expected terms:[\"Alpha\"] for unknown key, got %d: %s", code, out)
		}
	})

	// 2. Wrong status in term file -> format finding MUST include terms:["Alpha"]
	t.Run("wrong-status", func(t *testing.T) {
		bad := strings.Replace(string(orig), `status = "active"`, `status = "bogus"`, 1)
		mustWriteFile(t, p, []byte(bad), 0644)
		defer func() { mustWriteFile(t, p, orig, 0644) }()
		code, out, _ := runCLI(t, dir, "", "check", "--json")
		if code != 1 || !strings.Contains(out, `"terms":["Alpha"]`) {
			t.Errorf("expected terms:[\"Alpha\"] for wrong status, got %d: %s", code, out)
		}
	})

	// 3. No log in term file -> format finding MUST include terms:["Alpha"]
	t.Run("no-log", func(t *testing.T) {
		idx := strings.Index(string(orig), "[[entry]]")
		mustWriteFile(t, p, orig[:idx], 0644)
		defer func() { mustWriteFile(t, p, orig, 0644) }()
		code, out, _ := runCLI(t, dir, "", "check", "--json")
		if code != 1 || !strings.Contains(out, `"terms":["Alpha"]`) {
			t.Errorf("expected terms:[\"Alpha\"] for missing log, got %d: %s", code, out)
		}
	})

	// 4. term-duplicate on add with colliding abbreviation -> MUST name BOTH terms
	t.Run("term-duplicate-names-both", func(t *testing.T) {
		code, out, _ := runCLI(t, dir, "", "term", "add", "Beta", "--description", "Second.", "--abbreviation", "A", "-m", "dup", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"terms":["Alpha","Beta"]`) {
			t.Errorf("expected terms:[\"Alpha\",\"Beta\"] on term-duplicate, got: %s", out)
		}
	})
}

// Checks:
// - mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
func TestCheckHistoryNoDuplicateOnFormatError450e9791(t *testing.T) {
	t.Parallel()
	t.Run("damaged-term-file-gives-format-only", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First.", "-m", "add")
		h := core.TermHash("Alpha")
		p := filepath.Join(dir, "terms", h+".toml")
		mustWriteFile(t, p, []byte("invalid [ toml ===\n"), 0644)
		mustGit(t, dir, "add", p)
		mustGit(t, dir, "commit", "--no-verify", "-m", "break term")

		code, out, _ := runCLI(t, dir, "", "check", "--history", "--json")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d: %s", code, out)
		}
		if strings.Contains(out, `"code":"history"`) {
			t.Errorf("damaged term file must not also report history error: %s", out)
		}
		if !strings.Contains(out, `"code":"format"`) {
			t.Errorf("expected format error: %s", out)
		}
	})

	t.Run("damaged-req-log-gives-format-only", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Req", "-m", "add", "--json")
		var r struct {
			Changed []struct{ ID string }
		}
		mustUnmarshal(t, []byte(newOut), &r)
		id := r.Changed[0].ID
		lp := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "log.toml")
		mustWriteFile(t, lp, []byte("invalid [ toml ===\n"), 0644)
		mustGit(t, dir, "add", lp)
		mustGit(t, dir, "commit", "--no-verify", "-m", "break log")

		code, out, _ := runCLI(t, dir, "", "check", "--history", "--json")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d: %s", code, out)
		}
		if strings.Contains(out, `"code":"history"`) {
			t.Errorf("damaged log.toml must not also report history error: %s", out)
		}
		if !strings.Contains(out, `"code":"format"`) {
			t.Errorf("expected format error: %s", out)
		}
	})
}

// Checks:
// - xsyxyyvppgqvptzm:5523c381a542a2ec5b4abde2b7e1a032615b5faf6aab6ea034a9d0cf70c9063c
func TestPlumbingMergeConflictIncludesSyncNeededD9edeeb6(t *testing.T) {
	t.Parallel()
	bare := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", bare)
	dir := initTestRepo(t)
	_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Base", "-m", "base", "--json")
	var r struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(newOut), &r)
	id := r.Changed[0].ID
	runCLI(t, dir, "", "sync", bare)

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	mustUnmarshal(t, []byte(brOut), &br)

	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "modify", id, "--text", "Side", "-m", "side")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "modify", id, "--text", "Main", "-m", "main")

	code, out, _ := runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 on conflict, got %d: %s", code, out)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))
	if !strings.Contains(out, `"sync-needed"`) {
		t.Errorf("expected sync-needed in plumbing merge conflict JSON, got: %s", out)
	}
}

// Checks:
// - mqsqwpssnpvnvpvy:8e274e51748ced8803b775fc1849784fe0b27c77c7a7a46d25fb1c053031fd18
func TestDefaultCommitMessagePreservesEmptyArg4797c699(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	code, out, errOut := runCLI(t, dir, "", "field", "add", "x-note", "--type", "string", "--default", "", "--json")
	if code != 0 {
		t.Fatalf("field add failed: %d %s %s", code, out, errOut)
	}
	msg, err := gitx.Run(dir, nil, "log", "-1", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	msg = strings.TrimSpace(msg)
	if !strings.Contains(msg, `--default ""`) {
		t.Errorf("default commit message dropped empty --default arg: got %q", msg)
	}
}

// Checks:
// - yjvwjkypxzzrnzpq:b283f042ad8c231684c6632946762cd4b36d584ec40d569370329ff7c6265915
// - mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
// - strtpqmtksjmhvgn:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a
func TestPart2DeviationsYjvwjkypMngysqshStrtpqmt(t *testing.T) {
	t.Parallel()
	// 5. yjvwjkyp: shall list reports error when a requirement has invalid TOML and still succeeds
	t.Run("list-invalid-toml-reports-error", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		_, out, _ := runCLI(t, dir, "", "new", "--text", "Will break", "-m", "add", "--json")
		var r struct {
			Changed []struct{ ID string }
		}
		mustUnmarshal(t, []byte(out), &r)
		id := r.Changed[0].ID

		mustWriteFile(t, filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml"), []byte("invalid [ toml ===\n"), 0644)

		code, listOut, errOut := runCLI(t, dir, "", "list", "--json")
		if code != 0 {
			t.Fatalf("list should still succeed on invalid TOML, got %d: %s %s", code, listOut, errOut)
		}
		validateJSONSchema(t, "list", []byte(listOut))
		if !strings.Contains(listOut, `"errors"`) || !strings.Contains(listOut, `"code":"format"`) || !strings.Contains(listOut, id) {
			t.Errorf("list must report format error for unparseable requirement %s, got: %s", id, listOut)
		}
	})

	// 6. mngysqsh: term file with wrong name gives only format in check --history (no history error)
	t.Run("term-wrong-filename-gives-format-only-in-check-history", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First.", "-m", "add")
		h := core.TermHash("Alpha")
		oldPath := filepath.Join(dir, "terms", h+".toml")
		wrongPath := filepath.Join(dir, "terms", strings.Repeat("b", 64)+".toml")
		mustRename(t, oldPath, wrongPath)
		mustGit(t, dir, "add", "-A", "--", "terms")
		mustGit(t, dir, "commit", "--no-verify", "-m", "wrong term filename")

		code, out, _ := runCLI(t, dir, "", "check", "--history", "--json")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d: %s", code, out)
		}
		if strings.Contains(out, `"code":"history"`) {
			t.Errorf("wrong term filename must not also report history error: %s", out)
		}
		if !strings.Contains(out, `"code":"format"`) {
			t.Errorf("expected format error: %s", out)
		}
	})

	// 7. strtpqmt: modify with empty --formal-language on req with formal fails WITH "errors"
	t.Run("modify-empty-formal-language-includes-errors", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		_, out, _ := runCLI(t, dir, "", "new", "--text", "Formal req", "--formal", "x > 0", "--formal-language", "tla", "-m", "add", "--json")
		var r struct {
			Changed []struct{ ID string }
		}
		mustUnmarshal(t, []byte(out), &r)
		id := r.Changed[0].ID

		code, modOut, _ := runCLI(t, dir, "", "modify", id, "--formal-language", "", "-m", "clear lang", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d: %s", code, modOut)
		}
		validateJSONSchema(t, "error", []byte(modOut))
		if !strings.Contains(modOut, `"errors"`) {
			t.Errorf("expected error.errors when clearing formal-language while formal is set, got: %s", modOut)
		}
	})
}

// Checks:
// - kxqwynszjszjkngy:b53573aa4f3d7782464ebda0aaf68b40b806cbb3dec524137333ad8412f33dd1
func TestConflictSideOmittedBacklinks(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "Target requirement", "-m", "add target", "--json")
	var rA struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(outA), &rA)
	idA := rA.Changed[0].ID

	_, outB, _ := runCLI(t, dir, "", "new", "--text", "Source requirement", "-m", "add source", "--json")
	var rB struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(outB), &rB)
	idB := rB.Changed[0].ID

	// Link B -> A so A has a backlink from B
	code, out, errOut := runCLI(t, dir, "", "link", idB, "refines", idA, "-m", "link B to A", "--json")
	if code != 0 {
		t.Fatalf("link failed: %d %s %s", code, out, errOut)
	}

	// Create branch 'other' and modify A on both branches to cause a conflict
	origBranch := mustCurrentBranch(t, dir)
	runCLI(t, dir, "", "plumbing", "branch", "other")
	runCLI(t, dir, "", "modify", idA, "--text", "Theirs version of A", "-m", "theirs edit")
	runCLI(t, dir, "", "plumbing", "branch", origBranch)
	runCLI(t, dir, "", "modify", idA, "--text", "Mine version of A", "-m", "mine edit")

	code, mergeOut, errOut := runCLI(t, dir, "", "plumbing", "merge", "other", "--json")
	if code != 1 {
		t.Fatalf("expected conflict (exit 1), got %d: %s %s", code, mergeOut, errOut)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(mergeOut))

	var mRes struct {
		Conflicts []struct {
			ID   string `json:"id"`
			Mine struct {
				Omitted []string `json:"omitted"`
			} `json:"mine"`
			Theirs struct {
				Omitted []string `json:"omitted"`
			} `json:"theirs"`
		} `json:"conflicts"`
	}
	if err := json.Unmarshal([]byte(mergeOut), &mRes); err != nil {
		t.Fatalf("unmarshal merge output: %v", err)
	}
	if len(mRes.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(mRes.Conflicts))
	}
	hasStr := func(xs []string, s string) bool {
		for _, x := range xs {
			if x == s {
				return true
			}
		}
		return false
	}
	if !hasStr(mRes.Conflicts[0].Mine.Omitted, "backlinks") {
		t.Errorf("mine.omitted must include backlinks when requirement has backlinks, got %v", mRes.Conflicts[0].Mine.Omitted)
	}
	if !hasStr(mRes.Conflicts[0].Theirs.Omitted, "backlinks") {
		t.Errorf("theirs.omitted must include backlinks when requirement has backlinks, got %v", mRes.Conflicts[0].Theirs.Omitted)
	}
}

// Checks:
// - xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5
func TestHistoryRepairedNamesTerms(t *testing.T) {
	t.Parallel()
	t.Run("deleted-term-repaired", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First term.", "-m", "add alpha")
		h := core.TermHash("Alpha")
		termPath := filepath.Join(dir, "terms", h+".toml")
		mustRemove(t, termPath)
		mustGit(t, dir, "add", "-A", "--", "terms")
		mustGit(t, dir, "commit", "--no-verify", "-m", "delete alpha")

		code, recOut, errOut := runCLI(t, dir, "", "recover", "--history", "-m", "restore alpha", "--json")
		if code != 0 {
			t.Fatalf("recover failed: %d %s %s", code, recOut, errOut)
		}

		code, chkOut, errOut := runCLI(t, dir, "", "check", "--history", "--json")
		if code != 0 {
			t.Fatalf("check --history after recover should exit 0, got %d: %s %s", code, chkOut, errOut)
		}
		validateJSONSchema(t, "check", []byte(chkOut))
		var res struct {
			Notices []struct {
				Code  string   `json:"code"`
				Terms []string `json:"terms"`
			} `json:"notices"`
		}
		mustUnmarshal(t, []byte(chkOut), &res)
		found := false
		for _, n := range res.Notices {
			if n.Code == "history-repaired" {
				found = true
				if len(n.Terms) != 1 || n.Terms[0] != "Alpha" {
					t.Errorf("history-repaired must name [Alpha] in terms, got %v (full: %s)", n.Terms, chkOut)
				}
			}
		}
		if !found {
			t.Fatalf("expected history-repaired notice, got: %s", chkOut)
		}
	})

	t.Run("damaged-term-repaired", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Beta", "--description", "Second term.", "-m", "add beta")
		h := core.TermHash("Beta")
		termPath := filepath.Join(dir, "terms", h+".toml")
		orig := mustReadFile(t, termPath)
		// Corrupt term file with an unknown key
		mustWriteFile(t, termPath, append(orig, []byte("\nextra = \"bad\"\n")...), 0644)
		mustGit(t, dir, "add", "-A", "--", "terms")
		mustGit(t, dir, "commit", "--no-verify", "-m", "corrupt beta")

		// Repair by restoring original content
		mustWriteFile(t, termPath, orig, 0644)
		mustGit(t, dir, "add", "-A", "--", "terms")
		mustGit(t, dir, "commit", "--no-verify", "-m", "repair beta")

		code, chkOut, errOut := runCLI(t, dir, "", "check", "--history", "--json")
		if code != 0 {
			t.Fatalf("check --history after repair should exit 0, got %d: %s %s", code, chkOut, errOut)
		}
		validateJSONSchema(t, "check", []byte(chkOut))
		var res struct {
			Notices []struct {
				Code  string   `json:"code"`
				Terms []string `json:"terms"`
			} `json:"notices"`
		}
		mustUnmarshal(t, []byte(chkOut), &res)
		found := false
		for _, n := range res.Notices {
			if n.Code == "history-repaired" {
				found = true
				if len(n.Terms) != 1 || n.Terms[0] != "Beta" {
					t.Errorf("history-repaired must name [Beta] in terms, got %v (full: %s)", n.Terms, chkOut)
				}
			}
		}
		if !found {
			t.Fatalf("expected history-repaired notice, got: %s", chkOut)
		}
	})
}

// Checks:
// - mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
func TestInvalidReqDirNameReportsFormatOnly(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "Target req", "-m", "add A", "--json")
	var rA struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(outA), &rA)
	idA := rA.Changed[0].ID

	_, outB, _ := runCLI(t, dir, "", "new", "--text", "Source req", "-m", "add B", "--json")
	var rB struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(outB), &rB)
	idB := rB.Changed[0].ID

	runCLI(t, dir, "", "link", idB, "refines", idA, "-m", "link B->A")

	// Rename requirements/<idA> to a directory name that is not a valid ID
	if err := os.Rename(filepath.Join(dir, "requirements", core.StripReqIDPrefix(idA)), filepath.Join(dir, "requirements", "not-an-id")); err != nil {
		t.Fatalf("rename dir: %v", err)
	}

	code, chkOut, _ := runCLI(t, dir, "", "check", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1, got %d: %s", code, chkOut)
	}
	validateJSONSchema(t, "check", []byte(chkOut))
	var res struct {
		Errors []struct {
			Code string   `json:"code"`
			IDs  []string `json:"ids"`
		} `json:"errors"`
	}
	mustUnmarshal(t, []byte(chkOut), &res)
	if len(res.Errors) != 1 || res.Errors[0].Code != "format" {
		t.Errorf("expected exactly 1 format error (no index or link-target), got: %s", chkOut)
	}
}

// Checks:
// - sjhzhjyxtqsvsspk:a6c391b95c08a7b59e9841c34168d68fe5ff56e1b3b4846960113e736eba8377
// - qptswzsmjnrmyvtr:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e
func TestHistoryRepairedNamesMissingRequirement(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "Will be deleted then recovered", "-m", "add A", "--json")
	var rA struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(outA), &rA)
	idA := rA.Changed[0].ID

	// Delete requirement A and its index line, commit with --no-verify
	mustRemoveAll(t, filepath.Join(dir, "requirements", core.StripReqIDPrefix(idA)))
	mustWriteFile(t, filepath.Join(dir, "shall.index"), []byte{}, 0644)
	mustGit(t, dir, "add", "-A", "--", "requirements", "shall.index")
	mustGit(t, dir, "commit", "--no-verify", "-m", "delete req A")

	// Recover --history restores A
	code, recOut, errOut := runCLI(t, dir, "", "recover", "--history", "-m", "restore A", "--json")
	if code != 0 {
		t.Fatalf("recover --history failed: %d %s %s", code, recOut, errOut)
	}

	code, chkOut, errOut := runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 {
		t.Fatalf("check --history after recover should exit 0, got %d: %s %s", code, chkOut, errOut)
	}
	validateJSONSchema(t, "check", []byte(chkOut))
	var res struct {
		Notices []struct {
			Code string   `json:"code"`
			IDs  []string `json:"ids"`
		} `json:"notices"`
	}
	mustUnmarshal(t, []byte(chkOut), &res)
	found := false
	for _, n := range res.Notices {
		if n.Code == "history-repaired" {
			found = true
			if len(n.IDs) != 1 || n.IDs[0] != idA {
				t.Errorf("history-repaired must name [%s] in ids, got %v (full: %s)", idA, n.IDs, chkOut)
			}
		}
	}
	if !found {
		t.Fatalf("expected history-repaired notice, got: %s", chkOut)
	}
}

// Checks:
// - kykpzqnwtwnjtzxw:e8ae7cd1f31534ecaeed88a56683b81e227ed38ead92d4f555b3feb29c658ae4
func TestOutdatedPartnerAnchorsKykpzqnw(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	partner := filepath.Join(base, "partner")
	runCLI(t, base, "", "init", partner)
	_, pOut, _ := runCLI(t, partner, "", "new", "--text", "Partner v1", "-m", "add", "--json")
	var pr struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(pOut), &pr)
	pid := pr.Changed[0].ID
	_, showP1, _ := runCLI(t, partner, "", "show", pid, "--json")
	var sp1 struct{ Requirement struct{ Version string } }
	mustUnmarshal(t, []byte(showP1), &sp1)
	v1 := sp1.Requirement.Version

	mainRepo := filepath.Join(base, "main")
	runCLI(t, base, "", "init", mainRepo)
	// Relative URL to partner
	code, out, errOut := runCLI(t, mainRepo, "", "remote", "add", "sys", "../partner", "-m", "add partner", "--json")
	if code != 0 {
		t.Fatalf("remote add: %d %s %s", code, out, errOut)
	}
	runCLI(t, mainRepo, "", "snapshot", "new", "--name", "before", "-m", "snap")

	// Partner changes, main has NOT updated yet -> anchor is still current at recorded commit
	runCLI(t, partner, "", "modify", pid, "--text", "Partner v2", "-m", "partner edit")
	code, out, errOut = runCLI(t, mainRepo, "", "outdated", pid+":"+v1, "--json")
	if code != 0 || !strings.Contains(out, `"current":1`) {
		t.Fatalf("expected partner anchor current before remote update, got %d: %s %s", code, out, errOut)
	}

	// After remote update -> anchor is changed, while --snapshot before is still current
	runCLI(t, mainRepo, "", "remote", "update", "sys", "-m", "update partner")
	code, out, _ = runCLI(t, mainRepo, "", "outdated", pid+":"+v1, "--json")
	if code != 1 || !strings.Contains(out, `"changed"`) || !strings.Contains(out, "partner edit") {
		t.Fatalf("expected partner anchor changed after remote update, got %d: %s", code, out)
	}
	code, out, errOut = runCLI(t, mainRepo, "", "outdated", "--snapshot", "before", pid+":"+v1, "--json")
	if code != 0 || !strings.Contains(out, `"current":1`) {
		t.Fatalf("expected partner anchor current against snapshot before, got %d: %s %s", code, out, errOut)
	}
}

// Checks:
// - gxmrmvgjqvrgqspy:5181163a7c85eb05207779a9cd1b2194666905e1b2fcb88eed87a8c9e6ca20a7
func TestHookRenewalAllEarlierVersions(t *testing.T) {
	t.Parallel()
	v1Hook := "#!/bin/sh\n# BEGIN SHALL HOOK\nif [ \"${SHALL_INTERNAL_GIT:-}\" != \"1\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n"
	v2Hook := "#!/bin/sh\n# BEGIN SHALL HOOK\nif [ -z \"${SHALL_COMMIT:-}\" ]; then\n  if git diff --cached --name-only -- shall.toml shall.index .gitattributes requirements snapshots | grep -q .; then\n    echo \"shall: direct git commits/merges that change Shall files are not allowed; use shall instead.\" >&2\n    exit 1\n  fi\nfi\n# END SHALL HOOK\n"
	customHook := v1Hook + "echo custom\n"

	// 1. v1 hook (SHALL_INTERNAL_GIT) renewed by write command (shall new)
	t.Run("v1-hook-renewed-by-new", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		p := filepath.Join(dir, ".git", "hooks", "pre-commit")
		mustWriteFile(t, p, []byte(v1Hook), 0755)
		runCLI(t, dir, "", "new", "--text", "Trigger renewal", "-m", "add")
		got := mustReadFile(t, p)
		if !strings.Contains(string(got), "SHALL_COMMIT") || !strings.Contains(string(got), "terms") {
			t.Errorf("expected v1 hook to be renewed to current version, got:\n%s", string(got))
		}
	})

	// 2. v2 hook (SHALL_COMMIT without terms) renewed by recover
	t.Run("v2-hook-renewed-by-recover", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		p := filepath.Join(dir, ".git", "hooks", "pre-merge-commit")
		mustWriteFile(t, p, []byte(v2Hook), 0755)
		runCLI(t, dir, "", "recover")
		got := mustReadFile(t, p)
		if !strings.Contains(string(got), "terms") {
			t.Errorf("expected v2 hook to be renewed by recover, got:\n%s", string(got))
		}
	})

	// 3. Extended/custom hook stays byte-for-byte unchanged
	t.Run("extended-hook-unchanged", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		p := filepath.Join(dir, ".git", "hooks", "pre-commit")
		mustWriteFile(t, p, []byte(customHook), 0755)
		runCLI(t, dir, "", "new", "--text", "Keep custom hook", "-m", "add")
		got := mustReadFile(t, p)
		if string(got) != customHook {
			t.Errorf("extended hook must stay byte-for-byte unchanged, got:\n%s", string(got))
		}
	})
}

// Checks:
// - qxgprnwqzkgpwqmg:6078dd3e0b4d2b4ccc8326e2323247f9b02fd9e2e32a6492f1524480c48e673b
// - sjkgnvrjvpwgxjxq:92795ef983266c0278e9a27c619453b29f3514eb40d8306093c91ffc69da8d7d
func TestRejectShallAgentWithControlChar(t *testing.T) {
	dir := initTestRepo(t)
	t.Setenv("SHALL_AGENT", "bad\x07agent")

	code, out, _ := runCLI(t, dir, "", "new", "--text", "Should fail", "-m", "add", "--json")
	if code != 2 {
		t.Fatalf("new with control char in SHALL_AGENT must fail with exit 2, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Also reject in shall init
	newDir := filepath.Join(t.TempDir(), "fresh")
	code, out, _ = runCLI(t, filepath.Dir(newDir), "", "init", newDir, "--json")
	if code != 2 {
		t.Fatalf("init with control char in SHALL_AGENT must fail with exit 2, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))
}
