package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var (
	schemaCache      sync.Map
	templateRepoOnce sync.Once
	templateRepoDir  string
	templateRepoErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if templateRepoDir != "" {
		//nolint:errcheck // best-effort cleanup of test template directory
		_ = os.RemoveAll(templateRepoDir)
	}
	os.Exit(code)
}

func getCompiledSchema(t *testing.T, schemaName string) *jsonschema.Schema {
	t.Helper()
	if cached, ok := schemaCache.Load(schemaName); ok {
		return cached.(*jsonschema.Schema)
	}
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
	actual, _ := schemaCache.LoadOrStore(schemaName, sch)
	return actual.(*jsonschema.Schema)
}

// validateJSONSchema validates raw JSON output against testdata/schemas/<schemaName>.json.
func validateJSONSchema(t *testing.T, schemaName string, jsonBytes []byte) {
	t.Helper()
	sch := getCompiledSchema(t, schemaName)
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
	cfgPath := filepath.Join(dir, ".git", "config")
	if info, err := os.Stat(cfgPath); err == nil && !info.IsDir() {
		f, ferr := os.OpenFile(cfgPath, os.O_APPEND|os.O_WRONLY, 0)
		if ferr == nil {
			_, werr := f.WriteString("\n[user]\n\tname = Test User\n\temail = test@example.org\n")
			cerr := f.Close()
			if werr == nil && cerr == nil {
				return
			}
		}
	}
	if _, err := gitx.Run(dir, nil, "config", "user.name", "Test User"); err != nil {
		t.Fatalf("git config user.name: %v", err)
	}
	if _, err := gitx.Run(dir, nil, "config", "user.email", "test@example.org"); err != nil {
		t.Fatalf("git config user.email: %v", err)
	}
}

func ensureTemplateRepo() (string, error) {
	templateRepoOnce.Do(func() {
		dir, err := os.MkdirTemp("", "shall-test-template-*")
		if err != nil {
			templateRepoErr = fmt.Errorf("mkdirtemp: %w", err)
			return
		}
		if _, err := gitx.Run(dir, nil, "init", "--object-format=sha1"); err != nil {
			templateRepoErr = fmt.Errorf("git init: %w", err)
			return
		}
		cfgPath := filepath.Join(dir, ".git", "config")
		f, err := os.OpenFile(cfgPath, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			templateRepoErr = fmt.Errorf("open git config: %w", err)
			return
		}
		if _, err := f.WriteString("\n[user]\n\tname = Test User\n\temail = test@example.org\n"); err != nil {
			//nolint:errcheck // best-effort close on error
			_ = f.Close()
			templateRepoErr = fmt.Errorf("write git config: %w", err)
			return
		}
		if err := f.Close(); err != nil {
			templateRepoErr = fmt.Errorf("close git config: %w", err)
			return
		}
		var stdout, stderr bytes.Buffer
		app := &App{
			WorkDir: dir,
			Stdin:   strings.NewReader(""),
			Stdout:  &stdout,
			Stderr:  &stderr,
		}
		if code := app.Run([]string{"init", "--json"}); code != 0 {
			templateRepoErr = fmt.Errorf("shall init failed (%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
			return
		}
		templateRepoDir = dir
	})
	return templateRepoDir, templateRepoErr
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func initTestRepo(t *testing.T) string {
	t.Helper()
	tmpl, err := ensureTemplateRepo()
	if err != nil {
		t.Fatalf("init template repo: %v", err)
	}
	dir := t.TempDir()
	if err := copyTree(tmpl, dir); err != nil {
		t.Fatalf("copy template repo: %v", err)
	}
	return dir
}

// Checks:
// - wgrmvywvpnkqzwgt:f4825a2d5ddd576fc916c824aed249d080dc995e6e0b38a315c1b37975a8cbaf
// - nsnpxkwrjhrxpsyx:f4c158dbb6d0b57a3eceb2b80fe040e670ba7fc242378e66b712be03cd85b684
// - rjvkpwzpzzrrvvvy:ba9871ed7cc888a4c5a75331e99081063f9c6435ba9234ed7be2968756cb5b85
// - yrkrvrpzpzssvyqn:eae35c9980decf98f310d719a230bec86cafc8bd17f6bc23f7ea7ed6c75e2d44
// - kvwzgqsrgvrkywnj:262e7e548348f04e1f68aabeed5a404f5d68dcf1fb123e11493fbb3418fbe713
// - vpsvrnkznzystgxr:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f
// - xvwwyjjmtywspszr:8d89471a479da6d9450db44252e92a86165ac3e921c0c0d2e7e503c0c41d9014
// - stprsngmxjgtjqwn:1e4f741139722894a1fffc0cbffb07871d0b245c7b8bb2e6ac74eb4bae1e0d8a
// - htrmwhmhkhzyqtsp:47e9e2bcfacc683209e0d0c0e6dc5e0444dd35086e383592b8b6e553f94dc70d
func TestInitAndCheck(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)

	// A new repository declares the label assumption and nothing else
	cfg, err := core.ParseConfig(mustReadFile(t, filepath.Join(dir, "shall.toml")))
	if err != nil {
		t.Fatalf("parse shall.toml: %v", err)
	}
	if !slices.Equal(cfg.Labels, []string{"assumption"}) ||
		len(cfg.Groups) != 0 || len(cfg.Fields) != 0 || len(cfg.Remotes) != 0 {
		t.Errorf("unexpected initial configuration: %+v", cfg)
	}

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
	mustGit(t, dir, "add", ".gitattributes")
	if _, err := gitx.Run(dir, nil, "commit", "-m", "bypass shall"); err == nil {
		t.Error("expected pre-commit hook to reject direct git commit on .gitattributes")
	}
	if _, err := gitx.Run(dir, []string{"SHALL_COMMIT=1"}, "commit", "-m", "with SHALL_COMMIT"); err != nil {
		t.Errorf("expected pre-commit hook to accept commit with SHALL_COMMIT set: %v", err)
	}

	// Init inside a git repo that already has commits and no shall.toml fails (yrkrvrpzpzssvyqn:eae35c9980decf98f310d719a230bec86cafc8bd17f6bc23f7ea7ed6c75e2d44)
	codeRepo := t.TempDir()
	mustGit(t, codeRepo, "init")
	setupGitConfig(t, codeRepo)
	mustWriteFile(t, filepath.Join(codeRepo, "README.md"), []byte("hi\n"), 0644)
	mustGit(t, codeRepo, "add", "README.md")
	mustGit(t, codeRepo, "commit", "-m", "initial code")
	code, out, _ = runCLI(t, codeRepo, "", "init", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 when initializing inside existing code repo, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))
}

