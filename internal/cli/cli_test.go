package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// validateJSONSchema validates raw JSON output against testdata/schemas/<schemaName>.json.
func validateJSONSchema(t *testing.T, schemaName string, jsonBytes []byte) {
	t.Helper()
	schemasDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "schemas"))
	if err != nil {
		t.Fatalf("abs schemas dir: %v", err)
	}
	c := jsonschema.NewCompiler()
	schemaPath := filepath.Join(schemasDir, schemaName+".json")
	sch, err := c.Compile(schemaPath)
	if err != nil {
		t.Fatalf("compile schema %s: %v", schemaName, err)
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(jsonBytes))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("invalid JSON output for %s: %v\noutput: %s", schemaName, err, string(jsonBytes))
	}
	if err := sch.Validate(v); err != nil {
		t.Fatalf("JSON output failed schema %s:\n%v\noutput: %s", schemaName, err, string(jsonBytes))
	}
}

func runCLI(t *testing.T, dir string, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	app := &App{
		WorkDir: dir,
		Stdin:   strings.NewReader(stdin),
		Stdout:  &stdout,
		Stderr:  &stderr,
	}
	code := app.Run(args)
	return code, stdout.String(), stderr.String()
}

func setupGitConfig(t *testing.T, dir string) {
	t.Helper()
	if _, err := gitx.Run(dir, nil, "config", "user.name", "Test User"); err != nil {
		t.Fatalf("git config user.name: %v", err)
	}
	if _, err := gitx.Run(dir, nil, "config", "user.email", "test@example.org"); err != nil {
		t.Fatalf("git config user.email: %v", err)
	}
}

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// Pre-init empty git repo with user config so commit works in isolated CI environments
	if _, err := gitx.Run(dir, nil, "init", "--object-format=sha1"); err != nil {
		t.Fatalf("git init: %v", err)
	}
	setupGitConfig(t, dir)
	code, out, errOut := runCLI(t, dir, "", "init", "--json")
	if code != 0 {
		t.Fatalf("shall init failed (%d): stdout=%s stderr=%s", code, out, errOut)
	}
	validateJSONSchema(t, "init", []byte(out))
	return dir
}

// Checks:
// - c084becb-6537-4fc0-8a8e-77f1ca88f98c:98ebb0653b1a38a67f2c80ba59e33365003633543f8b802ef6fdbc776ac9c82f
// - 5956d3c8-218d-469e-bd24-e59b234fef36:f4c158dbb6d0b57a3eceb2b80fe040e670ba7fc242378e66b712be03cd85b684
// - 82b36cf6-ff88-4bbb-8e4f-4cf5ddae9fff:d9bb5031d61610c402b7fce55edf27381ff4491d3f190a117b14f1c3a7f0dfdb
// - e838b86f-6f99-4be7-b520-5ec99d6d66f6:eae35c9980decf98f310d719a230bec86cafc8bd17f6bc23f7ea7ed6c75e2d44
// - 3bcf0798-0b83-4ec5-92fe-9eac548e5dd1:262e7e548348f04e1f68aabeed5a404f5d68dcf1fb123e11493fbb3418fbe713
// - b69b853f-5fe9-4a0d-b840-cd2b8d0d45a1:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f
// - dbcce224-aec9-469f-9823-eedf6fd48de6:8d89471a479da6d9450db44252e92a86165ac3e921c0c0d2e7e503c0c41d9014
// - 9a689504-d20a-427c-955a-0bc50627dd80:1e4f741139722894a1fffc0cbffb07871d0b245c7b8bb2e6ac74eb4bae1e0d8a
// - 1a84c141-31fe-47a9-86e8-6cbe709f3c55:47e9e2bcfacc683209e0d0c0e6dc5e0444dd35086e383592b8b6e553f94dc70d
func TestInitAndCheck(t *testing.T) {
	dir := initTestRepo(t)

	// Re-running init changes nothing (commit: null)
	code, out, _ := runCLI(t, dir, "", "init", "--json")
	if code != 0 {
		t.Fatalf("second init failed: %d %s", code, out)
	}
	validateJSONSchema(t, "init", []byte(out))
	if !strings.Contains(out, `"commit":null`) {
		t.Errorf("expected null commit on second init, got %s", out)
	}

	// Re-running init with contradicting object-format fails
	code, out, _ = runCLI(t, dir, "", "init", "--object-format=sha256", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for contradicting object-format, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// check succeeds with 0 errors
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 0 {
		t.Fatalf("check failed: %d %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))

	// check --history succeeds
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 {
		t.Fatalf("check --history failed: %d %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))

	// Tamper .gitattributes -> check exits 1 with gitattributes error
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.toml text\n"), 0644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 {
		t.Fatalf("expected exit 1 on broken .gitattributes, got %d: %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))
	if !strings.Contains(out, `"gitattributes"`) {
		t.Errorf("expected gitattributes error, got %s", out)
	}

	// Direct git commit changing Shall files is rejected by hook unless SHALL_COMMIT is non-empty
	_, _ = gitx.Run(dir, nil, "add", ".gitattributes")
	if _, err := gitx.Run(dir, nil, "commit", "-m", "bypass shall"); err == nil {
		t.Error("expected pre-commit hook to reject direct git commit on .gitattributes")
	}
	if _, err := gitx.Run(dir, []string{"SHALL_COMMIT=1"}, "commit", "-m", "with SHALL_COMMIT"); err != nil {
		t.Errorf("expected pre-commit hook to accept commit with SHALL_COMMIT set: %v", err)
	}

	// Init inside a git repo that already has commits and no shall.toml fails (e838b86f)
	codeRepo := t.TempDir()
	_, _ = gitx.Run(codeRepo, nil, "init")
	setupGitConfig(t, codeRepo)
	_ = os.WriteFile(filepath.Join(codeRepo, "README.md"), []byte("hi\n"), 0644)
	_, _ = gitx.Run(codeRepo, nil, "add", "README.md")
	_, _ = gitx.Run(codeRepo, nil, "commit", "-m", "initial code")
	code, out, _ = runCLI(t, codeRepo, "", "init", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 when initializing inside existing code repo, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))
}

// Checks:
// - 151c5d8e-cb90-4168-8d8b-12df75d0f18f:7c0529b4edb741965ef823a5ce22138d49a4693150f8f9cc5667d261afd85ec1
// - 75f4593a-f447-4f05-b82e-d747fcb79539:cd523612dc08a73a15c39b3e0b12aed2805da957100d5d9f7aeccb3d8a5afac6
// - fb349506-b427-409c-ac85-9deba5df0424:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e
func TestHelpVersionAndFlagValidation(t *testing.T) {
	dir := t.TempDir()
	code, out, _ := runCLI(t, dir, "", "--version")
	if code != 0 || !strings.Contains(out, "0.1") {
		t.Fatalf("--version unexpected: code=%d out=%q", code, out)
	}
	code, out, _ = runCLI(t, dir, "", "--help")
	if code != 0 || !strings.Contains(out, "plumbing") || !strings.Contains(out, "Exit codes") {
		t.Fatalf("--help unexpected: code=%d out=%q", code, out)
	}
	// Duplicate option must fail
	code, out, _ = runCLI(t, dir, "", "check", "--json", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 on duplicate option, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))
}
