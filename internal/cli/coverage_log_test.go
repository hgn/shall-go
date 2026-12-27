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
// - 0ece9289-f988-43c8-8c01-0cf934dd4e1a:daf00409be9264d92b92bc521eb8219fa45df394bc87d01f2d74afc093b3f290
// - 1373ab63-0bc8-4fa0-9e6e-2280fd0ec2ab:bcc4525feaf5b35fa146a150e54b74400baad162b6cedc493a203c92298c4679
// - 250603fb-5b24-4eb5-a031-8bbe7209141a:0813d7398e416db3aacdac341bd0f4a054dbecd00ea2914d1b4e4cec8ae4e16d
// - 2ff1418a-7328-49cc-9aec-09c2bc1bed1b:8cb3fac1cacc69a396181dad491bdfae635f0dd9fee9f6c21d53ee14d9fdf6d9
// - 4482a4cf-fede-415f-a85c-ef906f227f7d:130174dff9ecac9efbbcdf5c9801d92bfea39c442d499ac0bd733e42cc2c1e19
// - 4d9cf24e-1fff-4a38-87cd-028ff14170fd:fac07548ab00ddcc01c42969d2fdf4f30b39427c60675108dba0804b739fed1b
// - 92305b82-b6c0-4d2d-87fa-7d552a151259:92795ef983266c0278e9a27c619453b29f3514eb40d8306093c91ffc69da8d7d
// - 97304675-bdb7-4c1a-a8e9-c27530288cb1:466506059671485d74fa46e7724325c22a46edd2f0ecc662d99dc438c0d0be54
// - 97f8b5d0-f529-4f11-afa2-a1067ed8f0cd:f5667aeb7a1353d6193bfe755273c798d33bb672e149c20355dd961df2e6c886
// - a233a30d-74d2-4397-9353-7a391e91acd3:33ffeec7f85923cff9524b95559372b7245cd71a57dff47a2f9cbd74f7dd63b7
// - a8844cd7-d0ce-45b3-8b24-e57a70a34256:21ec56871405cf2fdf47adf7c041cb76018bed4abbadeaf5cbc16c2cf9d580bc
// - c8df6b69-2598-4943-a224-abb5d10d7ff3:9808f2c335a468cc51d04ebdba63bade14f3e5a908633679131bd951685942e5
// - c99828a2-86ee-43c4-a63c-3293a2b3950d:c6f64d5be35a0e9c4de143c4bd82cd2897aa94b7ef925b29e8f784a375634942
// - d965e7e9-d850-48d6-83e5-d9161f90d32f:bc8b3fbee08b2992189f32cd6ebf357469199b371c16a1a347ebfeb0f6587e7f
// - e94f34d2-c521-44de-8819-09cb340e5698:a052066b4f3668b0afc95f504dbbbecb650c06cf6843824c5ecdc47eea680c64
// - ee0a9275-adc5-4602-84c1-2ea9bdca9ac1:436784b93d1c43ab774301123ec26fdc45965b4032676a249a2ebcbb1b401bff
// - fafabc06-5322-4548-b066-4a0ec499bb3a:5692c790685e17be28d53fe9d9343aaa5536fde53d42c6d66c7bb3b976d46463
func TestLogRules(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "field", "add", "x-prio", "--type", "integer", "--default", "0")

	// Empty -m fails (ee0a9275)
	if code, _, _ := runCLI(t, dir, "", "new", "--text", "A", "-m", "", "--json"); code != 2 {
		t.Fatalf("expected exit 2 for empty -m")
	}

	// Create without SHALL_AGENT -> agent omitted (92305b82)
	t.Setenv("SHALL_AGENT", "")
	code, out, errOut := runCLI(t, dir, "", "new", "--text", "Req A", "-m", "initial", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s %s", code, out, errOut)
	}
	var r1 struct {
		Changed []struct{ ID, To string }
	}
	_ = json.Unmarshal([]byte(out), &r1)
	idA, ver1 := r1.Changed[0].ID, r1.Changed[0].To

	// Read log.toml directly to inspect first entry (97f8b5d0, c8df6b69, a8844cd7, d965e7e9, e94f34d2, 0ece9289)
	logPath := filepath.Join(dir, "requirements", idA, "log.toml")
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := core.ParseLog(b)
	if err != nil || len(entries) != 1 {
		t.Fatalf("ParseLog: %v len=%d", err, len(entries))
	}
	e0 := entries[0]
	if len(e0.Prev) != 0 || e0.Version != ver1 || e0.Agent != "" || e0.Message != "initial" {
		t.Errorf("unexpected first entry: %+v", e0)
	}
	if !strings.Contains(e0.Author, "<") || !strings.Contains(e0.Author, ">") {
		t.Errorf("author not in Name <email> form: %q", e0.Author)
	}
	for _, k := range []string{"status", "group", "labels", "rationale", "x-prio"} {
		if _, ok := e0.Set[k]; !ok {
			t.Errorf("first log entry missing %q in set: %+v", k, e0.Set)
		}
	}

	// No-op modify adds NO log entry (a233a30d)
	if code, _, _ := runCLI(t, dir, "", "modify", idA, "--text", "Req A", "-m", "noop", "--json"); code != 0 {
		t.Fatalf("noop modify failed")
	}
	b2, _ := os.ReadFile(logPath)
	entries2, _ := core.ParseLog(b2)
	if len(entries2) != 1 {
		t.Fatalf("noop modify added log entry: got %d", len(entries2))
	}

	// Modify with SHALL_AGENT set -> adds 1 entry at end with agent & prev=[e0.ID] (4482a4cf, 4d9cf24e, 92305b82, 97304675, 1373ab63)
	t.Setenv("SHALL_AGENT", "test-agent")
	if code, out, errOut := runCLI(t, dir, "", "modify", idA, "--rationale", "because", "-m", "add rationale", "--json"); code != 0 {
		t.Fatalf("modify failed: %d %s %s", code, out, errOut)
	}
	b3, _ := os.ReadFile(logPath)
	entries3, _ := core.ParseLog(b3)
	if len(entries3) != 2 || entries3[0].ID != e0.ID {
		t.Fatalf("expected 2 entries preserving first: %+v", entries3)
	}
	e1 := entries3[1]
	if e1.Agent != "test-agent" || len(e1.Prev) != 1 || e1.Prev[0] != e0.ID || e1.Set["rationale"] != "because" {
		t.Errorf("unexpected second entry: %+v", e1)
	}

	// Link add/remove recorded sorted in link-add / link-remove (250603fb)
	_, outB, _ := runCLI(t, dir, "", "new", "--text", "Req B", "-m", "add B", "--json")
	var rB struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(outB), &rB)
	idB := rB.Changed[0].ID
	runCLI(t, dir, "", "link", idA, "refines", idB, "-m", "link")
	b4, _ := os.ReadFile(logPath)
	entries4, _ := core.ParseLog(b4)
	if len(entries4[2].LinkAdd) != 1 || entries4[2].LinkAdd[0] != "refines "+idB {
		t.Errorf("unexpected link-add: %+v", entries4[2].LinkAdd)
	}
	runCLI(t, dir, "", "unlink", idA, "refines", idB, "-m", "unlink")
	b5, _ := os.ReadFile(logPath)
	entries5, _ := core.ParseLog(b5)
	if len(entries5[3].LinkRemove) != 1 || entries5[3].LinkRemove[0] != "refines "+idB {
		t.Errorf("unexpected link-remove: %+v", entries5[3].LinkRemove)
	}

	// Illustration attach/detach records complete new attachment list in set (fafabc06)
	att := filepath.Join(t.TempDir(), "pic.txt")
	_ = os.WriteFile(att, []byte("pic\n"), 0644)
	runCLI(t, dir, "", "attach", idA, att, "--description", "pic", "-m", "att")
	b6, _ := os.ReadFile(logPath)
	entries6, _ := core.ParseLog(b6)
	if _, ok := entries6[4].Set["attachment"]; !ok {
		t.Errorf("attach entry missing set.attachment: %+v", entries6[4].Set)
	}
	runCLI(t, dir, "", "detach", idA, "pic", "-m", "det")
	b7, _ := os.ReadFile(logPath)
	entries7, _ := core.ParseLog(b7)
	if atts, ok := entries7[5].Set["attachment"]; !ok || len(atts.([]core.Attachment)) != 0 {
		t.Errorf("detach entry should set empty attachment list: %+v", entries7[5].Set)
	}

	// Replay error if log entry adds existing link or removes non-existent link (c99828a2)
	badEntries := append([]core.LogEntry(nil), entries5...)
	badRemove := core.LogEntry{
		Prev:       []string{badEntries[len(badEntries)-1].ID},
		Version:    ver1,
		Date:       badEntries[len(badEntries)-1].Date,
		Author:     badEntries[0].Author,
		Message:    "bad remove",
		LinkRemove: []string{"refines " + idB},
	}
	badRemove.ID, _ = badRemove.ComputeID()
	badEntries = append(badEntries, badRemove)
	if _, err := core.ReplayAllEntries(badEntries); err == nil {
		t.Errorf("expected replay error when removing non-existent link")
	}
}

