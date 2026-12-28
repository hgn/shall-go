package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
func TestCheckSingleCause450e9791(t *testing.T) {
	t.Parallel()
	runCheck := func(t *testing.T, dir string) []struct {
		Code    string   `json:"code"`
		Message string   `json:"message"`
		IDs     []string `json:"ids"`
	} {
		t.Helper()
		code, out, errOut := runCLI(t, dir, "", "check", "--json")
		if code != 1 {
			t.Fatalf("expected exit 1 from check, got %d: out=%s err=%s", code, out, errOut)
		}
		var res struct {
			Errors []struct {
				Code    string   `json:"code"`
				Message string   `json:"message"`
				IDs     []string `json:"ids"`
			} `json:"errors"`
		}
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("unmarshal check output: %v (raw=%s)", err, out)
		}
		return res.Errors
	}

	newReq := func(t *testing.T, dir, text string) string {
		t.Helper()
		code, out, errOut := runCLI(t, dir, "", "new", "--text", text, "-m", "init", "--json")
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

	// 1a. Unknown key in requirement.toml (even with attachment) -> exactly 1 format error
	t.Run("unknown-key-in-requirement-toml", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "Hello")
		attFile := filepath.Join(t.TempDir(), "a.txt")
		mustWriteFile(t, attFile, []byte("hello att\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "d", "--content", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml")
		b := mustReadFile(t, p)
		mustWriteFile(t, p, append(b, []byte("\nunknown-key = \"x\"\n")...), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 1b. Invalid TOML in requirement.toml (even with attachment) -> exactly 1 format error
	t.Run("invalid-toml-in-requirement-toml", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "Hello")
		attFile := filepath.Join(t.TempDir(), "a.txt")
		mustWriteFile(t, attFile, []byte("hello att\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "d", "--content", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml")
		mustWriteFile(t, p, []byte("not valid [ toml ===\n"), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 1c. Unnormalized string (NFD) in requirement.toml (even with attachment) -> exactly 1 format error
	t.Run("unnormalized-string-in-requirement-toml", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "Hello")
		attFile := filepath.Join(t.TempDir(), "a.txt")
		mustWriteFile(t, attFile, []byte("hello att\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "d", "--content", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml")
		b := mustReadFile(t, p)
		// Replace "Hello" with NFD "e\u0301"
		s := strings.Replace(string(b), "Hello", "e\u0301", 1)
		mustWriteFile(t, p, []byte(s), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 2. Duplicate link in requirement.toml -> only link-duplicate (no log-replay)
	t.Run("duplicate-link", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id1 := newReq(t, dir, "One")
		id2 := newReq(t, dir, "Two")
		if code, out, errOut := runCLI(t, dir, "", "link", id1, "refines", id2, "-m", "link", "--json"); code != 0 {
			t.Fatalf("link failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id1), "requirement.toml")
		b := mustReadFile(t, p)
		// Duplicate the [[link]] block
		s := string(b)
		idx := strings.Index(s, "[[link]]")
		if idx < 0 {
			t.Fatalf("expected [[link]] in requirement.toml:\n%s", s)
		}
		block := s[idx:]
		mustWriteFile(t, p, []byte(s+"\n"+block), 0644)
		errs := runCheck(t, dir)
		for _, e := range errs {
			if e.Code == "log-replay" {
				t.Fatalf("duplicate link must not also report log-replay, got: %+v", errs)
			}
		}
		if len(errs) != 1 || errs[0].Code != "link-duplicate" {
			t.Fatalf("expected 1 link-duplicate error, got %d: %+v", len(errs), errs)
		}
	})

	// 3. Edited content in requirement.toml -> only log-replay (no version-missing)
	t.Run("edited-content", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "Original text")
		p := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml")
		b := mustReadFile(t, p)
		s := strings.Replace(string(b), "Original text", "Tampered text", 1)
		mustWriteFile(t, p, []byte(s), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "log-replay" {
			t.Fatalf("expected 1 log-replay error, got %d: %+v", len(errs), errs)
		}
	})

	// 4. Wrong file in attachments/ (wrong content for hash, or unexpected filename) -> only 1 error
	t.Run("wrong-attachment-file", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "With att")
		attFile := filepath.Join(t.TempDir(), "spec.txt")
		mustWriteFile(t, attFile, []byte("attachment body\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "spec", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		attDir := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "attachments")
		entries := mustReadDir(t, attDir)
		if len(entries) != 1 {
			t.Fatalf("expected 1 attachment file, got %d", len(entries))
		}
		// Corrupt the attachment file content
		mustWriteFile(t, filepath.Join(attDir, entries[0].Name()), []byte("corrupted\n"), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "attachment-hash" {
			t.Fatalf("expected 1 attachment-hash error, got %d: %+v", len(errs), errs)
		}
		// Now replace with a wrong filename (valid 64-hex hash not referenced)
		mustRemove(t, filepath.Join(attDir, entries[0].Name()))
		wrongHash := strings.Repeat("a", 64)
		mustWriteFile(t, filepath.Join(attDir, wrongHash), []byte("wrong\n"), 0644)
		errs2 := runCheck(t, dir)
		// Here the real attachment is missing AND wrongHash is unreferenced/corrupt;
		// specifically check that a single wrong-content unreferenced file does not give BOTH attachment-hash AND format!
		mustRemove(t, filepath.Join(attDir, wrongHash))
		// Restore original attachment and add one extra bogus file with valid 64-hex name
		mustWriteFile(t, filepath.Join(attDir, entries[0].Name()), []byte("attachment body\n"), 0644)
		mustWriteFile(t, filepath.Join(attDir, wrongHash), []byte("not matching hash\n"), 0644)
		errs3 := runCheck(t, dir)
		if len(errs3) != 1 {
			t.Fatalf("expected 1 error for extra wrong file in attachments/, got %d: %+v", len(errs3), errs3)
		}
		_ = errs2
	})

	// 5. Wrong date in log.toml -> only format (no snapshot-ref)
	t.Run("wrong-date-in-log", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "Snap req")
		if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s1", "--json"); code != 0 {
			t.Fatalf("snapshot failed: %d %s %s", code, out, errOut)
		}
		lp := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "log.toml")
		b := mustReadFile(t, lp)
		// Corrupt the date field
		s := strings.Replace(string(b), "date = 20", "date = \"not-a-date\" # 20", 1)
		mustWriteFile(t, lp, []byte(s), 0644)
		errs := runCheck(t, dir)
		for _, e := range errs {
			if e.Code == "snapshot-ref" {
				t.Fatalf("wrong date in log must not also report snapshot-ref, got: %+v", errs)
			}
		}
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 6. Missing requirement referenced by multiple snapshots -> not reported once per snapshot
	t.Run("missing-requirement-multiple-snapshots", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		id := newReq(t, dir, "Will vanish")
		if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s1", "--json"); code != 0 {
			t.Fatalf("snapshot 1 failed: %d %s %s", code, out, errOut)
		}
		if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s2", "--json"); code != 0 {
			t.Fatalf("snapshot 2 failed: %d %s %s", code, out, errOut)
		}
		// Delete the requirement directory (leaving shall.index and both snapshots pointing to it)
		mustRemoveAll(t, filepath.Join(dir, "requirements", core.StripReqIDPrefix(id)))
		errs := runCheck(t, dir)
		snapRefCount := 0
		for _, e := range errs {
			if e.Code == "snapshot-ref" {
				snapRefCount++
			}
		}
		if snapRefCount > 0 {
			t.Fatalf("missing requirement (already reported by index) must not also report snapshot-ref per snapshot, got: %+v", errs)
		}
		if len(errs) != 1 || errs[0].Code != "index" {
			t.Fatalf("expected 1 index error for missing requirement, got %d: %+v", len(errs), errs)
		}
	})
}

// Checks:
// - mqsqwpssnpvnvpvy:8e274e51748ced8803b775fc1849784fe0b27c77c7a7a46d25fb1c053031fd18
func TestDefaultCommitMessages4797c699(t *testing.T) {
	t.Parallel()
	t.Run("field-add-includes-options", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		code, out, errOut := runCLI(t, dir, "", "field", "add", "x-prio", "--type", "integer", "--default", "1", "--content", "--json")
		if code != 0 {
			t.Fatalf("field add failed: %d %s %s", code, out, errOut)
		}
		msg, err := gitx.Run(dir, nil, "log", "-1", "--format=%s")
		if err != nil {
			t.Fatal(err)
		}
		msg = strings.TrimSpace(msg)
		for _, want := range []string{"field add x-prio", "--type integer", "--default 1", "--content"} {
			if !strings.Contains(msg, want) {
				t.Errorf("field add default commit message %q missing %q", msg, want)
			}
		}
	})

	t.Run("recover-no-invented-commit-id", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		if code, out, errOut := runCLI(t, dir, "", "new", "--text", "Good", "-m", "add", "--json"); code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		// Break shall.toml in a bad commit
		mustWriteFile(t, filepath.Join(dir, "shall.toml"), []byte("broken = [\n"), 0644)
		mustGit(t, dir, "add", "shall.toml")
		mustGit(t, dir, "commit", "--no-verify", "-m", "bad commit")

		code, out, errOut := runCLI(t, dir, "", "recover", "--json")
		if code != 0 {
			t.Fatalf("recover failed: %d %s %s", code, out, errOut)
		}
		msg, err := gitx.Run(dir, nil, "log", "-1", "--format=%s")
		if err != nil {
			t.Fatal(err)
		}
		msg = strings.TrimSpace(msg)
		if msg != "recover" {
			t.Errorf("recover default commit message = %q, want %q", msg, "recover")
		}
	})
}

