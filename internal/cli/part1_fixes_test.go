package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks:
// - 450e9791-e64a-4fb6-a0eb-a1f92e332a52:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761
func TestCheckSingleCause450e9791(t *testing.T) {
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
		_ = json.Unmarshal([]byte(out), &r)
		return r.Changed[0].ID
	}

	// 1a. Unknown key in requirement.toml (even with attachment) -> exactly 1 format error
	t.Run("unknown-key-in-requirement-toml", func(t *testing.T) {
		dir := initTestRepo(t)
		id := newReq(t, dir, "Hello")
		attFile := filepath.Join(t.TempDir(), "a.txt")
		_ = os.WriteFile(attFile, []byte("hello att\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "d", "--content", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", id, "requirement.toml")
		b, _ := os.ReadFile(p)
		_ = os.WriteFile(p, append(b, []byte("\nunknown-key = \"x\"\n")...), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 1b. Invalid TOML in requirement.toml (even with attachment) -> exactly 1 format error
	t.Run("invalid-toml-in-requirement-toml", func(t *testing.T) {
		dir := initTestRepo(t)
		id := newReq(t, dir, "Hello")
		attFile := filepath.Join(t.TempDir(), "a.txt")
		_ = os.WriteFile(attFile, []byte("hello att\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "d", "--content", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", id, "requirement.toml")
		_ = os.WriteFile(p, []byte("not valid [ toml ===\n"), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 1c. Unnormalized string (NFD) in requirement.toml (even with attachment) -> exactly 1 format error
	t.Run("unnormalized-string-in-requirement-toml", func(t *testing.T) {
		dir := initTestRepo(t)
		id := newReq(t, dir, "Hello")
		attFile := filepath.Join(t.TempDir(), "a.txt")
		_ = os.WriteFile(attFile, []byte("hello att\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "d", "--content", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", id, "requirement.toml")
		b, _ := os.ReadFile(p)
		// Replace "Hello" with NFD "e\u0301"
		s := strings.Replace(string(b), "Hello", "e\u0301", 1)
		_ = os.WriteFile(p, []byte(s), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "format" {
			t.Fatalf("expected 1 format error, got %d: %+v", len(errs), errs)
		}
	})

	// 2. Duplicate link in requirement.toml -> only link-duplicate (no log-replay)
	t.Run("duplicate-link", func(t *testing.T) {
		dir := initTestRepo(t)
		id1 := newReq(t, dir, "One")
		id2 := newReq(t, dir, "Two")
		if code, out, errOut := runCLI(t, dir, "", "link", id1, "refines", id2, "-m", "link", "--json"); code != 0 {
			t.Fatalf("link failed: %d %s %s", code, out, errOut)
		}
		p := filepath.Join(dir, "requirements", id1, "requirement.toml")
		b, _ := os.ReadFile(p)
		// Duplicate the [[link]] block
		s := string(b)
		idx := strings.Index(s, "[[link]]")
		if idx < 0 {
			t.Fatalf("expected [[link]] in requirement.toml:\n%s", s)
		}
		block := s[idx:]
		_ = os.WriteFile(p, []byte(s+"\n"+block), 0644)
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
		dir := initTestRepo(t)
		id := newReq(t, dir, "Original text")
		p := filepath.Join(dir, "requirements", id, "requirement.toml")
		b, _ := os.ReadFile(p)
		s := strings.Replace(string(b), "Original text", "Tampered text", 1)
		_ = os.WriteFile(p, []byte(s), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "log-replay" {
			t.Fatalf("expected 1 log-replay error, got %d: %+v", len(errs), errs)
		}
	})

	// 4. Wrong file in attachments/ (wrong content for hash, or unexpected filename) -> only 1 error
	t.Run("wrong-attachment-file", func(t *testing.T) {
		dir := initTestRepo(t)
		id := newReq(t, dir, "With att")
		attFile := filepath.Join(t.TempDir(), "spec.txt")
		_ = os.WriteFile(attFile, []byte("attachment body\n"), 0644)
		if code, out, errOut := runCLI(t, dir, "", "attach", id, attFile, "--description", "spec", "-m", "att", "--json"); code != 0 {
			t.Fatalf("attach failed: %d %s %s", code, out, errOut)
		}
		attDir := filepath.Join(dir, "requirements", id, "attachments")
		entries, _ := os.ReadDir(attDir)
		if len(entries) != 1 {
			t.Fatalf("expected 1 attachment file, got %d", len(entries))
		}
		// Corrupt the attachment file content
		_ = os.WriteFile(filepath.Join(attDir, entries[0].Name()), []byte("corrupted\n"), 0644)
		errs := runCheck(t, dir)
		if len(errs) != 1 || errs[0].Code != "attachment-hash" {
			t.Fatalf("expected 1 attachment-hash error, got %d: %+v", len(errs), errs)
		}
		// Now replace with a wrong filename (valid 64-hex hash not referenced)
		_ = os.Remove(filepath.Join(attDir, entries[0].Name()))
		wrongHash := strings.Repeat("a", 64)
		_ = os.WriteFile(filepath.Join(attDir, wrongHash), []byte("wrong\n"), 0644)
		errs2 := runCheck(t, dir)
		// Here the real attachment is missing AND wrongHash is unreferenced/corrupt;
		// specifically check that a single wrong-content unreferenced file does not give BOTH attachment-hash AND format!
		_ = os.Remove(filepath.Join(attDir, wrongHash))
		// Restore original attachment and add one extra bogus file with valid 64-hex name
		_ = os.WriteFile(filepath.Join(attDir, entries[0].Name()), []byte("attachment body\n"), 0644)
		_ = os.WriteFile(filepath.Join(attDir, wrongHash), []byte("not matching hash\n"), 0644)
		errs3 := runCheck(t, dir)
		if len(errs3) != 1 {
			t.Fatalf("expected 1 error for extra wrong file in attachments/, got %d: %+v", len(errs3), errs3)
		}
		_ = errs2
	})

	// 5. Wrong date in log.toml -> only format (no snapshot-ref)
	t.Run("wrong-date-in-log", func(t *testing.T) {
		dir := initTestRepo(t)
		id := newReq(t, dir, "Snap req")
		if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s1", "--json"); code != 0 {
			t.Fatalf("snapshot failed: %d %s %s", code, out, errOut)
		}
		lp := filepath.Join(dir, "requirements", id, "log.toml")
		b, _ := os.ReadFile(lp)
		// Corrupt the date field
		s := strings.Replace(string(b), "date = 20", "date = \"not-a-date\" # 20", 1)
		_ = os.WriteFile(lp, []byte(s), 0644)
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
		dir := initTestRepo(t)
		id := newReq(t, dir, "Will vanish")
		if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s1", "--json"); code != 0 {
			t.Fatalf("snapshot 1 failed: %d %s %s", code, out, errOut)
		}
		if code, out, errOut := runCLI(t, dir, "", "snapshot", "new", "--name", "s2", "--json"); code != 0 {
			t.Fatalf("snapshot 2 failed: %d %s %s", code, out, errOut)
		}
		// Delete the requirement directory (leaving shall.index and both snapshots pointing to it)
		_ = os.RemoveAll(filepath.Join(dir, "requirements", id))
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
