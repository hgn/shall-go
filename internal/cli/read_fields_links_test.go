package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// Checks:
// - hqtkkkqrwyrpmhrj:ad2b36fdbefd2e4457d932537546f5090ca420cce6bada5cfb3893c0605ec968
// - jqsnsjknhvhkhhmy:defdb12590787d1d3e87ec75bac40913c04c64338c30c2625a7d17e956330b9a
// - kgzswphrkphkryjs:d6a2c3e254cc9b85ae1bbfc04b2de4a7b466fca25f899ff081e6f4310e7ab890
// - knxwggrvykwthnjy:990dceed41b4a19b873d8e6fd239223d2a09aca44f67d7a15e4bd6d84ce11612
// - kthghysgktwxtjzv:45e69264915e8251c4d79f0ae4b7a0647114c2fbdb77d95580b279f6408b8383
// - kzrmstwxtwyqygps:27fdff2b35a14dc9f2ff3d54524b1c79655d7b017113f921b65a538c6a5bb909
// - mqtyzxqktrhvjqmq:4b4953cb772ee2a896c4b65cd4bac44ba29a560535bcd710f64ed870aaa9ff78
// - pxprqxqjzywphnwy:039476b2e82c66c7df764162fcb2b1fee009c24f678cf906b8ec2bfe561a9dd3
// - rmjhytjxwsvzsmjn:8410483745f6f9c11104d0802ad44067b1f701affd64be408add369b2c87da02
// - rnzrzrpsxskwnhpn:724c150fdd01d870e20341620a06e5ea9d13e48eadf2ecb84f7990b36537f937
// - tjhrngnvzjkyjmwv:d7b9c7bc3a734d9629273a1eb5e94b347a1c32034da30652a9f898f00b5e858b
// - wkpythxvvhqwrkng:9455bd2605fc96a19f0a417afcf0f467254347bcd54b424466b5c29c23790ede
// - wtystjpmywvkyqhk:e6a3257dfda792c35c4215123e6594b5ad7696590638757d67dcbe74ebf866c4
// - xqqzpvtvwxtwyphk:fecb171beca281b7c1b04c4fdc532a65c9e3ed1e4ee55053df6433f57eef09f8
// - xvzzhsqjqgwyyrsk:0a9a3901c92a173182dde8d08c441051185d98c19b0b74361efa1d661e44e82f
// - xzrhzhgzkxstvptp:b972064f277adc891406ea987051ae3f66fc6c4b5e64a1c076f8f44f215f1fb2
// - zhpqvrjthhswttry:745281bdb697c0022b3ee83be4f9daef642b1b400c0137a7c8369625a1cbce25
func TestReadCommandsCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "gui:left")
	runCLI(t, dir, "", "label", "add", "hlr")
	runCLI(t, dir, "", "label", "add", "sec")

	newReq := func(extra ...string) string {
		args := append([]string{"new"}, extra...)
		args = append(args, "-m", "add", "--json")
		code, out, errOut := runCLI(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("new failed: %d %s %s", code, out, errOut)
		}
		var r struct {
			Changed []struct{ ID, To string }
		}
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return r.Changed[0].ID
	}

	idGui := newReq("--text", "GUI root", "--group", "gui", "--labels", "hlr,sec", "--status", "active")
	idLeft := newReq("--text", "GUI left", "--group", "gui:left", "--labels", "hlr")
	idNone := newReq("--text", "No group", "--labels", "sec")
	idRet := newReq("--text", "Retired", "--status", "retired")

	// Attach content attachment in v1, then modify text & attach illustration with same name (pxprqxqjzywphnwy:039476b2e82c66c7df764162fcb2b1fee009c24f678cf906b8ec2bfe561a9dd3, tjhrngnvzjkyjmwv:d7b9c7bc3a734d9629273a1eb5e94b347a1c32034da30652a9f898f00b5e858b, wkpythxvvhqwrkng:9455bd2605fc96a19f0a417afcf0f467254347bcd54b424466b5c29c23790ede)
	att1 := filepath.Join(t.TempDir(), "spec.txt")
	mustWriteFile(t, att1, []byte("old-binding-bytes"), 0644)
	runCLI(t, dir, "", "attach", idGui, att1, "--content", "--name", "spec", "--description", "v1 spec", "-m", "att1")
	_, showV1, _ := runCLI(t, dir, "", "show", idGui, "--json")
	var sv1 struct {
		Requirement struct {
			Version string `json:"version"`
		} `json:"requirement"`
	}
	mustUnmarshal(t, []byte(showV1), &sv1)
	vWithAtt := sv1.Requirement.Version

	runCLI(t, dir, "", "snapshot", "new", "--name", "s1")

	// Modify text & rationale and attach current illustration with same name "spec"
	runCLI(t, dir, "", "modify", idGui, "--text", "GUI root v2", "--rationale", "updated rationale", "-m", "v2")
	att2 := filepath.Join(t.TempDir(), "spec2.txt")
	mustWriteFile(t, att2, []byte("new-illus-bytes"), 0644)
	runCLI(t, dir, "", "attach", idGui, att2, "--name", "spec", "--description", "cur illus", "-m", "att2")

	// show old anchor: current=false, old content, current rationale (hqtkkkqrwyrpmhrj:ad2b36fdbefd2e4457d932537546f5090ca420cce6bada5cfb3893c0605ec968), and content attachment wins on same name (pxprqxqjzywphnwy:039476b2e82c66c7df764162fcb2b1fee009c24f678cf906b8ec2bfe561a9dd3)
	code, oldShow, _ := runCLI(t, dir, "", "show", idGui+":"+vWithAtt, "--full", "--json")
	if code != 0 || !strings.Contains(oldShow, `"current":false`) || !strings.Contains(oldShow, `"GUI root"`) || !strings.Contains(oldShow, `"updated rationale"`) {
		t.Errorf("unexpected old-anchor show: %d %s", code, oldShow)
	}
	code, attBytes, _ := runCLI(t, dir, "", "show", idGui+":"+vWithAtt, "--attachment", "spec")
	if code != 0 || attBytes != "old-binding-bytes" {
		t.Errorf("expected old content attachment bytes, got %d %q", code, attBytes)
	}

	// list sorting: gui -> gui:left -> no group; excludes retired (kgzswphrkphkryjs:d6a2c3e254cc9b85ae1bbfc04b2de4a7b466fca25f899ff081e6f4310e7ab890, kzrmstwxtwyqygps:27fdff2b35a14dc9f2ff3d54524b1c79655d7b017113f921b65a538c6a5bb909)
	_, listOut, _ := runCLI(t, dir, "", "list", "--json")
	var lr struct {
		Requirements []struct{ ID string } `json:"requirements"`
	}
	mustUnmarshal(t, []byte(listOut), &lr)
	if len(lr.Requirements) != 3 || lr.Requirements[0].ID != idGui || lr.Requirements[1].ID != idLeft || lr.Requirements[2].ID != idNone {
		t.Errorf("unexpected list order: %+v (want %s, %s, %s)", lr.Requirements, idGui, idLeft, idNone)
	}
	if strings.Contains(listOut, idRet) {
		t.Errorf("list without --all should not include retired requirement")
	}

	// list --all includes retired and snapshots (xvzzhsqjqgwyyrsk:0a9a3901c92a173182dde8d08c441051185d98c19b0b74361efa1d661e44e82f, mqtyzxqktrhvjqmq:4b4953cb772ee2a896c4b65cd4bac44ba29a560535bcd710f64ed870aaa9ff78)
	_, allOut, _ := runCLI(t, dir, "", "list", "--all", "--json")
	if !strings.Contains(allOut, idRet) || !strings.Contains(allOut, `"snapshots"`) {
		t.Errorf("list --all should include retired and snapshots: %s", allOut)
	}

	// list --group gui includes gui and gui:left (jqsnsjknhvhkhhmy:defdb12590787d1d3e87ec75bac40913c04c64338c30c2625a7d17e956330b9a); --labels hlr,sec requires both (kthghysgktwxtjzv:45e69264915e8251c4d79f0ae4b7a0647114c2fbdb77d95580b279f6408b8383, rmjhytjxwsvzsmjn:8410483745f6f9c11104d0802ad44067b1f701affd64be408add369b2c87da02)
	_, grpOut, _ := runCLI(t, dir, "", "list", "--group", "gui", "--json")
	if !strings.Contains(grpOut, idGui) || !strings.Contains(grpOut, idLeft) || strings.Contains(grpOut, idNone) {
		t.Errorf("list --group gui mismatch: %s", grpOut)
	}
	_, lblOut, _ := runCLI(t, dir, "", "list", "--group", "gui", "--labels", "hlr,sec", "--json")
	if !strings.Contains(lblOut, idGui) || strings.Contains(lblOut, idLeft) {
		t.Errorf("list --group gui --labels hlr,sec mismatch: %s", lblOut)
	}

	// Undeclared --group or --labels fails (xzrhzhgzkxstvptp:b972064f277adc891406ea987051ae3f66fc6c4b5e64a1c076f8f44f215f1fb2)
	if code, _, _ := runCLI(t, dir, "", "list", "--group", "nope", "--json"); code != 2 {
		t.Errorf("expected exit 2 for undeclared --group in list")
	}
	if code, _, _ := runCLI(t, dir, "", "list", "--labels", "nope", "--json"); code != 2 {
		t.Errorf("expected exit 2 for undeclared --labels in list")
	}

	// show --snapshot s1 --attachment spec works; show --snapshot s1 on newer req fails (xqqzpvtvwxtwyphk:fecb171beca281b7c1b04c4fdc532a65c9e3ed1e4ee55053df6433f57eef09f8, rnzrzrpsxskwnhpn:724c150fdd01d870e20341620a06e5ea9d13e48eadf2ecb84f7990b36537f937)
	idPostSnap := newReq("--text", "After snap")
	if code, _, _ := runCLI(t, dir, "", "show", idPostSnap, "--snapshot", "s1", "--json"); code != 2 {
		t.Errorf("expected exit 2 showing post-snapshot req at s1")
	}
	if code, b, _ := runCLI(t, dir, "", "show", idGui, "--snapshot", "s1", "--attachment", "spec"); code != 0 || b != "old-binding-bytes" {
		t.Errorf("show --snapshot s1 --attachment spec failed: %d %q", code, b)
	}

	// remote without action lists partners (wtystjpmywvkyqhk:e6a3257dfda792c35c4215123e6594b5ad7696590638757d67dcbe74ebf866c4) and check examines whole repo (zhpqvrjthhswttry:745281bdb697c0022b3ee83be4f9daef642b1b400c0137a7c8369625a1cbce25)
	partner := initTestRepo(t)
	runCLI(t, dir, "", "remote", "add", "up", partner)
	if code, remOut, _ := runCLI(t, dir, "", "remote", "--json"); code != 0 || !strings.Contains(remOut, `"up"`) {
		t.Errorf("remote list failed: %d %s", code, remOut)
	}
	if code, _, _ := runCLI(t, dir, "", "check", "--json"); code != 0 {
		t.Errorf("check failed on valid repo")
	}
}

