package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/core"
)

// Checks:
// - ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611
// - gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f
// - htrmwhmhkhzyqtsp:47e9e2bcfacc683209e0d0c0e6dc5e0444dd35086e383592b8b6e553f94dc70d
func TestMergeCycleFailureCleansUpAndReportsErrors(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	newID := func(text string) string {
		code, out, errOut := runCLI(t, dir, "", "new", "--text", text, "-m", "add", "--json")
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(out), &r)
		return r.Changed[0].ID
	}

	idX := newID("Req X")
	idY := newID("Req Y")

	// Branch A: X -> Y; Branch B: Y -> X
	code, out, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	if code != 0 {
		t.Fatalf("branch list failed: %d %s", code, out)
	}
	var br struct {
		Current string `json:"current"`
	}
	mustUnmarshal(t, []byte(out), &br)
	mainBranch := br.Current

	code, out, _ = runCLI(t, dir, "", "plumbing", "branch", "side", "--json")
	if code != 0 {
		t.Fatalf("branch side failed: %d %s", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "link", idY, "depends-on", idX, "-m", "Y -> X", "--json")
	if code != 0 {
		t.Fatalf("link Y->X failed: %d %s", code, out)
	}

	code, out, _ = runCLI(t, dir, "", "plumbing", "branch", mainBranch, "--json")
	if code != 0 {
		t.Fatalf("switch main failed: %d %s", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "link", idX, "depends-on", idY, "-m", "X -> Y", "--json")
	if code != 0 {
		t.Fatalf("link X->Y failed: %d %s", code, out)
	}

	// Merge side into main -> creates cycle X->Y->X -> MUST fail with exit 2 and "errors" containing link-cycle
	code, out, _ = runCLI(t, dir, "", "plumbing", "merge", "side", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 on cycle merge, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))
	if !strings.Contains(out, `"errors"`) || !strings.Contains(out, `"link-cycle"`) {
		t.Errorf("expected error.errors with link-cycle in JSON output, got: %s", out)
	}

	// MERGE_HEAD must NOT exist!
	if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
		t.Errorf("MERGE_HEAD still exists after failed merge")
	}

	// Subsequent write commands MUST succeed!
	code, out, errOut := runCLI(t, dir, "", "new", "--text", "After failed merge", "-m", "still works", "--json")
	if code != 0 {
		t.Fatalf("subsequent write command failed after failed merge: %d %s %s", code, out, errOut)
	}
}

func runCLIInteractive(t *testing.T, dir string, stdin string, args ...string) (int, string, string) {
	t.Helper()
	master, slave := openPTY(t)
	var stderr bytes.Buffer
	app := &App{
		WorkDir: dir,
		Stdin:   slave,
		Stdout:  slave,
		Stderr:  &stderr,
	}
	var outBuf safeBuffer
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		tmp := make([]byte, 4096)
		for {
			n, err := master.Read(tmp)
			if n > 0 {
				appendSafeBuffer(&outBuf, tmp[:n])
			}
			if err != nil {
				break
			}
		}
	}()
	if stdin != "" {
		if _, err := master.Write([]byte(stdin)); err != nil {
			t.Fatalf("write PTY stdin: %v", err)
		}
	}
	code := app.Run(args)
	closeIgnoreErr(slave)
	<-readDone
	return code, outBuf.String(), stderr.String()
}

