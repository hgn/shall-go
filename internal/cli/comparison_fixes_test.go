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
// - 157765e1-e30a-4785-b793-439ea5c3a078:ba2bb9c8a197d1934e93e24deddc0a3c8ba9e7a160d88b3114f1545212c897d3
// - 6a1e97ac-3b4f-403a-b4f2-601ee33a712b:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57
func TestSyncRefusesMissingTermOrTermLogEntry157765e1(t *testing.T) {
	t.Run("local-deleted-term-not-sent", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Widget", "--description", "A widget.", "-m", "add widget")
		if code, out, errOut := runCLI(t, dir, "", "sync", bare, "--json"); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		originBefore, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")

		// Locally delete the term file and commit with --no-verify (valid on its own, unsound in history!)
		h := core.TermHash("Widget")
		_ = os.Remove(filepath.Join(dir, "terms", h+".toml"))
		_, _ = gitx.Run(dir, nil, "add", "-A", "--", "terms")
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "delete widget")

		code, out, _ := runCLI(t, dir, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing to send missing term, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"Widget"`) {
			t.Errorf("expected history error naming Widget, got: %s", out)
		}
		originAfter, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")
		if strings.TrimSpace(originAfter) != strings.TrimSpace(originBefore) {
			t.Errorf("origin was updated despite missing term!")
		}
	})

	t.Run("local-dropped-term-log-entry-not-sent", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Gadget", "--description", "v1.", "-m", "v1")
		runCLI(t, dir, "", "term", "modify", "Gadget", "--description", "v2.", "-m", "v2")
		if code, out, errOut := runCLI(t, dir, "", "sync", bare, "--json"); code != 0 {
			t.Fatalf("initial sync failed: %d %s %s", code, out, errOut)
		}
		originBefore, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")

		// Locally revert term file to v1 (dropping the v2 log entry, valid on its own, unsound in history!)
		h := core.TermHash("Gadget")
		_, _ = gitx.Run(dir, nil, "checkout", "HEAD~1", "--", "terms/"+h+".toml")
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "drop v2 term log entry")

		code, out, _ := runCLI(t, dir, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing to send dropped term log entry, got %d: %s", code, out)
		}
		if !strings.Contains(out, `"code":"history"`) || !strings.Contains(out, `"Gadget"`) {
			t.Errorf("expected history error naming Gadget, got: %s", out)
		}
		originAfter, _ := gitx.Run(bare, nil, "rev-parse", "HEAD")
		if strings.TrimSpace(originAfter) != strings.TrimSpace(originBefore) {
			t.Errorf("origin was updated despite dropped term log entry!")
		}
	})

	t.Run("remote-deleted-term-not-taken-over", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "origin.git")
		_, _ = gitx.Run("", nil, "init", "--bare", bare)
		dirA := initTestRepo(t)
		runCLI(t, dirA, "", "term", "add", "Gizmo", "--description", "A gizmo.", "-m", "add gizmo")
		runCLI(t, dirA, "", "sync", bare)

		dirB := filepath.Join(t.TempDir(), "cloneB")
		runCLI(t, t.TempDir(), "", "clone", bare, dirB)
		_, _ = gitx.Run(dirB, nil, "config", "user.name", "B")
		_, _ = gitx.Run(dirB, nil, "config", "user.email", "b@example.com")

		// B tampers and pushes directly via git to bare
		h := core.TermHash("Gizmo")
		_ = os.Remove(filepath.Join(dirB, "terms", h+".toml"))
		_, _ = gitx.Run(dirB, nil, "add", "-A", "--", "terms")
		_, _ = gitx.Run(dirB, nil, "commit", "--no-verify", "-m", "delete gizmo")
		_, _ = gitx.Run(dirB, nil, "push", "origin", "HEAD")

		headBefore, _ := gitx.HeadCommit(dirA)
		code, out, _ := runCLI(t, dirA, "", "sync", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 refusing remote missing term, got %d: %s", code, out)
		}
		headAfter, _ := gitx.HeadCommit(dirA)
		if headAfter != headBefore {
			t.Errorf("dirA HEAD changed on unsound remote sync")
		}
	})
	_ = json.Unmarshal
}

// Checks:
// - 9a8a674a-3924-41b0-95f6-f0161df27a12:13885ae64716e7089146670e5036ca6bccac3abf9685cfc403c6b20dbcc5e99a
func TestErrorIncludesFindingsForInvalidResultingRepo9a8a674a(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "a:b")
	_, out, _ := runCLI(t, dir, "", "new", "--text", "Req", "-m", "add", "--json")
	var r struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(out), &r)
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
// - d1d5541c-1414-46a1-b28c-5018daaf4cea:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5
// - 53ff3d44-fec5-44fe-aa4b-7793d7a16734:81f20fb66b8991d2e19442078eab891cfd234961555786f6db6db3d7c4437d6f
func TestTermFindingsNameTermsD1d5541c(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First.", "--abbreviation", "A", "-m", "add")
	h := core.TermHash("Alpha")
	p := filepath.Join(dir, "terms", h+".toml")
	orig, _ := os.ReadFile(p)

	// 1. Unknown key in term file -> format finding MUST include terms:["Alpha"]
	t.Run("unknown-key", func(t *testing.T) {
		_ = os.WriteFile(p, append(append([]byte(nil), orig...), []byte("\nextra = 1\n")...), 0644)
		defer os.WriteFile(p, orig, 0644)
		code, out, _ := runCLI(t, dir, "", "check", "--json")
		if code != 1 || !strings.Contains(out, `"terms":["Alpha"]`) {
			t.Errorf("expected terms:[\"Alpha\"] for unknown key, got %d: %s", code, out)
		}
	})

	// 2. Wrong status in term file -> format finding MUST include terms:["Alpha"]
	t.Run("wrong-status", func(t *testing.T) {
		bad := strings.Replace(string(orig), `status = "active"`, `status = "bogus"`, 1)
		_ = os.WriteFile(p, []byte(bad), 0644)
		defer os.WriteFile(p, orig, 0644)
		code, out, _ := runCLI(t, dir, "", "check", "--json")
		if code != 1 || !strings.Contains(out, `"terms":["Alpha"]`) {
			t.Errorf("expected terms:[\"Alpha\"] for wrong status, got %d: %s", code, out)
		}
	})

	// 3. No log in term file -> format finding MUST include terms:["Alpha"]
	t.Run("no-log", func(t *testing.T) {
		idx := strings.Index(string(orig), "[[entry]]")
		_ = os.WriteFile(p, orig[:idx], 0644)
		defer os.WriteFile(p, orig, 0644)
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
// - 450e9791-e64a-4fb6-a0eb-a1f92e332a52:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
func TestCheckHistoryNoDuplicateOnFormatError450e9791(t *testing.T) {
	t.Run("damaged-term-file-gives-format-only", func(t *testing.T) {
		dir := initTestRepo(t)
		runCLI(t, dir, "", "term", "add", "Alpha", "--description", "First.", "-m", "add")
		h := core.TermHash("Alpha")
		p := filepath.Join(dir, "terms", h+".toml")
		_ = os.WriteFile(p, []byte("invalid [ toml ===\n"), 0644)
		_, _ = gitx.Run(dir, nil, "add", p)
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "break term")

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
		dir := initTestRepo(t)
		_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Req", "-m", "add", "--json")
		var r struct {
			Changed []struct{ ID string }
		}
		_ = json.Unmarshal([]byte(newOut), &r)
		id := r.Changed[0].ID
		lp := filepath.Join(dir, "requirements", id, "log.toml")
		_ = os.WriteFile(lp, []byte("invalid [ toml ===\n"), 0644)
		_, _ = gitx.Run(dir, nil, "add", lp)
		_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "break log")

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
// - d9edeeb6-607b-46af-a40e-c1b3986fdaa5:f18952e3a10d2a5a912a98817fc3789861f773bb8c1bfaa2a4dcdf502f1b3f3c
func TestPlumbingMergeConflictIncludesSyncNeededD9edeeb6(t *testing.T) {
	bare := filepath.Join(t.TempDir(), "origin.git")
	_, _ = gitx.Run("", nil, "init", "--bare", bare)
	dir := initTestRepo(t)
	_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Base", "-m", "base", "--json")
	var r struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(newOut), &r)
	id := r.Changed[0].ID
	runCLI(t, dir, "", "sync", bare)

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)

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
// - 4797c699-56b5-4b6b-beec-85c80ecca9b0:8e274e51748ced8803b775fc1849784fe0b27c77c7a7a46d25fb1c053031fd18
func TestDefaultCommitMessagePreservesEmptyArg4797c699(t *testing.T) {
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
