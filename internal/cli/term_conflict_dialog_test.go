package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - pswqwyyhyyntthys:68c400f1e639f59eaa0a2d5d629692fbdf2a45a17e018137630c74ab5e2d0f60
// - whjhhgwpmzhkhnxs:1e08cba0260c488c08bc3349f88c365f6f21e3eb30e5955a6e71dc922101b913
// - kwgjvkjnmnrkmpmp:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177
// - pjhyhrknwmmvgsvg:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d
func TestInteractiveTermConflictDialog(t *testing.T) {
	setupConflict := func(t *testing.T) (w2 string) {
		t.Helper()
		base := t.TempDir()
		bare := filepath.Join(base, "origin.git")
		if _, err := gitx.Run("", nil, "init", "--bare", bare); err != nil {
			t.Fatalf("init bare: %v", err)
		}
		w1 := filepath.Join(base, "w1")
		runCLI(t, base, "", "init", w1)
		origBranch := mustCurrentBranch(t, w1)
		runCLI(t, w1, "", "term", "add", "Latency", "--description", "Initial meaning.", "-m", "add term")
		mustGit(t, w1, "remote", "add", "origin", bare)
		mustGit(t, w1, "push", "-u", "origin", origBranch)

		w2 = filepath.Join(base, "w2")
		runCLI(t, base, "", "clone", bare, w2)

		// Diverge on term Latency
		runCLI(t, w1, "", "term", "modify", "Latency", "--description", "Origin meaning.", "-m", "origin edit")
		runCLI(t, w1, "", "sync")
		runCLI(t, w2, "", "term", "modify", "Latency", "--description", "Local meaning.", "-m", "local edit")
		return w2
	}

	t.Setenv("SHALL_AGENT", "")

	t.Run("quit", func(t *testing.T) {
		w2 := setupConflict(t)
		headBefore := mustHeadCommit(t, w2)
		code, out, _ := runCLIInteractive(t, w2, "q\n", "sync")
		if code != 1 {
			t.Fatalf("quit on term conflict must exit 1, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, w2)
		if headAfter != headBefore {
			t.Errorf("quit must not change HEAD")
		}
	})

	t.Run("mine", func(t *testing.T) {
		w2 := setupConflict(t)
		code, out, errOut := runCLIInteractive(t, w2, "m\nkeep local term\n", "sync")
		if code != 0 {
			t.Fatalf("mine on term conflict failed: %d %s %s", code, out, errOut)
		}
		_, showOut, _ := runCLI(t, w2, "", "term", "show", "Latency", "--json")
		if !strings.Contains(showOut, "Local meaning.") {
			t.Errorf("expected local meaning after choosing mine, got: %s", showOut)
		}
	})

	t.Run("theirs", func(t *testing.T) {
		w2 := setupConflict(t)
		code, out, errOut := runCLIInteractive(t, w2, "t\ntake origin term\n", "sync")
		if code != 0 {
			t.Fatalf("theirs on term conflict failed: %d %s %s", code, out, errOut)
		}
		_, showOut, _ := runCLI(t, w2, "", "term", "show", "Latency", "--json")
		if !strings.Contains(showOut, "Origin meaning.") {
			t.Errorf("expected origin meaning after choosing theirs, got: %s", showOut)
		}
	})

	t.Run("edit", func(t *testing.T) {
		w2 := setupConflict(t)
		editorScript := filepath.Join(t.TempDir(), "edit.sh")
		script := "#!/bin/sh\ncat > \"$1\" <<'EOF'\n# field: description\nCombined meaning from editor.\nEOF\n"
		if err := os.WriteFile(editorScript, []byte(script), 0755); err != nil {
			t.Fatalf("write editor script: %v", err)
		}
		t.Setenv("GIT_EDITOR", editorScript)

		code, out, errOut := runCLIInteractive(t, w2, "e\ncombined in editor\n", "sync")
		if code != 0 {
			t.Fatalf("edit on term conflict failed: %d %s %s", code, out, errOut)
		}
		_, showOut, _ := runCLI(t, w2, "", "term", "show", "Latency", "--json")
		if !strings.Contains(showOut, "Combined meaning from editor.") {
			t.Errorf("expected combined meaning after editor, got: %s", showOut)
		}
	})
}