// Checks:
// - kwgjvkjnmnrkmpmp:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177
// - yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a
// - hrnynjkqznqnrwgv:e4a2b07fd66875c53c0cc1882d94e0162740dd8fbfb8b4d8690da9c32b679375
// - xyzqssxgqkzpgxkv:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33
func TestConflictEditorFieldsRetryAndKeepTempFile(t *testing.T) {
	originDir := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", "--object-format=sha1", originDir)

	copyA := initTestRepo(t)
	runCLI(t, copyA, "", "field", "add", "x-owner", "--type", "string", "--default", "none")

	newID := func(dir, text string) string {
		_, out, _ := runCLI(t, dir, "", "new", "--text", text, "-m", "add", "--json")
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(out), &r)
		return r.Changed[0].ID
	}

	targetID := newID(copyA, "Target req")
	sharedID := newID(copyA, "Shared v1")
	runCLI(t, copyA, "", "sync", originDir)

	copyB := filepath.Join(t.TempDir(), "copy-b")
	runCLI(t, filepath.Dir(copyB), "", "clone", originDir, "copy-b")
	setupGitConfig(t, copyB)

	// Side A: set x-owner=alice, add link to targetID, attach illustration "fig-a"
	attA := filepath.Join(t.TempDir(), "fig-a.txt")
	mustWriteFile(t, attA, []byte("diagram A"), 0644)
	runCLI(t, copyA, "", "modify", sharedID, "--x-owner", "alice", "-m", "owner alice")
	runCLI(t, copyA, "", "link", sharedID, "refines", targetID, "-m", "link A")
	runCLI(t, copyA, "", "attach", sharedID, attA, "--description", "Diagram A", "-m", "attach A")
	runCLI(t, copyA, "", "sync")

	// Side B: set x-owner=bob, attach illustration "fig-b"
	attB := filepath.Join(t.TempDir(), "fig-b.txt")
	mustWriteFile(t, attB, []byte("diagram B"), 0644)
	runCLI(t, copyB, "", "modify", sharedID, "--x-owner", "bob", "-m", "owner bob")
	runCLI(t, copyB, "", "attach", sharedID, attB, "--description", "Diagram B", "-m", "attach B")

	// Editor script #1: captures initial editor content, leaves conflict marker on first call
	// (with a sentinel comment), then on second call checks that sentinel is STILL present (edited text not lost!),
	// and then we quit -> temp file must be kept and its path named in output!
	captureDir := t.TempDir()
	initialCapture := filepath.Join(captureDir, "initial.txt")
	secondCapture := filepath.Join(captureDir, "second.txt")
	countFile := filepath.Join(captureDir, "count.txt")
	edScript := filepath.Join(captureDir, "editor.sh")
	script := `#!/bin/sh
f="$1"
if [ ! -f "` + countFile + `" ]; then
  echo 1 > "` + countFile + `"
  cp "$f" "` + initialCapture + `"
  echo "# USER_EDIT_SENTINEL" >> "$f"
else
  cp "$f" "` + secondCapture + `"
fi
exit 0
`
	mustWriteFile(t, edScript, []byte(script), 0755)
	t.Setenv("GIT_EDITOR", edScript)
	t.Setenv("SHALL_AGENT", "")

	// Choose edit (fails due to marker), choose edit again (sees sentinel, still has marker), then quit
	code, out, errOut := runCLIInteractive(t, copyB, "e\ne\nq\n", "sync")
	if code != 1 {
		t.Fatalf("expected exit 1 on quit after edit, got %d: out=%s err=%s", code, out, errOut)
	}

	// 1. Initial editor file must contain x-owner, links, and attachment (kwgjvkjnmnrkmpmp:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177, yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a)
	initBytes, err := os.ReadFile(initialCapture)
	if err != nil {
		t.Fatalf("editor was not invoked: %v (out=%s)", err, out)
	}
	initStr := string(initBytes)
	for _, want := range []string{"# field: x-owner", "# field: links", "# field: attachment", "refines " + targetID, "fig-a", "fig-b"} {
		if !strings.Contains(initStr, want) {
			t.Errorf("initial editor file missing %q:\n%s", want, initStr)
		}
	}

	// 2. Second editor call must preserve USER_EDIT_SENTINEL (xyzqssxgqkzpgxkv:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33)
	secBytes, err := os.ReadFile(secondCapture)
	if err != nil {
		t.Fatalf("second editor invocation missing: %v", err)
	}
	if !strings.Contains(string(secBytes), "USER_EDIT_SENTINEL") {
		t.Errorf("edited text was lost on retry! second file:\n%s", string(secBytes))
	}

	// 3. Output must name the kept temp file path and file must exist (hrnynjkqznqnrwgv:e4a2b07fd66875c53c0cc1882d94e0162740dd8fbfb8b4d8690da9c32b679375)
	combinedOut := out + errOut
	if !strings.Contains(combinedOut, "shall-conflict-") {
		t.Errorf("expected temp file path to be named after sync ended without success, got:\n%s", combinedOut)
	}
}