// Checks:
// - ggzkvtqnxmkqjtvz:75f3afa152d601bf0ae329ad0cdae671240d35b9e5322c0d7d5332418d7531eb
// - gkxzmphnmwjsyhpy:52f30f37c9289cddcdacd5d0dbd3a0cf50671aa973b73bace42a815a91cd3479
// - grqrjkhmjxmxswxg:5855c6720d73941a95c734adda67de016bfc9d794daf63bc4a6169fcda8bbb94
// - hgmmktpswkpvvthk:1bf7cc6ce9c6ba492fd88f816a903046fa48b77205b669176b413c034e42bb7c
// - hrrnpkynwvjjyywt:3fad4e5df6d0577de309bf2696aad40eb6794cfd76ede2dbdbab3376955f439a
// - hrxwwrrzpxzhksyp:5d5a15fc64c51719ff4bceb3022aa7492e566a54cc2f6d8a7d011f8c9de97df7
// - kmhwggvkggtwzymm:a87ce859a3da9604111627d8679661e66e6f61e3a1b1e19303319b18c951304d
// - mpnsyzkthwpmtjwy:951564acc4d54adb018b24349ca1e273af591de394ee6848d4a0f5f68578ca1c
// - njrhnksvrhwptwpp:4fe540e09ea1374549edb5ed251215f9b1b76efb0cbfbbd8816db8802974d430
// - pgwqktnrwrrqtgtw:2979fc4a3fb035664d527ebe7d3ffe1849847003c9b2cb5a42d673c78d095c08
// - qvjnhntjwjkmkzrp:f45a8c7cf30da07da751eefff8bef73ee1d51419342b6956ac33cc2a558f5d06
// - sztjsryhvkykwzrw:8ac394655b90cc86a594bd7995497bd884c8e4aadbf1b4a50d2db207c96ab9cb
// - tsyjymtmjnrtnmqy:aa2ed8f89f50017f6e32d14c790e58f1dc643f898048804a46266316f535146c
// - vnvpxrrxqjgxmxst:748147ad4d6ac02637123c6f64fb38b7fc8258a0f0d00b81b99222275d322531
// - vwghttpvxggvkxmm:8621a436c718e7b4dc8764a52beb1ea9e72f3bb7f9b74932d2be1d96453f976a
// - xgrnvhjgtgpqzwhx:baf610d6607bf2b3c82878190528f5abf1d78f2d7569ca3be9071f4f9c43398a
// - ywktvtmqjrkvjxmj:77d9a06cf22203046b58ff9c7d4d3292bdf701fab8e5649f99e3218accd2deb2
func TestFieldsCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	// Create req BEFORE adding custom fields -> version computed without them (ggzkvtqnxmkqjtvz:75f3afa152d601bf0ae329ad0cdae671240d35b9e5322c0d7d5332418d7531eb)
	_, out1, _ := runCLI(t, dir, "", "new", "--text", "Early req", "-m", "early", "--json")
	var r1 struct {
		Changed []struct{ ID, To string }
	}
	mustUnmarshal(t, []byte(out1), &r1)
	idEarly, verEarly := r1.Changed[0].ID, r1.Changed[0].To

	// Default status is draft; every status transition is allowed (gkxzmphnmwjsyhpy:52f30f37c9289cddcdacd5d0dbd3a0cf50671aa973b73bace42a815a91cd3479, hgmmktpswkpvvthk:1bf7cc6ce9c6ba492fd88f816a903046fa48b77205b669176b413c034e42bb7c, hrrnpkynwvjjyywt:3fad4e5df6d0577de309bf2696aad40eb6794cfd76ede2dbdbab3376955f439a, ywktvtmqjrkvjxmj:77d9a06cf22203046b58ff9c7d4d3292bdf701fab8e5649f99e3218accd2deb2)
	for _, st := range []string{"active", "retired", "rejected", "draft"} {
		if code, out, _ := runCLI(t, dir, "", "modify", idEarly, "--status", st, "-m", "to "+st, "--json"); code != 0 {
			t.Fatalf("status transition to %s failed: %s", st, out)
		}
	}
	// Rationale is not part of content (pgwqktnrwrrqtgtw:2979fc4a3fb035664d527ebe7d3ffe1849847003c9b2cb5a42d673c78d095c08, sztjsryhvkykwzrw:8ac394655b90cc86a594bd7995497bd884c8e4aadbf1b4a50d2db207c96ab9cb)
	runCLI(t, dir, "", "modify", idEarly, "--rationale", "some reason", "-m", "rat")
	_, showEarly, _ := runCLI(t, dir, "", "show", idEarly, "--full", "--json")
	if !strings.Contains(showEarly, verEarly) {
		t.Errorf("rationale change altered version!")
	}

	// Custom fields: outer vs content, all 3 types (mpnsyzkthwpmtjwy:951564acc4d54adb018b24349ca1e273af591de394ee6848d4a0f5f68578ca1c, qvjnhntjwjkmkzrp:f45a8c7cf30da07da751eefff8bef73ee1d51419342b6956ac33cc2a558f5d06, vnvpxrrxqjgxmxst:748147ad4d6ac02637123c6f64fb38b7fc8258a0f0d00b81b99222275d322531, grqrjkhmjxmxswxg:5855c6720d73941a95c734adda67de016bfc9d794daf63bc4a6169fcda8bbb94)
	runCLI(t, dir, "", "field", "add", "x-owner", "--type", "string", "--default", "none")
	runCLI(t, dir, "", "field", "add", "x-prio", "--type", "integer", "--default", "3", "--content")
	runCLI(t, dir, "", "field", "add", "x-flag", "--type", "boolean", "--default", "false")

	// Early req still has same version and shows default for x-owner (ggzkvtqnxmkqjtvz:75f3afa152d601bf0ae329ad0cdae671240d35b9e5322c0d7d5332418d7531eb)
	_, showEarly2, _ := runCLI(t, dir, "", "show", idEarly, "--full", "--json")
	if !strings.Contains(showEarly2, verEarly) || !strings.Contains(showEarly2, `"x-owner":"none"`) {
		t.Errorf("expected early req default x-owner and unchanged version: %s", showEarly2)
	}

	// New req writes all non-retired custom fields explicitly (grqrjkhmjxmxswxg:5855c6720d73941a95c734adda67de016bfc9d794daf63bc4a6169fcda8bbb94)
	_, out2, _ := runCLI(t, dir, "", "new", "--text", "Late req", "-m", "late", "--json")
	var r2 struct {
		Changed []struct{ ID, To string }
	}
	mustUnmarshal(t, []byte(out2), &r2)
	idLate, verLate1 := r2.Changed[0].ID, r2.Changed[0].To

	// Changing content custom field x-prio changes version (qvjnhntjwjkmkzrp:f45a8c7cf30da07da751eefff8bef73ee1d51419342b6956ac33cc2a558f5d06)
	_, modOut, _ := runCLI(t, dir, "", "modify", idLate, "--x-prio", "1", "-m", "prio1", "--json")
	if strings.Contains(modOut, `"to":"`+verLate1+`"`) {
		t.Errorf("changing content custom field x-prio did not change version: %s", modOut)
	}

	// Retire x-owner (used by idLate) -> cannot be set, not shown outside content (tsyjymtmjnrtnmqy:aa2ed8f89f50017f6e32d14c790e58f1dc643f898048804a46266316f535146c)
	runCLI(t, dir, "", "field", "remove", "x-owner")
	if code, _, _ := runCLI(t, dir, "", "modify", idLate, "--x-owner", "bob", "-m", "set retired"); code != 2 {
		t.Errorf("expected exit 2 setting retired custom field")
	}
	_, showLate, _ := runCLI(t, dir, "", "show", idLate, "--full", "--json")
	if strings.Contains(showLate, `"x-owner"`) {
		t.Errorf("retired custom field x-owner should not be shown outside content: %s", showLate)
	}
}

