package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - 3d793ffc-e769-4d7d-bc18-4d35794890b9:e521a672e96228a89f01221986da2493fb772501312beb342e21b83c391de0ea
// - 450e9791-e64a-4fb6-a0eb-a1f92e332a52:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
// - 5e657f5b-ce78-4418-b224-18eecc9f5ff8:870e8560f4366ac28aaf2384402e270ebf8960eda00203c63f123f3531bf21b5
// - 6d2db5f9-73fb-42df-8d8c-f0243a8c1c33:0226d63983b32781029d3c9a1196327d718e726f90e663b55d602e86285b02a0
// - 777a5caa-4e5a-4d5b-a7fc-f65d65427067:156123d2e8a7227363d02780e0a71fb9c3f02ef0b3ee40d5d78bd99c9402a0e4
// - 8bf1132e-7b5b-4c67-a6bf-811bac17c7f6:25e5dad0276a98b03901e74954d41fa7827d88b14918aabf5388ccc70d8b436f
func TestBuild5Requirements(t *testing.T) {
	dir := initTestRepo(t)

	// 1. Removing undeclared group, label, field, partner all fail (3d793ffc)
	for _, args := range [][]string{
		{"group", "remove", "nope", "--json"},
		{"label", "remove", "nope", "--json"},
		{"field", "remove", "x-nope", "--json"},
		{"remote", "remove", "nope", "--json"},
	} {
		code, out, _ := runCLI(t, dir, "", args...)
		if code != 2 {
			t.Errorf("expected exit 2 for %v, got %d: %s", args, code, out)
		}
		validateJSONSchema(t, "error", []byte(out))
	}

	// 2. Duplicate label in --labels fails (8bf1132e)
	runCLI(t, dir, "", "label", "add", "hlr")
	code, out, _ := runCLI(t, dir, "", "new", "--text", "Dup label", "--labels", "hlr,hlr", "-m", "dup", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for duplicate --labels in new, got %d: %s", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "list", "--labels", "hlr,hlr", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for duplicate --labels in list, got %d: %s", code, out)
	}

	// 3. GIT_AUTHOR_DATE applies to commit and log entry (5e657f5b)
	t.Setenv("GIT_AUTHOR_DATE", "2026-05-01T12:34:56Z")
	code, out, errOut := runCLI(t, dir, "", "new", "--text", "Fixed date req", "--labels", "hlr", "-m", "fixed", "--json")
	if code != 0 {
		t.Fatalf("new with GIT_AUTHOR_DATE failed: %d %s %s", code, out, errOut)
	}
	var newR struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &newR)
	id := newR.Changed[0].ID

	code, out, _ = runCLI(t, dir, "", "show", id, "--json")
	if !strings.Contains(out, `"modified":"2026-05-01T12:34:56Z"`) {
		t.Errorf("expected modified date from GIT_AUTHOR_DATE, got: %s", out)
	}

	// 4. Snapshot omitted.versions only if >1 version existed at snapshot time (6d2db5f9)
	runCLI(t, dir, "", "snapshot", "new", "--name", "s1")
	runCLI(t, dir, "", "modify", id, "--text", "Updated after s1", "-m", "v2")

	// Current state has 2 versions -> omitted includes "versions"
	code, out, _ = runCLI(t, dir, "", "show", id, "--json")
	if code != 0 || !strings.Contains(out, `"versions"`) {
		t.Errorf("expected versions in omitted for current state: %s", out)
	}
	// Snapshot s1 had only 1 version -> omitted MUST NOT include "versions"
	code, out, _ = runCLI(t, dir, "", "show", id, "--snapshot", "s1", "--json")
	if code != 0 || strings.Contains(out, `"versions"`) {
		t.Errorf("omitted must not name versions in snapshot s1: %s", out)
	}

	// 5. No secondary findings when snapshot refs.txt hash is wrong (450e9791)
	snapEntries, _ := os.ReadDir(filepath.Join(dir, "snapshots"))
	refsPath := filepath.Join(dir, "snapshots", snapEntries[0].Name(), "refs.txt")
	_ = os.WriteFile(refsPath, []byte("not-valid-refs-at-all"), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 on tampered snapshot refs.txt, got %d", code)
	}
	var chkResp struct {
		Errors []struct {
			Code string `json:"code"`
		} `json:"errors"`
	}
	_ = json.Unmarshal([]byte(out), &chkResp)
	if len(chkResp.Errors) != 1 || chkResp.Errors[0].Code != "snapshot-hash" {
		t.Errorf("expected exactly 1 snapshot-hash error (no secondary format/snapshot-ref), got: %s", out)
	}
	_, _ = gitx.Run(dir, nil, "checkout", "HEAD", "--", ".")

	// 6. sync-needed on a new branch only counts commits in no origin branch (777a5caa)
	originDir := filepath.Join(t.TempDir(), "origin.git")
	_, _ = gitx.Run("", nil, "init", "--bare", "--object-format=sha1", originDir)
	code, _, errOut = runCLI(t, dir, "", "sync", originDir, "--json")
	if code != 0 {
		t.Fatalf("sync to origin failed: %d %s", code, errOut)
	}
	// Create a new local branch at the synced commit -> 0 unsent!
	code, out, errOut = runCLI(t, dir, "", "plumbing", "branch", "topic", "--json")
	if code != 0 {
		t.Fatalf("branch topic failed: %d %s %s", code, out, errOut)
	}
	if strings.Contains(out, `"sync-needed"`) {
		t.Errorf("new branch at synced commit should have 0 unsent, got: %s", out)
	}
	// Add 1 commit on topic -> unsent must be 1, not total history length!
	code, out, errOut = runCLI(t, dir, "", "new", "--text", "Topic req", "-m", "topic", "--json")
	if code != 0 {
		t.Fatalf("new on topic failed: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, `"unsent":1`) {
		t.Errorf("expected unsent:1 on topic branch, got: %s", out)
	}
}

