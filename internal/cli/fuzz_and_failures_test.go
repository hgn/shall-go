package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

func FuzzCompileCELFilter(f *testing.F) {
	f.Add(`req.status == "active"`)
	f.Add(`"hlr" in req.labels && req["x-team"] == "a"`)
	f.Add(`timestamp(req.modified) > timestamp("2026-01-01T00:00:00Z")`)
	f.Add(`(((invalid`)
	f.Add(strings.Repeat("true && ", 200) + "true")

	f.Fuzz(func(t *testing.T, expr string) {
		fn, err := compileCELFilter(expr)
		if err != nil {
			return
		}
		if _, err := fn(map[string]any{
			"id":        "ghjkmnpqrstvwxyz",
			"version":   strings.Repeat("a", 64),
			"status":    "active",
			"modified":  "2026-12-27T12:00:00Z",
			"group":     []any{"core"},
			"labels":    []any{"llr"},
			"content":   map[string]any{"text": "sample"},
			"links":     []any{},
			"backlinks": []any{},
		}); err != nil {
			return
		}
	})
}

func FuzzParseBatchLines(f *testing.F) {
	f.Add("new --text \"hello world\"\nmodify ghjkmnpqrstvwxyz --status active\n")
	f.Add("# comment\n\nlink a refines b\n")
	f.Add("unterminated \"quote")

	f.Fuzz(func(t *testing.T, input string) {
		if _, err := parseBatchLines(input); err != nil {
			return
		}
	})
}