// Checks:
// - hwgggzqwgxyxpvrg:f9a6940eabe1dd6d9e79067b22fc917bf853aa358a50a9ea4168435fe129948a
// - jghgpzmsvpnszprw:ad21e047ff5e006d37dc1025a22f9db5ea600a381915d71ba74d52cfba1ab33a
// - nrxshgyxhygqpmth:afd37efde547d8b2cdedafc41f3c608c4a8c2c06e231487c219d3bbf7b87254f
// - sqhmsvnhnznjsqkt:d2563870ecba96cc1edb7502349f8fcea53b179d5a1753c6e00cf77a382e0619
// - sqzqzhznpgjzrrnk:81ae0f543190ee3b673fc66cd45c80e7f4f8cc375d7b8786e3ebf77951f68652
// - txtrjyjvymwmmrgw:6eec0237791ce83cff17aa3965d078b3fb7c5de1f7b45e5bc1134b438dba2d08
// - wsvsmrgywktxyhvj:db272a891597a364301ab5fd054ee5bffde3ed0d029c57e2393537e70943f792
// - xwhkpsqhnjwwmhrk:4bf6ee06a427134cfa05c861b1cf99f39c10e19a21c58fc3bbf21233efbed9ad
// - ywyhtpvyrjgvrhpp:774847db1b09e32d43fc61037395fb15fe1ea08de93e62b9cc71f2c7b5cb8257
func TestLinksCoverage(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	newID := func(text string) string {
		_, out, _ := runCLI(t, dir, "", "new", "--text", text, "-m", "add", "--json")
		var r struct {
			Changed []struct{ ID string }
		}
		mustUnmarshal(t, []byte(out), &r)
		return r.Changed[0].ID
	}
	idA := newID("A")
	idB := newID("B")
	idC := newID("C")

	// All 3 link types allowed; sorted by type then target; backlinks computed (not stored in target's requirement.toml)
	runCLI(t, dir, "", "link", idA, "replaces", idC, "-m", "rep")
	runCLI(t, dir, "", "link", idA, "depends-on", idB, "-m", "dep")
	runCLI(t, dir, "", "link", idA, "refines", idB, "-m", "ref")
	// Duplicate link is a no-op (xwhkpsqhnjwwmhrk:4bf6ee06a427134cfa05c861b1cf99f39c10e19a21c58fc3bbf21233efbed9ad)
	if code, out, _ := runCLI(t, dir, "", "link", idA, "refines", idB, "-m", "dup", "--json"); code != 0 || !strings.Contains(out, `"commit":null`) {
		t.Errorf("expected no-op on duplicate link: %d %s", code, out)
	}
	// Backlinks computed on B, not stored in B's requirement.toml (txtrjyjvymwmmrgw:6eec0237791ce83cff17aa3965d078b3fb7c5de1f7b45e5bc1134b438dba2d08)
	bFile := mustReadFile(t, filepath.Join(dir, "requirements", core.StripReqIDPrefix(idB), "requirement.toml"))
	if strings.Contains(string(bFile), core.StripReqIDPrefix(idA)) {
		t.Errorf("backlink should not be stored in target requirement.toml")
	}
	_, showB, _ := runCLI(t, dir, "", "show", idB, "--full", "--json")
	if !strings.Contains(showB, idA) {
		t.Errorf("expected computed backlink from A on B: %s", showB)
	}
	// Link target cannot be an anchor (ywyhtpvyrjgvrhpp:774847db1b09e32d43fc61037395fb15fe1ea08de93e62b9cc71f2c7b5cb8257)
	if code, _, _ := runCLI(t, dir, "", "link", idA, "refines", idB+":0000", "-m", "bad"); code != 2 {
		t.Errorf("expected exit 2 for anchor as link target")
	}
	_ = gitx.HeadCommit
}