// Checks:
// - mtxmnwqpnpjjnsmv:8697b62f77ebc53636ec96c6c074dba7accb31b88bcec620f08db3bf2e8e84a1
func TestCheckHistoryPerformance(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mustGit(t, dir, "init", "--object-format=sha1", "-b", "main")
	setupGitConfig(t, dir)

	const numCommits = 40
	cfgBytes := []byte("spec-version = \"0.1\"\n")
	gaBytes := []byte("* -text\n")
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	author := "Perf Tester <perf@example.com>"

	var fi bytes.Buffer
	writeInline := func(path string, data []byte) {
		fmt.Fprintf(&fi, "M 100644 inline %s\ndata %d\n", path, len(data))
		fi.Write(data)
		fi.WriteByte('\n')
	}
	fmt.Fprintf(&fi, "commit refs/heads/main\nmark :1\ncommitter %s %d +0000\ndata 4\ninit\n", author, baseTime.Unix())
	writeInline("shall.toml", cfgBytes)
	writeInline("shall.index", nil)
	writeInline(".gitattributes", gaBytes)

	idxEntries := make([]core.IndexEntry, 0, numCommits)
	for i := range numCommits {
		var idBuf [16]byte
		v := uint64(i + 1)
		for j := 15; j >= 0; j-- {
			idBuf[j] = core.IDAlphabet[v&0xf]
			v >>= 4
		}
		id := string(idBuf[:])
		dt := baseTime.Add(time.Duration(i+1) * time.Second)
		req := &core.Requirement{
			ID:      id,
			Status:  core.StatusActive,
			Content: core.Content{Text: fmt.Sprintf("Perf req %d", i)},
		}
		ver, err := req.Content.Version()
		if err != nil {
			t.Fatalf("Version: %v", err)
		}
		entry := core.LogEntry{
			Prev:    []string{},
			Version: ver,
			Date:    dt,
			Author:  author,
			Message: "add",
			Set: map[string]any{
				"status":    core.StatusActive,
				"group":     []string{},
				"labels":    []string{},
				"rationale": "",
			},
		}
		eid, err := entry.ComputeID()
		if err != nil {
			t.Fatalf("ComputeID: %v", err)
		}
		entry.ID = eid
		idxEntries = append(idxEntries, core.IndexEntry{ID: id, Head: eid})

		mark := i + 2
		fmt.Fprintf(&fi, "commit refs/heads/main\nmark :%d\ncommitter %s %d +0000\ndata 3\nadd\nfrom :%d\n", mark, author, dt.Unix(), mark-1)
		writeInline("requirements/"+id+"/requirement.toml", core.FormatRequirementTOML(req))
		writeInline("requirements/"+id+"/log.toml", core.FormatLogTOML([]core.LogEntry{entry}))
		writeInline("shall.index", core.FormatIndex(idxEntries))
	}
	cmd := exec.CommandContext(t.Context(), "git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Stdin = &fi
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, string(out))
	}
	mustGit(t, dir, "checkout", "-f", "main")

	start := time.Now()
	code, out, errOut := runCLI(t, dir, "", "check", "--history", "--json")
	elapsed := time.Since(start)
	if code != 0 {
		t.Fatalf("check --history failed: %d %s %s", code, out, errOut)
	}
	if elapsed.Seconds() > 2.0 {
		t.Fatalf("check --history on 40 commits took %v (must be < 2s)", elapsed)
	}
	t.Logf("check --history on 41 commits took %v", elapsed)
}

// Checks:
// - gyyyhjxkrzwnjsjp:e77db0d2e59717c2deb442ad72bf77aad2f60c6d49184fa8158ef51465ca0497
func TestShowAndListWithUnknownKeyInRequirementToml(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	code, out, _ := runCLI(t, dir, "", "new", "--text", "Keep visible", "-m", "add", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s", code, out)
	}
	var newR struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(out), &newR)
	id := newR.Changed[0].ID

	// Inject an unknown key into requirement.toml
	reqPath := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml")
	orig, err := os.ReadFile(reqPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reqPath, append([]byte("unknown_key = \"oops\"\n"), orig...), 0644); err != nil {
		t.Fatal(err)
	}

	// show MUST succeed, output the requirement, and report the format error
	code, out, errOut := runCLI(t, dir, "", "show", id, "--json")
	if code != 0 {
		t.Fatalf("show failed on requirement with unknown key: %d out=%s err=%s", code, out, errOut)
	}
	validateJSONSchema(t, "show", []byte(out))
	if !strings.Contains(out, id) || !strings.Contains(out, `"format"`) {
		t.Errorf("show output missing id or format error: %s", out)
	}

	// list MUST succeed, include the requirement, and report the format error
	code, out, errOut = runCLI(t, dir, "", "list", "--json")
	if code != 0 {
		t.Fatalf("list failed on requirement with unknown key: %d out=%s err=%s", code, out, errOut)
	}
	validateJSONSchema(t, "list", []byte(out))
	if !strings.Contains(out, id) || !strings.Contains(out, `"format"`) {
		t.Errorf("list output missing id or format error: %s", out)
	}
}

// Checks:
// - zqwxgzrtppnpgwjt:cbac508009d1c5180910edf6cb2927c71b5887dcfa771d9a1d48502fa9f3d142
func TestSyncMineWithoutConflictFails(t *testing.T) {
	t.Parallel()
	originDir := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", "--object-format=sha1", originDir)

	dir := initTestRepo(t)
	_, out, _ := runCLI(t, dir, "", "new", "--text", "Req 1", "-m", "add", "--json")
	var r struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(out), &r)
	id := r.Changed[0].ID

	// Push initial commit to origin
	code, _, _ := runCLI(t, dir, "", "sync", originDir, "--json")
	if code != 0 {
		t.Fatalf("initial sync failed")
	}

	// Local commit ahead of origin (UpToDate = true, no conflicts)
	runCLI(t, dir, "", "modify", id, "--text", "Req 1 v2", "-m", "local change")

	// sync --mine <id> without a conflict MUST fail and NOT send!
	code, out, _ = runCLI(t, dir, "", "sync", "--mine", id, "-m", "no conflict", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for sync --mine without conflict, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))
}

