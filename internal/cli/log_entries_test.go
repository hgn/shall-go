package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - gywysjrszsrrkwrw:daf00409be9264d92b92bc521eb8219fa45df394bc87d01f2d74afc093b3f290
// - hkqktvpkgvwrztgy:bcc4525feaf5b35fa146a150e54b74400baad162b6cedc493a203c92298c4679
// - jngpgkzvnvjmyvng:0813d7398e416db3aacdac341bd0f4a054dbecd00ea2914d1b4e4cec8ae4e16d
// - jzzhmhrtqkjrswwt:8cb3fac1cacc69a396181dad491bdfae635f0dd9fee9f6c21d53ee14d9fdf6d9
// - mmrjtmwzzyxyhnzr:130174dff9ecac9efbbcdf5c9801d92bfea39c442d499ac0bd733e42cc2c1e19
// - mxswzjmyhzzztkrq:fac07548ab00ddcc01c42969d2fdf4f30b39427c60675108dba0804b739fed1b
// - sjkgnvrjvpwgxjxq:92795ef983266c0278e9a27c619453b29f3514eb40d8306093c91ffc69da8d7d
// - sqkgmpqnvxvqwhtr:466506059671485d74fa46e7724325c22a46edd2f0ecc662d99dc438c0d0be54
// - sqzrvnxgznjszhhz:f5667aeb7a1353d6193bfe755273c798d33bb672e149c20355dd961df2e6c886
// - tjkktkgxqmxjksqk:33ffeec7f85923cff9524b95559372b7245cd71a57dff47a2f9cbd74f7dd63b7
// - trrmmwxqxgwynvkv:21ec56871405cf2fdf47adf7c041cb76018bed4abbadeaf5cbc16c2cf9d580bc
// - wrxzpvpsjnsrsmkj:9808f2c335a468cc51d04ebdba63bade14f3e5a908633679131bd951685942e5
// - wssrjrtjrpyykwmp:c6f64d5be35a0e9c4de143c4bd82cd2897aa94b7ef925b29e8f784a375634942
// - xspnyqysxrngrxpk:bc8b3fbee08b2992189f32cd6ebf357469199b371c16a1a347ebfeb0f6587e7f
// - ysmzkmxjwnjhmxyr:a052066b4f3668b0afc95f504dbbbecb650c06cf6843824c5ecdc47eea680c64
// - yygtsjqntxwnpgjm:436784b93d1c43ab774301123ec26fdc45965b4032676a249a2ebcbb1b401bff
// - ztztvwgpnkjjnmrg:5692c790685e17be28d53fe9d9343aaa5536fde53d42c6d66c7bb3b976d46463
func TestLogRules(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "field", "add", "x-prio", "--type", "integer", "--default", "0")

	// Empty -m fails (yygtsjqntxwnpgjm:436784b93d1c43ab774301123ec26fdc45965b4032676a249a2ebcbb1b401bff)
	if code, _, _ := runCLI(t, dir, "", "new", "--text", "A", "-m", "", "--json"); code != 2 {
		t.Fatalf("expected exit 2 for empty -m")
	}

	// Create without SHALL_AGENT -> agent omitted (sjkgnvrjvpwgxjxq:92795ef983266c0278e9a27c619453b29f3514eb40d8306093c91ffc69da8d7d)
	t.Setenv("SHALL_AGENT", "")
	code, out, errOut := runCLI(t, dir, "", "new", "--text", "Req A", "-m", "initial", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s %s", code, out, errOut)
	}
	var r1 struct {
		Changed []struct{ ID, To string }
	}
	mustUnmarshal(t, []byte(out), &r1)
	idA, ver1 := r1.Changed[0].ID, r1.Changed[0].To

	// Read log.toml directly to inspect first entry (sqzrvnxgznjszhhz:f5667aeb7a1353d6193bfe755273c798d33bb672e149c20355dd961df2e6c886, wrxzpvpsjnsrsmkj:9808f2c335a468cc51d04ebdba63bade14f3e5a908633679131bd951685942e5, trrmmwxqxgwynvkv:21ec56871405cf2fdf47adf7c041cb76018bed4abbadeaf5cbc16c2cf9d580bc, xspnyqysxrngrxpk:bc8b3fbee08b2992189f32cd6ebf357469199b371c16a1a347ebfeb0f6587e7f, ysmzkmxjwnjhmxyr:a052066b4f3668b0afc95f504dbbbecb650c06cf6843824c5ecdc47eea680c64, gywysjrszsrrkwrw:daf00409be9264d92b92bc521eb8219fa45df394bc87d01f2d74afc093b3f290)
	logPath := filepath.Join(dir, "requirements", core.StripReqIDPrefix(idA), "log.toml")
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

	// No-op modify adds NO log entry (tjkktkgxqmxjksqk:33ffeec7f85923cff9524b95559372b7245cd71a57dff47a2f9cbd74f7dd63b7)
	if code, _, _ := runCLI(t, dir, "", "modify", idA, "--text", "Req A", "-m", "noop", "--json"); code != 0 {
		t.Fatalf("noop modify failed")
	}
	b2 := mustReadFile(t, logPath)
	entries2 := mustParseLog(t, b2)
	if len(entries2) != 1 {
		t.Fatalf("noop modify added log entry: got %d", len(entries2))
	}

	// Modify with SHALL_AGENT set -> adds 1 entry at end with agent & prev=[e0.ID] (mmrjtmwzzyxyhnzr:130174dff9ecac9efbbcdf5c9801d92bfea39c442d499ac0bd733e42cc2c1e19, mxswzjmyhzzztkrq:fac07548ab00ddcc01c42969d2fdf4f30b39427c60675108dba0804b739fed1b, sjkgnvrjvpwgxjxq:92795ef983266c0278e9a27c619453b29f3514eb40d8306093c91ffc69da8d7d, sqkgmpqnvxvqwhtr:466506059671485d74fa46e7724325c22a46edd2f0ecc662d99dc438c0d0be54, hkqktvpkgvwrztgy:bcc4525feaf5b35fa146a150e54b74400baad162b6cedc493a203c92298c4679)
	t.Setenv("SHALL_AGENT", "test-agent")
	if code, out, errOut := runCLI(t, dir, "", "modify", idA, "--rationale", "because", "-m", "add rationale", "--json"); code != 0 {
		t.Fatalf("modify failed: %d %s %s", code, out, errOut)
	}
	b3 := mustReadFile(t, logPath)
	entries3 := mustParseLog(t, b3)
	if len(entries3) != 2 || entries3[0].ID != e0.ID {
		t.Fatalf("expected 2 entries preserving first: %+v", entries3)
	}
	e1 := entries3[1]
	if e1.Agent != "test-agent" || len(e1.Prev) != 1 || e1.Prev[0] != e0.ID || e1.Set["rationale"] != "because" {
		t.Errorf("unexpected second entry: %+v", e1)
	}

	// Link add/remove recorded sorted in link-add / link-remove (jngpgkzvnvjmyvng:0813d7398e416db3aacdac341bd0f4a054dbecd00ea2914d1b4e4cec8ae4e16d)
	_, outB, _ := runCLI(t, dir, "", "new", "--text", "Req B", "-m", "add B", "--json")
	var rB struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(outB), &rB)
	idB := rB.Changed[0].ID
	runCLI(t, dir, "", "link", idA, "refines", idB, "-m", "link")
	b4 := mustReadFile(t, logPath)
	entries4 := mustParseLog(t, b4)
	if len(entries4[2].LinkAdd) != 1 || entries4[2].LinkAdd[0] != "refines "+core.StripReqIDPrefix(idB) {
		t.Errorf("unexpected link-add: %+v", entries4[2].LinkAdd)
	}
	runCLI(t, dir, "", "unlink", idA, "refines", idB, "-m", "unlink")
	b5 := mustReadFile(t, logPath)
	entries5 := mustParseLog(t, b5)
	if len(entries5[3].LinkRemove) != 1 || entries5[3].LinkRemove[0] != "refines "+core.StripReqIDPrefix(idB) {
		t.Errorf("unexpected link-remove: %+v", entries5[3].LinkRemove)
	}

	// Illustration attach/detach records complete new attachment list in set (ztztvwgpnkjjnmrg:5692c790685e17be28d53fe9d9343aaa5536fde53d42c6d66c7bb3b976d46463)
	att := filepath.Join(t.TempDir(), "pic.txt")
	mustWriteFile(t, att, []byte("pic\n"), 0644)
	runCLI(t, dir, "", "attach", idA, att, "--description", "pic", "-m", "att")
	b6 := mustReadFile(t, logPath)
	entries6 := mustParseLog(t, b6)
	if _, ok := entries6[4].Set["attachment"]; !ok {
		t.Errorf("attach entry missing set.attachment: %+v", entries6[4].Set)
	}
	runCLI(t, dir, "", "detach", idA, "pic", "-m", "det")
	b7 := mustReadFile(t, logPath)
	entries7 := mustParseLog(t, b7)
	if atts, ok := entries7[5].Set["attachment"]; !ok || len(atts.([]core.Attachment)) != 0 {
		t.Errorf("detach entry should set empty attachment list: %+v", entries7[5].Set)
	}

	// Replay error if log entry adds existing link or removes non-existent link (wssrjrtjrpyykwmp:c6f64d5be35a0e9c4de143c4bd82cd2897aa94b7ef925b29e8f784a375634942)
	badEntries := append([]core.LogEntry(nil), entries5...)
	badRemove := core.LogEntry{
		Prev:       []string{badEntries[len(badEntries)-1].ID},
		Version:    ver1,
		Date:       badEntries[len(badEntries)-1].Date,
		Author:     badEntries[0].Author,
		Message:    "bad remove",
		LinkRemove: []string{"refines " + core.StripReqIDPrefix(idB)},
	}
	badRemove.ID, err = badRemove.ComputeID()
	if err != nil {
		t.Fatalf("ComputeID: %v", err)
	}
	badEntries = append(badEntries, badRemove)
	if _, err := core.ReplayAllEntries(badEntries); err == nil {
		t.Errorf("expected replay error when removing non-existent link")
	}
}