// Checks:
// - hnhwnxrywvsghprx:7c0529b4edb741965ef823a5ce22138d49a4693150f8f9cc5667d261afd85ec1
// - qnzmnsktzmmqzgnr:cd523612dc08a73a15c39b3e0b12aed2805da957100d5d9f7aeccb3d8a5afac6
// - zvkmsngpvmjqgsww:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e
func TestHelpVersionAndFlagValidation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	code, out, _ := runCLI(t, dir, "", "--version")
	if code != 0 || !strings.Contains(out, "spec-version 0.1") {
		t.Fatalf("--version unexpected: code=%d out=%q", code, out)
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi != nil && bi.Main.Version != "" {
		if !strings.Contains(out, bi.Main.Version) {
			t.Fatalf("--version %q does not contain build info Main.Version %q", out, bi.Main.Version)
		}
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

// Checks:
// - rjvkpwzpzzrrvvvy:ba9871ed7cc888a4c5a75331e99081063f9c6435ba9234ed7be2968756cb5b85
func TestInitBehindSymlink(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0755); err != nil {
		t.Fatalf("mkdir real: %v", err)
	}
	linkDir := filepath.Join(base, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	mustGit(t, linkDir, "init")
	setupGitConfig(t, linkDir)

	code, out, errOut := runCLI(t, linkDir, "", "init", "--json")
	if code != 0 {
		t.Fatalf("init in symlinked empty git repo failed: code=%d out=%s err=%s", code, out, errOut)
	}

	// Subdirectory of a symlinked git repo must still be rejected.
	realParent := filepath.Join(base, "parent-real")
	realSub := filepath.Join(realParent, "sub")
	if err := os.MkdirAll(realSub, 0755); err != nil {
		t.Fatalf("mkdir realSub: %v", err)
	}
	linkParent := filepath.Join(base, "parent-link")
	if err := os.Symlink(realParent, linkParent); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	mustGit(t, linkParent, "init")
	setupGitConfig(t, linkParent)
	code, out, errOut = runCLI(t, filepath.Join(linkParent, "sub"), "", "init", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 for init in subdir of symlinked git repo, got %d: %s %s", code, out, errOut)
	}
}

func TestRunEditorOnConflictFileCrossPlatform(t *testing.T) {
	dir := initTestRepo(t)
	tmp := t.TempDir()

	// 1. Editor whose path contains spaces (quoted for Git's POSIX shell), plus an extra flag.
	edDir := filepath.Join(tmp, "dir with spaces")
	if err := os.MkdirAll(edDir, 0755); err != nil {
		t.Fatalf("mkdir editor dir: %v", err)
	}
	edPath := filepath.Join(edDir, "my editor.sh")
	script := "#!/bin/sh\necho \"edited:$1\" > \"$2\"\n"
	if err := os.WriteFile(edPath, []byte(script), 0755); err != nil {
		t.Fatalf("write sh editor: %v", err)
	}
	t.Setenv("GIT_EDITOR", `"`+filepath.ToSlash(edPath)+`" --ok`)

	tfPath, text, err := runEditorOnConflictFile(dir, "shall-ed-test-*.txt", "<<<<<<< mine\na\n=======\nb\n>>>>>>> theirs\n", "")
	if tfPath != "" {
		t.Cleanup(func() {
			if rmErr := os.Remove(tfPath); rmErr != nil && !os.IsNotExist(rmErr) {
				t.Errorf("remove temp file: %v", rmErr)
			}
		})
	}
	if err != nil {
		t.Fatalf("runEditorOnConflictFile: %v", err)
	}
	if strings.TrimSpace(text) != "edited:--ok" {
		t.Fatalf("edited text = %q, want %q", strings.TrimSpace(text), "edited:--ok")
	}

	// 2. Default editor returned by gitx.Editor is resolvable in the editor shell.
	t.Setenv("GIT_EDITOR", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	defaultEd := gitx.Editor(dir)
	if defaultEd == "" {
		t.Fatalf("gitx.Editor returned empty string")
	}
	checkCmd := editorCommand(t.Context(), `set -- `+defaultEd+`; command -v "$1" >/dev/null #`, "")
	if out, err := checkCmd.CombinedOutput(); err != nil {
		t.Fatalf("default editor %q not found in editor shell: %v (%s)", defaultEd, err, string(out))
	}
}

// Checks:
// - hnhwnxrywvsghprx:7c0529b4edb741965ef823a5ce22138d49a4693150f8f9cc5667d261afd85ec1
func TestProgramVersionFromBuildInfo(t *testing.T) {
	orig := readBuildInfo
	t.Cleanup(func() { readBuildInfo = orig })

	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}, true
	}
	code, out, _ := runCLI(t, t.TempDir(), "", "--version")
	if code != 0 || out != "shall v0.1.0 (spec-version 0.1)\n" {
		t.Fatalf("--version with tag = (%d, %q), want (0, %q)", code, out, "shall v0.1.0 (spec-version 0.1)\n")
	}

	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return nil, false
	}
	code, out, _ = runCLI(t, t.TempDir(), "", "--version")
	if code != 0 || out != "shall (devel) (spec-version 0.1)\n" {
		t.Fatalf("--version fallback = (%d, %q), want (0, %q)", code, out, "shall (devel) (spec-version 0.1)\n")
	}
}