// Checks:
// - jwhvzqrrpsyhghhh:8d8473e25774bf2be974ff51cdcb151db875f0fbbd36c71b202b7724301c7727
func TestSyncAndMergeReportAffectedOnFastForward(t *testing.T) {
	t.Parallel()
	originDir := filepath.Join(t.TempDir(), "origin.git")
	mustGit(t, "", "init", "--bare", "--object-format=sha1", originDir)

	copyA := initTestRepo(t)
	newID := func(dir, text string) string {
		_, out, _ := runCLI(t, dir, "", "new", "--text", text, "-m", "add", "--json")
		var r struct {
			Changed []struct {
				ID string `json:"id"`
			} `json:"changed"`
		}
		mustUnmarshal(t, []byte(out), &r)
		return r.Changed[0].ID
	}
	idA := newID(copyA, "Goal A")
	idB := newID(copyA, "Rule B")
	runCLI(t, copyA, "", "link", idB, "refines", idA, "-m", "B refines A")
	runCLI(t, copyA, "", "sync", originDir)

	copyB := filepath.Join(t.TempDir(), "copy-b")
	runCLI(t, filepath.Dir(copyB), "", "clone", originDir, "copy-b")
	setupGitConfig(t, copyB)

	// A modifies Goal A and syncs
	runCLI(t, copyA, "", "modify", idA, "--text", "Goal A changed", "-m", "update A")
	runCLI(t, copyA, "", "sync")

	// B syncs (fast-forward!) -> MUST report idB as affected
	code, out, errOut := runCLI(t, copyB, "", "sync", "--json")
	if code != 0 {
		t.Fatalf("sync B failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "sync", []byte(out))
	if !strings.Contains(out, `"affected"`) || !strings.Contains(out, idB) {
		t.Errorf("expected affected notice for %s on fast-forward sync, got: %s", idB, out)
	}

	// Same for plumbing merge (fast-forward!)
	_, brOut, _ := runCLI(t, copyA, "", "plumbing", "branch", "--json")
	var br struct {
		Current string `json:"current"`
	}
	mustUnmarshal(t, []byte(brOut), &br)
	runCLI(t, copyA, "", "plumbing", "branch", "feat")
	runCLI(t, copyA, "", "modify", idA, "--text", "Goal A changed again", "-m", "update A 2")
	runCLI(t, copyA, "", "plumbing", "branch", br.Current)

	code, out, errOut = runCLI(t, copyA, "", "plumbing", "merge", "feat", "--json")
	if code != 0 {
		t.Fatalf("plumbing merge failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "plumbing-merge", []byte(out))
	if !strings.Contains(out, `"affected"`) || !strings.Contains(out, idB) {
		t.Errorf("expected affected notice for %s on fast-forward plumbing merge, got: %s", idB, out)
	}
}

// Checks:
// - jrjjnhmwnwyhqjnp:a0bf219836f820e3a8c2b1bce81c59c20b93d29d3db96035a985aa5726d67640
func TestOutdatedAgainstSnapshotNewerAnchorIsUnknown(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, out, _ := runCLI(t, dir, "", "new", "--text", "Version 1", "-m", "v1", "--json")
	var r struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(out), &r)
	id := r.Changed[0].ID

	runCLI(t, dir, "", "snapshot", "new", "--name", "s1")

	_, out, _ = runCLI(t, dir, "", "modify", id, "--text", "Version 2", "-m", "v2", "--json")
	var m struct {
		Changed []struct {
			To string `json:"to"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(out), &m)
	v2 := m.Changed[0].To

	// v2 did not exist in snapshot s1 -> MUST be reported as "unknown", NOT "changed"
	code, out, _ := runCLI(t, dir, "", "outdated", id+":"+v2, "--snapshot", "s1", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1, got %d: %s", code, out)
	}
	validateJSONSchema(t, "outdated", []byte(out))
	if !strings.Contains(out, `"unknown"`) || strings.Contains(out, `"changed"`) {
		t.Errorf("expected unknown (not changed) for post-snapshot anchor, got: %s", out)
	}
}

// Checks:
// - nqjvwvnjpxhqgrkq:6b3d86e402525075b4a039a82b801e60056f15621dc0797e84d1ca4bddabe250
func TestRemoteJSONIncludesNewest(t *testing.T) {
	t.Parallel()
	partnerDir := initTestRepo(t)
	mainDir := initTestRepo(t)
	code, out, errOut := runCLI(t, mainDir, "", "remote", "add", "up", partnerDir, "--json")
	if code != 0 {
		t.Fatalf("remote add failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "remote", []byte(out))
	if !strings.Contains(out, `"newest"`) {
		t.Errorf("expected newest in remote JSON output, got: %s", out)
	}
}