func TestFailureModesLeaveRepoClean(t *testing.T) {
	t.Parallel()

	// 1. Custom pre-commit hook that refuses every commit -> write fails and rolls back cleanly
	t.Run("refusing-hook-rolls-back", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		hookPath := filepath.Join(dir, ".git", "hooks", "pre-commit")
		if err := os.WriteFile(hookPath, []byte("#!/bin/sh\necho refused >&2\nexit 1\n"), 0755); err != nil {
			t.Fatalf("write hook: %v", err)
		}
		headBefore := mustHeadCommit(t, dir)

		code, out, _ := runCLI(t, dir, "", "new", "--text", "Blocked by hook", "-m", "add", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 when hook refuses, got %d: %s", code, out)
		}
		headAfter := mustHeadCommit(t, dir)
		if headAfter != headBefore {
			t.Errorf("HEAD changed despite hook refusal")
		}
		dirty, err := gitx.ShallUncommittedFiles(dir)
		if err != nil || len(dirty) != 0 {
			t.Errorf("dirty Shall files left after hook refusal: %v (err=%v)", dirty, err)
		}
	})

	// 2. Read-only requirements directory -> write fails and repo remains clean
	t.Run("readonly-dir-rolls-back", func(t *testing.T) {
		t.Parallel()
		if runtime.GOOS == "windows" {
			t.Skip("chmod 0555 does not block directory writes on Windows")
		}
		if os.Geteuid() == 0 {
			t.Skip("chmod 0555 does not block root")
		}
		dir := initTestRepo(t)
		reqRoot := filepath.Join(dir, "requirements")
		if err := os.MkdirAll(reqRoot, 0755); err != nil {
			t.Fatalf("mkdir requirements: %v", err)
		}
		if err := os.Chmod(reqRoot, 0555); err != nil {
			t.Fatalf("chmod: %v", err)
		}
		defer func() {
			if err := os.Chmod(reqRoot, 0755); err != nil && !os.IsNotExist(err) {
				t.Errorf("restore chmod: %v", err)
			}
		}()

		code, out, _ := runCLI(t, dir, "", "new", "--text", "Cannot write", "-m", "add", "--json")
		if code != 2 {
			t.Fatalf("expected exit 2 on read-only requirements dir, got %d: %s", code, out)
		}
		if err := os.Chmod(reqRoot, 0755); err != nil && !os.IsNotExist(err) {
			t.Fatalf("restore chmod: %v", err)
		}
		dirty, err := gitx.ShallUncommittedFiles(dir)
		if err != nil || len(dirty) != 0 {
			t.Errorf("dirty Shall files left after read-only failure: %v (err=%v)", dirty, err)
		}
	})

	// 3. Output to /dev/full must fail with exit code 2
	t.Run("output-to-dev-full-exits-2", func(t *testing.T) {
		t.Parallel()
		if _, err := os.Stat("/dev/full"); err != nil {
			t.Skip("/dev/full not available")
		}
		dir := initTestRepo(t)
		_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Output check", "-m", "add", "--json")
		var nr struct{ Changed []struct{ ID string } }
		mustUnmarshal(t, []byte(newOut), &nr)
		id := nr.Changed[0].ID

		for _, args := range [][]string{
			{"list", "--json"},
			{"list"},
			{"show", id, "--json"},
			{"show", id},
			{"check", "--json"},
			{"prime"},
			{"skill"},
			{"graph"},
		} {
			devFull, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
			if err != nil {
				t.Fatalf("open /dev/full: %v", err)
			}
			var stderr strings.Builder
			app := &App{
				WorkDir: dir,
				Stdin:   strings.NewReader(""),
				Stdout:  devFull,
				Stderr:  &stderr,
			}
			code := app.Run(args)
			if err := devFull.Close(); err != nil {
				t.Fatalf("close /dev/full: %v", err)
			}
			if code != 2 {
				t.Errorf("command %v writing to /dev/full returned exit %d, want 2 (stderr=%q)", args, code, stderr.String())
			}
		}
	})

	// 4. Interruption at every single Git call #1..N leaves repo clean
	t.Run("interrupt-at-every-git-call", func(t *testing.T) {
		t.Parallel()
		if runtime.GOOS == "windows" {
			t.Skip("POSIX shell/signal git wrapper test")
		}
		binPath := filepath.Join(t.TempDir(), "shall")
		if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, "../../cmd/shall").CombinedOutput(); err != nil {
			t.Fatalf("build shall: %v\n%s", err, out)
		}
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Fatalf("lookpath git: %v", err)
		}
		dir := initTestRepo(t)
		_, newOut, _ := runCLI(t, dir, "", "new", "--text", "Interrupt target", "-m", "add", "--json")
		var nr struct{ Changed []struct{ ID string } }
		mustUnmarshal(t, []byte(newOut), &nr)
		id := nr.Changed[0].ID

		// Wrapper git binary that increments counter and sends SIGINT to parent (shall) on target call N
		wrapDir := t.TempDir()
		countFile := filepath.Join(wrapDir, "count")
		wrapScript := "#!/bin/sh\n" +
			"n=$(cat " + countFile + " 2>/dev/null || echo 0)\n" +
			"n=$((n + 1))\n" +
			"echo \"$n\" > " + countFile + "\n" +
			"if [ \"$n\" = \"$SHALL_KILL_AT\" ]; then\n" +
			"  kill -INT $PPID 2>/dev/null || true\n" +
			"fi\n" +
			"exec " + realGit + " \"$@\"\n"
		if err := os.WriteFile(filepath.Join(wrapDir, "git"), []byte(wrapScript), 0755); err != nil {
			t.Fatalf("write git wrapper: %v", err)
		}

		for target := 1; target <= 25; target++ {
			mustWriteFile(t, countFile, []byte("0"), 0644)
			cmd := exec.CommandContext(t.Context(), binPath, "modify", id, "--text", "Step "+strconv.Itoa(target), "-m", "step")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+wrapDir+":"+os.Getenv("PATH"),
				"SHALL_KILL_AT="+strconv.Itoa(target),
			)
			// Exit error is expected when interrupted by SIGINT.
			if runErr := cmd.Run(); runErr != nil {
				t.Logf("git call #%d interrupted: %v", target, runErr)
			}

			if _, err := os.Stat(filepath.Join(dir, ".git", "index.lock")); err == nil {
				t.Fatalf("git call #%d: .git/index.lock left behind", target)
			}
			dirty, err := gitx.ShallUncommittedFiles(dir)
			if err != nil || len(dirty) != 0 {
				t.Fatalf("git call #%d: dirty Shall files left behind: %v (err=%v)", target, dirty, err)
			}
			// Check if we already passed the total number of git calls in modify
			b := mustReadFile(t, countFile)
			totalCalls, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatalf("parse call count %q: %v", string(b), err)
			}
			if target > totalCalls {
				break
			}
		}
	})
}

func TestWeaklyTestedPathsCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "core", "-m", "add group")
	runCLI(t, dir, "", "label", "add", "hlr", "-m", "add label")
	runCLI(t, dir, "", "field", "add", "x-note", "--type", "string", "--default", "none", "-m", "add field")

	_, n1, _ := runCLI(t, dir, "", "new", "--group", "core", "--labels", "hlr",
		"--text", "Base text", "--formal", "x > 0", "--formal-language", "tla",
		"--rationale", "Important", "--x-note", "v1", "-m", "add 1", "--json")
	var r1 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(n1), &r1)
	id1 := r1.Changed[0].ID
	_, show1, _ := runCLI(t, dir, "", "show", id1, "--json")
	var s1 struct{ Requirement struct{ Version string } }
	mustUnmarshal(t, []byte(show1), &s1)
	v1 := s1.Requirement.Version

	_, n2, _ := runCLI(t, dir, "", "new", "--text", "Second", "-m", "add 2", "--json")
	var r2 struct{ Changed []struct{ ID string } }
	mustUnmarshal(t, []byte(n2), &r2)
	id2 := r2.Changed[0].ID

	// Attach and detach via plumbing apply + link/unlink in batch
	attFile := filepath.Join(t.TempDir(), "spec.txt")
	mustWriteFile(t, attFile, []byte("attachment body"), 0644)
	batch := strings.Join([]string{
		"attach " + id1 + " " + attFile + " --content --description \"binding spec\"",
		"link " + id2 + " refines " + id1,
		"modify " + id1 + " --text \"Updated text\" --formal \"x > 1\" --formal-language tla",
	}, "\n") + "\n"
	code, out, errOut := runCLI(t, dir, batch, "plumbing", "apply", "-m", "batch 1", "--json")
	if code != 0 {
		t.Fatalf("plumbing apply batch 1 failed: %d %s %s", code, out, errOut)
	}

	// printShowText with --full --log --versions (exercises attachments, formal, rationale, links, backlinks, custom, log, versions)
	code, txtShow, errOut := runCLI(t, dir, "", "show", id1, "--full", "--log", "--versions")
	if code != 0 {
		t.Fatalf("show text failed: %d %s %s", code, txtShow, errOut)
	}
	for _, want := range []string{"Updated text", "formal (tla):", "rationale:", "Important", "spec", "backlinks:", "log:", "versions:"} {
		if !strings.Contains(txtShow, want) {
			t.Errorf("show text output missing %q:\n%s", want, txtShow)
		}
	}

	// diffAnchors in both JSON and text modes (comparing v1 vs current)
	code, diffJSON, errOut := runCLI(t, dir, "", "diff", id1+":"+v1, id1, "--json")
	if code != 0 {
		t.Fatalf("diffAnchors JSON failed: %d %s %s", code, diffJSON, errOut)
	}
	validateJSONSchema(t, "diff", []byte(diffJSON))
	code, diffText, errOut := runCLI(t, dir, "", "diff", id1+":"+v1, id1)
	if code != 0 || !strings.Contains(diffText, "text") {
		t.Fatalf("diffAnchors text failed: %d %s %s", code, diffText, errOut)
	}

	// Detach and unlink via plumbing apply
	batch2 := "detach " + id1 + " spec\nunlink " + id2 + " refines " + id1 + "\n"
	code, out, errOut = runCLI(t, dir, batch2, "plumbing", "apply", "-m", "batch 2", "--json")
	if code != 0 {
		t.Fatalf("plumbing apply batch 2 failed: %d %s %s", code, out, errOut)
	}
}