// Checks:
// - 0b15fdd8-1061-4649-969f-869dc926327e:f4060299b911c4eef477123f14dfdb93b8eb25c771e42290c4f4b59917dec2ab
// - af4297da-31c7-445c-94ae-afd010377462:6a7e06542a0d19b201f80430d671c4e063c737ce5f7a0f581020823f2128f378
// - 5bae6611-cf3a-4122-8e2a-11965c97fa86:07db53aff49482f73e3f052ccae27eacd6abec111a50b5658bea4c323045908f
func TestMergeLogEntryPrevAndOrder(t *testing.T) {
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "Base", "-m", "base", "--json")
	var rA struct {
		Changed []struct{ ID string }
	}
	_ = json.Unmarshal([]byte(outA), &rA)
	idA := rA.Changed[0].ID

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	_ = json.Unmarshal([]byte(brOut), &br)

	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "modify", idA, "--text", "Side", "--rationale", "side-r", "-m", "side mod")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "modify", idA, "--text", "Main", "--rationale", "main-r", "-m", "main mod")

	// Merge taking theirs -> merge log entry has 2 prevs; set is relative to first prev (main),
	// and side's entry was appended after main's entry (0b15fdd8, 5bae6611)
	code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--theirs", idA, "-m", "pick side", "--json")
	if code != 0 {
		t.Fatalf("merge failed: %d %s %s", code, out, errOut)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "requirements", idA, "log.toml"))
	entries, err := core.ParseLog(b)
	if err != nil || len(entries) != 4 {
		t.Fatalf("expected 4 log entries after merge, got %d err=%v", len(entries), err)
	}
	if entries[1].Message != "main mod" || entries[2].Message != "side mod" {
		t.Errorf("expected main entry before side entry, got %q then %q", entries[1].Message, entries[2].Message)
	}
	mergeEntry := entries[3]
	if len(mergeEntry.Prev) != 2 || mergeEntry.Prev[0] != entries[1].ID || mergeEntry.Prev[1] != entries[2].ID {
		t.Errorf("unexpected merge prevs: %+v", mergeEntry.Prev)
	}
	if mergeEntry.Set["rationale"] != "side-r" {
		t.Errorf("expected merge set.rationale relative to first prev, got %+v", mergeEntry.Set)
	}
	// Check passes cleanly (replay independent of branch entry order, af4297da)
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Fatalf("check after merge failed: %s", chkOut)
	}
	_ = gitx.HeadCommit
}