// Checks:
// - 2c4a27bf-c543-48dd-8217-c4a9f5b9829c:ee92a7b559bbc1b15e5c6761b3c5fac7e3611daa1df94a81a57def13380a9116
func TestCheckHistory1000CommitsAnd1000Reqs(t *testing.T) {
	dir := t.TempDir()
	if _, err := gitx.Run(dir, nil, "init", "--object-format=sha1"); err != nil {
		t.Fatal(err)
	}
	setupGitConfig(t, dir)

	// Build 1000 commits adding 1000 valid requirements via git fast-import
	var fi bytes.Buffer
	author := "Perf Test <perf@example.org>"
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	cfgBytes, _ := core.FormatConfig(core.DefaultConfig())
	gaBytes := []byte("* -text\n")

	var idxEntries []core.IndexEntry
	writeInline := func(path string, data []byte) {
		fmt.Fprintf(&fi, "M 100644 inline %s\ndata %d\n", path, len(data))
		fi.Write(data)
		fi.WriteByte('\n')
	}

	// Commit 1: init
	fmt.Fprintf(&fi, "commit refs/heads/main\nmark :1\ncommitter %s %d +0000\ndata 4\ninit\n", author, baseTime.Unix())
	writeInline("shall.toml", cfgBytes)
	writeInline("shall.index", []byte{})
	writeInline(".gitattributes", gaBytes)

	// Commits 2..1001: 1000 requirements
	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("%08x-0000-4000-8000-%012x", i/65536, i)
		dt := baseTime.Add(time.Duration(i+1) * time.Second)
		req := &core.Requirement{
			ID:     id,
			Status: core.StatusActive,
			Content: core.Content{
				Text: fmt.Sprintf("Requirement number %d must hold.", i),
			},
		}
		ver, _ := req.Content.Version()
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
		eid, _ := entry.ComputeID()
		entry.ID = eid
		idxEntries = append(idxEntries, core.IndexEntry{ID: id, Head: eid})

		reqBytes := core.FormatRequirementTOML(req)
		logBytes := core.FormatLogTOML([]core.LogEntry{entry})
		idxBytes := core.FormatIndex(idxEntries)

		mark := i + 2
		fmt.Fprintf(&fi, "commit refs/heads/main\nmark :%d\ncommitter %s %d +0000\ndata 3\nadd\nfrom :%d\n", mark, author, dt.Unix(), mark-1)
		writeInline("requirements/"+id+"/requirement.toml", reqBytes)
		writeInline("requirements/"+id+"/log.toml", logBytes)
		writeInline("shall.index", idxBytes)
	}

	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Stdin = &fi
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import failed: %v\n%s", err, string(out))
	}
	if _, err := gitx.Run(dir, nil, "checkout", "-f", "main"); err != nil {
		t.Fatalf("git checkout main: %v", err)
	}

	start := time.Now()
	code, out, errOut := runCLI(t, dir, "", "check", "--history", "--json")
	elapsed := time.Since(start)
	if code != 0 {
		t.Fatalf("check --history failed on 1000-commit repo: code=%d out=%s err=%s", code, out, errOut)
	}
	t.Logf("1000 commits / 1000 requirements: shall check --history took %v", elapsed)
	if elapsed > 10*time.Second {
		t.Fatalf("check --history took %v, exceeding 10s limit", elapsed)
	}
}