// Checks:
// - pqprpyjgsjvymtzz:2d2b095325e9c413be81b882fe1cf51c4429591a33e4def92c316bac0912a834
func TestSyncConflictShowsAllDifferingFields67686e20(t *testing.T) {
	t.Parallel()
	bare := filepath.Join(t.TempDir(), "remote.git")
	if _, err := gitx.Run("", nil, "init", "--bare", bare); err != nil {
		t.Fatal(err)
	}
	dirA := initTestRepo(t)
	if code, out, errOut := runCLI(t, dirA, "", "field", "add", "x-prio", "--type", "integer", "--default", "0", "--json"); code != 0 {
		t.Fatalf("field add failed: %d %s %s", code, out, errOut)
	}
	newReq := func(dir, text string) string {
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
	id1 := newReq(dirA, "Main req")
	id2 := newReq(dirA, "Target A")
	id3 := newReq(dirA, "Target B")

	mustGit(t, dirA, "remote", "add", "origin", bare)
	_, brOut, _ := runCLI(t, dirA, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	mustUnmarshal(t, []byte(brOut), &br)
	if _, err := gitx.Run(dirA, nil, "push", "-u", "origin", br.Current); err != nil {
		t.Fatal(err)
	}

	dirB := filepath.Join(t.TempDir(), "cloneB")
	if code, out, errOut := runCLI(t, t.TempDir(), "", "clone", bare, dirB, "--json"); code != 0 {
		t.Fatalf("clone failed: %d %s %s", code, out, errOut)
	}
	mustGit(t, dirB, "config", "user.name", "Test B")
	mustGit(t, dirB, "config", "user.email", "b@example.com")

	// Side B changes links, attachment, and custom field x-prio
	attB := filepath.Join(t.TempDir(), "b.txt")
	mustWriteFile(t, attB, []byte("from B\n"), 0644)
	if code, out, errOut := runCLI(t, dirB, "", "link", id1, "refines", id3, "-m", "link B", "--json"); code != 0 {
		t.Fatalf("link B failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, dirB, "", "attach", id1, attB, "--description", "att B", "-m", "att B", "--json"); code != 0 {
		t.Fatalf("attach B failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, dirB, "", "modify", id1, "--x-prio", "2", "-m", "prio B", "--json"); code != 0 {
		t.Fatalf("modify B failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, dirB, "", "sync", "--json"); code != 0 {
		t.Fatalf("sync B failed: %d %s %s", code, out, errOut)
	}

	// Side A changes links, attachment, and custom field x-prio differently
	attA := filepath.Join(t.TempDir(), "a.txt")
	mustWriteFile(t, attA, []byte("from A\n"), 0644)
	if code, out, errOut := runCLI(t, dirA, "", "link", id1, "refines", id2, "-m", "link A", "--json"); code != 0 {
		t.Fatalf("link A failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, dirA, "", "attach", id1, attA, "--description", "att A", "-m", "att A", "--json"); code != 0 {
		t.Fatalf("attach A failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, dirA, "", "modify", id1, "--x-prio", "1", "-m", "prio A", "--json"); code != 0 {
		t.Fatalf("modify A failed: %d %s %s", code, out, errOut)
	}

	// Run sync in text mode (non-interactive): must exit 1 and show links, attachment, and x-prio
	code, out, errOut := runCLI(t, dirA, "", "sync")
	if code != 1 {
		t.Fatalf("expected exit 1 on conflict, got %d: out=%s err=%s", code, out, errOut)
	}
	for _, want := range []string{"links", "attachment", "x-prio"} {
		if !strings.Contains(out, want) {
			t.Errorf("sync conflict text output missing differing field %q:\n%s", want, out)
		}
	}
}

// Checks:
// - htrmwhmhkhzyqtsp:47e9e2bcfacc683209e0d0c0e6dc5e0444dd35086e383592b8b6e553f94dc70d
func TestShowInvalidTOMLReportsErrors1a84c141(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	code, out, errOut := runCLI(t, dir, "", "new", "--text", "Valid", "-m", "add", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s %s", code, out, errOut)
	}
	var r struct {
		Changed []struct {
			ID string `json:"id"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(out), &r)
	id := r.Changed[0].ID

	// Corrupt requirement.toml with invalid TOML
	p := filepath.Join(dir, "requirements", core.StripReqIDPrefix(id), "requirement.toml")
	mustWriteFile(t, p, []byte("invalid [ toml ===\n"), 0644)

	code, out, _ = runCLI(t, dir, "", "show", id, "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for invalid TOML show, got %d: %s", code, out)
	}
	var errResp struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Code string `json:"code"`
			} `json:"errors"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &errResp); err != nil {
		t.Fatalf("unmarshal error JSON: %v (raw=%s)", err, out)
	}
	if len(errResp.Error.Errors) == 0 {
		t.Fatalf("expected error.errors to be non-empty on invalid TOML show, got: %s", out)
	}
	if errResp.Error.Errors[0].Code != "format" {
		t.Errorf("expected format error code, got: %+v", errResp.Error.Errors)
	}
}

// Checks:
// - gjkgyypxmvgyzsxk:619ed683574c89ec3da7af2d1c6f6d7117f281081d5ba62a92a765ce3f05dee2
func TestPerf1000Requirements0230ee6d(t *testing.T) {
	dir := initTestRepo(t)
	const n = 1000
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	var idxEntries []core.IndexEntry
	var targetID string
	for i := 0; i < n; i++ {
		var buf [16]byte
		v := uint64(i + 1)
		for j := 15; j >= 0; j-- {
			buf[j] = core.IDAlphabet[v&0xf]
			v >>= 4
		}
		id := string(buf[:])
		if i == n/2 {
			targetID = id
		}
		req := &core.Requirement{
			ID:     id,
			Status: core.StatusActive,
			Group:  []string{},
			Labels: []string{},
			Content: core.Content{
				Text: fmt.Sprintf("Requirement number %d shall hold.", i+1),
			},
		}
		ver, err := req.Content.Version()
		if err != nil {
			t.Fatal(err)
		}
		entry := core.LogEntry{
			Prev:    []string{},
			Version: ver,
			Date:    baseTime.Add(time.Duration(i) * time.Second),
			Author:  "Perf Tester <perf@example.com>",
			Message: "seed",
			Set: map[string]any{
				"status":    core.StatusActive,
				"group":     []string{},
				"labels":    []string{},
				"rationale": "",
			},
		}
		eid, err := entry.ComputeID()
		if err != nil {
			t.Fatal(err)
		}
		entry.ID = eid
		reqDir := filepath.Join(dir, "requirements", id)
		if err := os.MkdirAll(reqDir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(reqDir, "requirement.toml"), core.FormatRequirementTOML(req), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(reqDir, "log.toml"), core.FormatLogTOML([]core.LogEntry{entry}), 0644); err != nil {
			t.Fatal(err)
		}
		idxEntries = append(idxEntries, core.IndexEntry{ID: id, Head: eid})
	}
	sort.Slice(idxEntries, func(i, j int) bool { return idxEntries[i].ID < idxEntries[j].ID })
	if err := os.WriteFile(filepath.Join(dir, "shall.index"), core.FormatIndex(idxEntries), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.Run(dir, []string{"SHALL_COMMIT=1"}, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.Run(dir, []string{"SHALL_COMMIT=1"}, "commit", "-m", "seed 1000 requirements"); err != nil {
		t.Fatal(err)
	}

	// Measure list
	t0 := time.Now()
	code, out, errOut := runCLI(t, dir, "", "list", "--json")
	dList := time.Since(t0)
	if code != 0 {
		t.Fatalf("list failed: %d %s %s", code, out, errOut)
	}

	// Measure show
	t0 = time.Now()
	code, out, errOut = runCLI(t, dir, "", "show", targetID, "--json")
	dShow := time.Since(t0)
	if code != 0 {
		t.Fatalf("show failed: %d %s %s", code, out, errOut)
	}

	// Measure modify
	t0 = time.Now()
	code, out, errOut = runCLI(t, dir, "", "modify", targetID, "--text", "Updated requirement text.", "-m", "perf update", "--json")
	dModify := time.Since(t0)
	if code != 0 {
		t.Fatalf("modify failed: %d %s %s", code, out, errOut)
	}

	t.Logf("1000 requirements timings: list=%v show=%v modify=%v", dList, dShow, dModify)
	limit := 3 * time.Second
	if raceDetectorEnabled || runtime.GOOS == "windows" {
		limit = 10 * time.Second
	}
	if dList > limit {
		t.Errorf("list took %v (> %v)", dList, limit)
	}
	if dShow > limit {
		t.Errorf("show took %v (> %v)", dShow, limit)
	}
	if dModify > limit {
		t.Errorf("modify took %v (> %v)", dModify, limit)
	}
}
