package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - ggpgvgnjtsvjjgnj:7b1665cf3f275ca108c3d4a9f6c69101c19c3e0d76f6524152cf6c0bc807fed0
// - vxtppkhqjmmjnqkp:c9de8213d7851fb0c9385fc79324f29c42558fd436dbc25b5ec41fe7997d1d62
// - ghttyggjgmtwwmpx:89b3b47471b44acc83b23f39b71d98111988139e6933d84bb64d3a5304afa6f9
// - mxwhsyqxyjsgpxxv:5e546284837d075b8c76431562aa1cd5a1595f9bb233a97222024a17433fab50
// - zptxsxpnpzjkygtp:8632572b13cf7801d0703bdfe9d83ad57584a120d3e16404a1ea8351feeac876
// - mrwnytzmsnpwvhwv:e360b4bc5d8ab706b117fd2bff5e8d9c8c71e6ca717d4e71c68a3ccb5ed65b2e
// - zhnpymhprjsvywyv:aa765a9ec19f2e3b67ccfef780a5dfd41b4543374f457c7eb698ba4fd9f68a8f
// - qjqhjyzkxtpnjhrw:44a585590b20a16d2b697af151d06e120e394769f76808d8c3e3886a143783e8
// - zzwwzztrtrynxshn:7e3dc273811a574495f2becb78433dcab4e0a7b7b172a6f281edcd7d9ce4853a
// - xrxrprkxjvvkwpwm:5a657f686cfee56b080c27187b8620ac7d490dcd9f5fe36b8937da70115662b1
// - nwjpqvjwssnzkgyv:70414b39ce302e74d065d29df5ac613dda29754c155bc47a03013c166f80d5fe
// - ggrhkwytvjskpxxw:bea6eff5c705483bc34343853e2ad5c34afd412e61b4e5d67aad82fc0bba561d
// - grsngpmnmktsqstg:b7c85abb3dfb676f588f8a444fc70f1c966599851dddc5b157ccaa9af0bcd011
// - xsyxyyvppgqvptzm:5523c381a542a2ec5b4abde2b7e1a032615b5faf6aab6ea034a9d0cf70c9063c
// - wxxnthvqkkqxhmrg:a1d8566c421544cd4e1f16a9216604fba5cac60bbfd7ec2b74c18d6ab71a99e6
func TestIntegrityCheckCodes(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "label", "add", "hlr")
	code, out, _ := runCLI(t, dir, "", "new", "--text", "Version 1", "--labels", "hlr", "-m", "v1", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s", code, out)
	}
	var newR struct {
		Changed []struct {
			ID string `json:"id"`
			To string `json:"to"`
		} `json:"changed"`
	}
	_ = json.Unmarshal([]byte(out), &newR)
	id := newR.Changed[0].ID
	v1 := newR.Changed[0].To

	// Modify so versions/<v1>.toml exists
	runCLI(t, dir, "", "modify", id, "--text", "Version 2", "-m", "v2")
	// Attach a file
	attSrc := filepath.Join(t.TempDir(), "doc.txt")
	_ = os.WriteFile(attSrc, []byte("payload"), 0644)
	runCLI(t, dir, "", "attach", id, attSrc, "--description", "Doc", "-m", "attach")
	// Take a snapshot
	runCLI(t, dir, "", "snapshot", "new", "--name", "s1")

	// Helper to reset working tree to HEAD
	reset := func() {
		_, _ = gitx.Run(dir, nil, "checkout", "HEAD", "--", ".")
		_, _ = gitx.Run(dir, nil, "clean", "-fd")
	}

	// 1. version-hash
	verPath := filepath.Join(dir, "requirements", id, "versions", v1+".toml")
	_ = os.WriteFile(verPath, []byte("[content]\ntext = \"Tampered\"\n"), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"version-hash"`) {
		t.Errorf("expected version-hash error: %d %s", code, out)
	}
	reset()

	// 2. version-missing
	_ = os.Remove(verPath)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"version-missing"`) {
		t.Errorf("expected version-missing error: %d %s", code, out)
	}
	reset()

	// 3. attachment-hash & attachment-missing
	attEntries, _ := os.ReadDir(filepath.Join(dir, "requirements", id, "attachments"))
	if len(attEntries) != 1 {
		t.Fatalf("expected 1 attachment file, got %d", len(attEntries))
	}
	attFile := filepath.Join(dir, "requirements", id, "attachments", attEntries[0].Name())
	_ = os.WriteFile(attFile, []byte("corrupted"), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"attachment-hash"`) {
		t.Errorf("expected attachment-hash error: %d %s", code, out)
	}
	_ = os.Remove(attFile)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"attachment-missing"`) {
		t.Errorf("expected attachment-missing error: %d %s", code, out)
	}
	reset()

	// 4. index error
	_ = os.WriteFile(filepath.Join(dir, "shall.index"), []byte{}, 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"index"`) {
		t.Errorf("expected index error: %d %s", code, out)
	}
	reset()

	// 5. undeclared error (remove label from shall.toml manually)
	_ = os.WriteFile(filepath.Join(dir, "shall.toml"), []byte("spec-version = \"0.1\"\n"), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"undeclared"`) {
		t.Errorf("expected undeclared error: %d %s", code, out)
	}
	reset()

	// 6. snapshot-hash error
	snapEntries, _ := os.ReadDir(filepath.Join(dir, "snapshots"))
	snapRefs := filepath.Join(dir, "snapshots", snapEntries[0].Name(), "refs.txt")
	_ = os.WriteFile(snapRefs, []byte{}, 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"snapshot-hash"`) {
		t.Errorf("expected snapshot-hash error: %d %s", code, out)
	}
	reset()

	// 7. log-hash error
	logPath := filepath.Join(dir, "requirements", id, "log.toml")
	origLog, _ := os.ReadFile(logPath)
	_ = os.WriteFile(logPath, []byte(strings.Replace(string(origLog), `message = "v1"`, `message = "v1 tampered"`, 1)), 0644)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 1 || !strings.Contains(out, `"log-hash"`) {
		t.Errorf("expected log-hash error: %d %s", code, out)
	}
	reset()

	// 8. unknown spec-version refused (grsngpmnmktsqstg:b7c85abb3dfb676f588f8a444fc70f1c966599851dddc5b157ccaa9af0bcd011)
	_ = os.WriteFile(filepath.Join(dir, "shall.toml"), []byte("spec-version = \"9.9\"\n"), 0644)
	code, out, _ = runCLI(t, dir, "", "list", "--json")
	if code != 2 {
		t.Errorf("expected exit 2 on unknown spec-version, got %d %s", code, out)
	}
	reset()

	// 9. sync-needed present on check and write commands, absent on list (xsyxyyvppgqvptzm:5523c381a542a2ec5b4abde2b7e1a032615b5faf6aab6ea034a9d0cf70c9063c, wxxnthvqkkqxhmrg:a1d8566c421544cd4e1f16a9216604fba5cac60bbfd7ec2b74c18d6ab71a99e6)
	originDir := filepath.Join(t.TempDir(), "origin.git")
	_, _ = gitx.Run("", nil, "init", "--bare", "--object-format=sha1", originDir)
	_, _ = gitx.Run(dir, nil, "remote", "add", "origin", originDir)
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 0 || !strings.Contains(out, `"sync-needed"`) {
		t.Errorf("expected sync-needed on check: %d %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))
	code, out, _ = runCLI(t, dir, "", "list", "--json")
	if code != 0 || strings.Contains(out, `"sync-needed"`) {
		t.Errorf("read command list must not emit sync-needed: %d %s", code, out)
	}
}

// Checks:
// - kmyktspqtzhghjhr:770278763faf972b30af641d05f49435a0ce896000303314fa642266e95274d0
// - ywmxmtwwgwpmrkzt:527a5fc1b30ef9c7b0496654749eeb0ccd2e7f6dcda127fb5f0b355e897cb6cd
func TestConcurrentWritesLocked(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	var wg sync.WaitGroup
	errs := make(chan string, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			code, out, errOut := runCLI(t, dir, "", "new", "--text", "Concurrent requirement", "-m", "concurrent", "--json")
			if code != 0 {
				errs <- out + errOut
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("concurrent write failed: %s", e)
	}
	code, out, _ := runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 {
		t.Fatalf("check --history after concurrent writes failed: %d %s", code, out)
	}
}