// Checks:
// - gvhnzxxrhgphpmsp:f4060299b911c4eef477123f14dfdb93b8eb25c771e42290c4f4b59917dec2ab
// - tzmjsqxtkhwqmnwm:6a7e06542a0d19b201f80430d671c4e063c737ce5f7a0f581020823f2128f378
// - nvtypphhwzkthjjy:07db53aff49482f73e3f052ccae27eacd6abec111a50b5658bea4c323045908f
func TestMergeLogEntryPrevAndOrder(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	_, outA, _ := runCLI(t, dir, "", "new", "--text", "Base", "-m", "base", "--json")
	var rA struct {
		Changed []struct{ ID string }
	}
	mustUnmarshal(t, []byte(outA), &rA)
	idA := rA.Changed[0].ID

	_, brOut, _ := runCLI(t, dir, "", "plumbing", "branch", "--json")
	var br struct{ Current string }
	mustUnmarshal(t, []byte(brOut), &br)

	runCLI(t, dir, "", "plumbing", "branch", "side")
	runCLI(t, dir, "", "modify", idA, "--text", "Side", "--rationale", "side-r", "-m", "side mod")
	runCLI(t, dir, "", "plumbing", "branch", br.Current)
	runCLI(t, dir, "", "modify", idA, "--text", "Main", "--rationale", "main-r", "-m", "main mod")

	// Merge taking theirs -> merge log entry has 2 prevs; set is relative to first prev (main),
	// and side's entry was appended after main's entry (gvhnzxxrhgphpmsp:f4060299b911c4eef477123f14dfdb93b8eb25c771e42290c4f4b59917dec2ab, nvtypphhwzkthjjy:07db53aff49482f73e3f052ccae27eacd6abec111a50b5658bea4c323045908f)
	code, out, errOut := runCLI(t, dir, "", "plumbing", "merge", "side", "--theirs", idA, "-m", "pick side", "--json")
	if code != 0 {
		t.Fatalf("merge failed: %d %s %s", code, out, errOut)
	}
	b := mustReadFile(t, filepath.Join(dir, "requirements", core.StripReqIDPrefix(idA), "log.toml"))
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
	// Check passes cleanly (replay independent of branch entry order, tzmjsqxtkhwqmnwm:6a7e06542a0d19b201f80430d671c4e063c737ce5f7a0f581020823f2128f378)
	if code, chkOut, _ := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Fatalf("check after merge failed: %s", chkOut)
	}
	_ = gitx.HeadCommit
}