// Checks:
// - hppsvvpvqwtrpjvr:ca84e024042d3d1397ce3f6950578de6fa1d845648a230979441332e9e75a19d
func TestResolveCloneTargetDir(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	cases := []struct {
		rawURL string
		want   string
	}{
		{"https://example.org/org/myrepo.git", filepath.Join(work, "myrepo")},
		{"git@example.org:myrepo.git", filepath.Join(work, "myrepo")},
		{"/tmp/bare/myrepo.git/", filepath.Join(work, "myrepo")},
		{`C:\Users\runner\Temp\myrepo.git`, filepath.Join(work, "myrepo")},
		{`C:\Users\runner\Temp\myrepo.git\`, filepath.Join(work, "myrepo")},
	}
	for _, tc := range cases {
		got, err := resolveCloneTargetDir(work, tc.rawURL, []string{tc.rawURL})
		if err != nil {
			t.Errorf("resolveCloneTargetDir(%q) error: %v", tc.rawURL, err)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveCloneTargetDir(%q) = %q, want %q", tc.rawURL, got, tc.want)
		}
	}
}

// Checks:
// - gnykrqqtksgxgvxy:7183e00256dba98b67f4a7656e1acdca3e5a941267d74f19c6c120fbdf76d301
// - zqmrrzqrvpzrszgj:5a076446fcc6281143c74be1caa66697fe6090d4c8487a6b3ce835dd5dc89bef
// - yrnxxkwpjhpqnngy:0d2c605854298f62685fbd4c6f18f58b93ce34c8bb01fe1f2359f768068dd4b7
// - ryktsxtxpnhwhphz:1c5138333896b611d65698cbc2b783c22c94ec132c2036216f4deb94e3e4f346
func TestReqIDPrefixOutputInputAndFilter(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)

	code, out, errOut := runCLI(t, dir, "", "new", "--text", "Base req", "-m", "add", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "new", []byte(out))
	var nr struct {
		Changed []struct {
			ID string `json:"id"`
			To string `json:"to"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(out), &nr)
	fullID := nr.Changed[0].ID
	if !strings.HasPrefix(fullID, "req-") {
		t.Fatalf("new --json id = %q, want req- prefix", fullID)
	}
	bareID := strings.TrimPrefix(fullID, "req-")

	// On-disk files must NOT have req- prefix.
	reqFile := filepath.Join(dir, "requirements", bareID, "requirement.toml")
	rawToml, err := os.ReadFile(reqFile)
	if err != nil {
		t.Fatalf("expected bare dir %s: %v", reqFile, err)
	}
	if !strings.Contains(string(rawToml), `id = "`+bareID+`"`) {
		t.Errorf("requirement.toml should store bare id %q:\n%s", bareID, string(rawToml))
	}

	// Both req-<short> and <short> are accepted as input; req- does not count toward 4-char minimum.
	for _, arg := range []string{fullID, bareID, "req-" + bareID[:4], bareID[:4], "req-" + bareID[:4] + ":" + nr.Changed[0].To[:4]} {
		if c, o, e := runCLI(t, dir, "", "show", arg, "--json"); c != 0 {
			t.Fatalf("show %q failed: %d %s %s", arg, c, o, e)
		}
	}
	if c, _, _ := runCLI(t, dir, "", "show", "req-"+bareID[:3], "--json"); c != 2 {
		t.Errorf("expected exit 2 for req-<3 chars>, got %d", c)
	}

	// Text output shortens to req-<8 chars>:<4 chars>.
	code, txt, _ := runCLI(t, dir, "", "show", fullID)
	if code != 0 || !strings.Contains(txt, "req-"+bareID[:8]+":"+nr.Changed[0].To[:4]) {
		t.Errorf("show text = %q, want req-%s:%s", txt, bareID[:8], nr.Changed[0].To[:4])
	}

	// Filter uses req-<id>.
	code, listOut, errOut := runCLI(t, dir, "", "list", "--filter", `req.id == "`+fullID+`"`, "--json")
	if code != 0 || !strings.Contains(listOut, fullID) {
		t.Fatalf("list --filter req.id failed: %d %s %s", code, listOut, errOut)
	}

	// Graph HTML outputs req-<id>.
	code, htmlOut, errOut := runCLI(t, dir, "", "graph")
	if code != 0 || !strings.Contains(htmlOut, fullID) {
		t.Fatalf("graph missing %q: code=%d err=%s", fullID, code, errOut)
	}
}

// Checks:
// - ryktsxtxpnhwhphz:1c5138333896b611d65698cbc2b783c22c94ec132c2036216f4deb94e3e4f346
// - wznwmhghzhgpygsj:5b23197b8a74ab2904e12804081181927a869caf591ee27141c912db5a71a6c3
func TestOutdatedTextShortensAnchors(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, newOut, _ := runCLI(t, dir, "", "new", "--text", "v1", "-m", "add", "--json")
	var nr struct {
		Changed []struct {
			ID string `json:"id"`
			To string `json:"to"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(newOut), &nr)
	fullID := nr.Changed[0].ID
	bareID := strings.TrimPrefix(fullID, "req-")
	v1 := nr.Changed[0].To

	_, modOut, _ := runCLI(t, dir, "", "modify", fullID, "--text", "v2", "-m", "change text", "--json")
	var mr struct {
		Changed []struct {
			To string `json:"to"`
		} `json:"changed"`
	}
	mustUnmarshal(t, []byte(modOut), &mr)
	v2 := mr.Changed[0].To

	code, txt, errOut := runCLI(t, dir, "", "outdated", fullID+":"+v1)
	if code != 1 {
		t.Fatalf("outdated text expected exit 1, got %d: %s %s", code, txt, errOut)
	}
	wantOld := "req-" + bareID[:8] + ":" + v1[:4]
	wantCur := "req-" + bareID[:8] + ":" + v2[:4]
	if !strings.Contains(txt, wantOld) || !strings.Contains(txt, wantCur) {
		t.Errorf("outdated text should contain shortened anchors %q and %q, got:\n%s", wantOld, wantCur, txt)
	}
	if strings.Contains(txt, v1) || strings.Contains(txt, v2) {
		t.Errorf("outdated text must not print full 64-char hashes, got:\n%s", txt)
	}

	code, jsonOut, errOut := runCLI(t, dir, "", "outdated", fullID+":"+v1, "--json")
	if code != 1 {
		t.Fatalf("outdated json expected exit 1, got %d: %s %s", code, jsonOut, errOut)
	}
	validateJSONSchema(t, "outdated", []byte(jsonOut))
	if !strings.Contains(jsonOut, fullID+":"+v1) || !strings.Contains(jsonOut, fullID+":"+v2) {
		t.Errorf("outdated json must print full anchors, got:\n%s", jsonOut)
	}
}