// Checks:
// - a5e5de60-0353-4af5-8131-2b9a902f86e3:981b0e4b101ba5709fa91de4eb81a17149ce404eef5e06fc34dc07e1356b94be
// - 953bcef7-abb6-4081-80ef-fc0db73d8199:31d516ea5271fb5eb92b48c0ee05d70ae15926f10c9cb68e5cdbcacbcb8f6bcc
// - 319a12dd-3449-45da-a42d-7a8977f6e584:141d2f6a6133565d9f72cb9fd4e269ab89212b1235e264e9e5ed6ded60e40525
// - 3eaf99ca-f0f3-42f0-947f-2e7ad02efd03:77712bff606f0387e6237fa257b6c80adc2ce04e9bdf7f51863c3357c1cfefa3
// - 26aa1643-0fa6-4b02-8787-0bb73dabb2c5:158e8c2dfa6dca06f445f9a4b0a4ebd7d49e6994c02e61ee645204d076cae69d
// - 5115673e-baa4-4692-af8b-41c1545fe7fd:308b9a13d2f4439dfe55bdf25082d5fadd647a582be372dffd6ad583a05401d3
// - f06714c5-1c63-4aef-92fd-6e12dcd81502:b1975699faf889ca1b0d78acaa7b85dcbbfdb028d55c1e3f8896b3c07bf13fdb
// - 7ccf2ecc-ba16-44e2-883e-d674cb237958:401a57c56478f467a53ac86f2804522b91a2529b1fdf9b1d8e8f5b9220002f28
// - 841b95ec-19cb-4381-bb8c-57514d595dca:fce8b0811f505589d82b145df6206a0761a2ec83847b9d32845cbf5b025f5c2e
// - 0ae7505d-3c5d-461c-8a81-45edb19ede50:1c908647ff4de42d8bc34eb79a6c7a245ead2209c633a7672f1cb5737b9cc802
// - 675979d9-d935-4629-b182-6732790f7d78:38acf8b64a100220100ab1dfc38aa0332644bb0a868c4c460c3dcd1c5581d564
// - cde68f0b-49d9-4f80-9cbd-4a0b71eb9112:188d774df68e113d38180698e12f58e466c1c61c8536cf4873abaf0155df10b5
// - 5e44f438-3d22-48a3-90d3-8eb7f92c27b5:504ee5cfd38fe32a451b450331c1813e66b0f9a351710b2b9d6796ce4c69eaaa
func TestSafetyAndCheckRules(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "g1")
	runCLI(t, dir, "", "label", "add", "l1")
	_, out, _ := runCLI(t, dir, "", "new", "--text", "Req 1", "--group", "g1", "--labels", "l1", "-m", "add", "--json")
	var r struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &r)
	id := r.Changed[0].ID

	// 1. Cannot remove group or label while used (3eaf99ca)
	if code, _, _ := runCLI(t, dir, "", "group", "remove", "g1", "--json"); code != 2 {
		t.Errorf("expected exit 2 removing used group")
	}
	if code, _, _ := runCLI(t, dir, "", "label", "remove", "l1", "--json"); code != 2 {
		t.Errorf("expected exit 2 removing used label")
	}

	// 2. Write command fails if Shall file has uncommitted changes (a5e5de60)
	_ = os.WriteFile(filepath.Join(dir, "requirements", "stray.txt"), []byte("x"), 0644)
	if code, _, _ := runCLI(t, dir, "", "new", "--text", "Blocked", "-m", "x", "--json"); code != 2 {
		t.Errorf("expected exit 2 with untracked file in requirements/")
	}
	_ = os.Remove(filepath.Join(dir, "requirements", "stray.txt"))

	// 3. Write command fails in invalid repository (953bcef7, 319a12dd)
	_ = os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.toml text\n"), 0644)
	_, _ = gitx.Run(dir, nil, "add", ".gitattributes")
	_, _ = gitx.Run(dir, nil, "commit", "--no-verify", "-m", "break repo")
	if code, _, _ := runCLI(t, dir, "", "new", "--text", "Blocked", "-m", "x", "--json"); code != 2 {
		t.Errorf("expected exit 2 in invalid repository")
	}
	runCLI(t, dir, "", "recover")

	// 4. clone fails if directory exists and is not empty (26aa1643)
	nonEmpty := t.TempDir()
	_ = os.WriteFile(filepath.Join(nonEmpty, "keep.txt"), []byte("hi"), 0644)
	if code, _, _ := runCLI(t, t.TempDir(), "", "clone", dir, nonEmpty, "--json"); code != 2 {
		t.Errorf("expected exit 2 cloning into non-empty directory")
	}

	// 5. sync fails if origin has unrelated history (5115673e)
	otherRepo := initTestRepo(t)
	if code, _, _ := runCLI(t, dir, "", "sync", otherRepo, "--json"); code != 2 {
		t.Errorf("expected exit 2 syncing with unrelated origin")
	}

	// 6. sync fails if origin history is rewritten (f06714c5)
	originDir := filepath.Join(t.TempDir(), "origin.git")
	_, _ = gitx.Run("", nil, "init", "--bare", "--object-format=sha1", originDir)
	runCLI(t, dir, "", "sync", originDir)
	// Force-push an unrelated commit to origin
	_, _ = gitx.Run(otherRepo, nil, "push", "--force", originDir, "HEAD:refs/heads/master")
	_, _ = gitx.Run(otherRepo, nil, "push", "--force", originDir, "HEAD:refs/heads/main")
	if code, _, _ := runCLI(t, dir, "", "sync", "--json"); code != 2 {
		t.Errorf("expected exit 2 when origin was rewritten")
	}

	// 7. show --attachment fails if file hash mismatches (841b95ec)
	attSrc := filepath.Join(t.TempDir(), "note.txt")
	_ = os.WriteFile(attSrc, []byte("original"), 0644)
	runCLI(t, dir, "", "attach", id, attSrc, "--description", "Note", "-m", "att")
	attDir := filepath.Join(dir, "requirements", id, "attachments")
	attFiles, _ := os.ReadDir(attDir)
	_ = os.WriteFile(filepath.Join(attDir, attFiles[0].Name()), []byte("corrupted"), 0644)
	if code, _, _ := runCLI(t, dir, "", "show", id, "--attachment", "note"); code != 2 {
		t.Errorf("expected exit 2 on corrupted attachment hash")
	}
	_, _ = gitx.Run(dir, nil, "checkout", "HEAD", "--", ".")

	// 8. remote-missing reported by check, does NOT block write commands (0ae7505d, 675979d9)
	partnerDir := initTestRepo(t)
	runCLI(t, dir, "", "remote", "add", "p1", partnerDir)
	// Delete cached partner mirror
	_ = os.RemoveAll(filepath.Join(dir, ".git", "shall", "partners"))
	code, out, _ := runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"remote-missing"`) {
		t.Errorf("expected remote-missing error from check: code=%d out=%s", code, out)
	}
	if code, out, errOut := runCLI(t, dir, "", "new", "--text", "Allowed despite remote-missing", "-m", "ok", "--json"); code != 0 {
		t.Errorf("write command should succeed despite remote-missing: %d %s %s", code, out, errOut)
	}
}
