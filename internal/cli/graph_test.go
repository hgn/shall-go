package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// Checks:
// - jnvgvthjrksnhspn:ff0d535e5aba632d1944ab5a74dafbb8b6672b5780d3f95e758c32e2fbd9b9a4
// - jxwrrsjwmpwkmyjm:6397438d15509b49690bee80ceff674578b65f094bef264f23830dda87510c41
// - kjtgmnpgvgqwjzhq:39856c4be11b111f68eec1047b852c8fc375f91f25becb9a57d67dbbb5a19fd9
// - kqzpjxkwtjhxxwjm:a779c1fdacb168354ec7c5f868de91a065aa5140ab4df74231dd402ca9821707
// - nnkhgtgjnngyvkmh:46a7778b42026271de8031ff71800797bac293c00edc269291ab76d143740d07
// - pmqkrvpwxwgnmnwh:d5dfce0697809130c905644e1474fe73989f55caffb4d294a0b8b06cdb82700c
// - pwpzjwygxghxwykq:69ec05c9a27fcac43f80042c600ca6c6d2dd7bf197918faaa22d5d24370c4eb1
// - pynthvrmqjvmrwvw:8ee6a740fdf6e337d9df63a7d95644dac7b2d2da36ed017e493804ae634e38d4
// - pzhstpwmnsjzshnk:ef4a53a5db9b2e48c51e21da9028897c448bd9daab0e87d2c69b7c0298c32dbd
// - rhmgwpqphxqrtqyg:4294d70b542b3567c7cbc007863b6278c211efa2a88e4169cf5f8957c91d1cae
// - rhpqwxqnsvszpjpt:94ac12020bdbdb61748dac622df2347d15894aa80299f4c3b9850b551ca2c713
// - symrynnmjhxpmzvs:ce61bae2b36b27979c5e2758af3bfb81d6083b5cc39a723211dedcfc73caca72
// - tgrpgyjvwmvhnxvs:cde4719b448940b4812dae66abd7d20efef14e0f20323ad90437c1f5173b90b7
// - tyxstpsmpjwktznm:b82e951aa5b19701eb32b5eec6ec34ddec6dd83ee327979981fd196e7cfe3be9
// - vkyrxxwwpqkkhvtq:b64368f204d683ec11c75a4126e6134bf8b121fccd9b3e1db7afd7d6e1a90a0f
// - wqjqwrrgjqszwqqq:92da209144e2ef6ef31443e9e60f1a3a7ef2e1996f17a091473735a2edc18b12
// - ywttntwwwkwhsrtj:bccdf28e6e94ee304334e118a14d5c5bb5fb2d7a459a55dd90b73e23acf74abf
// - xtzvhkpmpmxvzrjx:68b745f460bbf07d23c17655550f730354f3c4fe01468eded556946253f82e81
func TestShallGraphCommand(t *testing.T) {
	t.Parallel()
	// 1. --json fails with JSON error (pynthvrmqjvmrwvw)
	dir := initTestRepo(t)
	code, out, _ := runCLI(t, dir, "", "graph", "--json")
	if code != 2 {
		t.Fatalf("graph --json must fail with exit 2, got %d: %s", code, out)
	}
	validateJSONSchema(t, "error", []byte(out))

	// 2. Empty repo produces valid self-contained HTML without external links (tyxstpsmpjwktznm)
	code, htmlEmpty, errOut := runCLI(t, dir, "", "graph")
	if code != 0 {
		t.Fatalf("graph on empty repo failed: %d %s", code, errOut)
	}
	if !strings.HasPrefix(htmlEmpty, "<!DOCTYPE html>") || strings.Contains(htmlEmpty, "http://") || strings.Contains(htmlEmpty, "https://") {
		t.Errorf("graph output must be self-contained HTML with no external URLs")
	}

	// 3. Setup groups, labels, partner, statuses, links (refines + replaces), and XSS payload
	partner := initTestRepo(t)
	_, pOut, _ := runCLI(t, partner, "", "new", "--text", "Partner requirement text", "-m", "add p", "--json")
	var pr struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(pOut), &pr)
	pid := pr.Changed[0].ID

	runCLI(t, dir, "", "remote", "add", "sys", partner, "-m", "add partner")
	runCLI(t, dir, "", "group", "add", "core", "-m", "add core")
	runCLI(t, dir, "", "group", "add", "ui", "-m", "add ui")
	runCLI(t, dir, "", "label", "add", "hlr", "-m", "add hlr")
	runCLI(t, dir, "", "label", "add", "llr", "-m", "add llr")

	_, n1, _ := runCLI(t, dir, "", "new", "--group", "core", "--labels", "hlr", "--text", "Goal with <script>alert(1)</script> & </script>", "-m", "add 1", "--json")
	var r1 struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(n1), &r1)
	id1 := r1.Changed[0].ID
	runCLI(t, dir, "", "modify", id1, "--status", "active", "-m", "activate 1")

	_, n2, _ := runCLI(t, dir, "", "new", "--group", "ui", "--labels", "llr", "--text", "Refines goal and partner", "-m", "add 2", "--json")
	var r2 struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(n2), &r2)
	id2 := r2.Changed[0].ID
	runCLI(t, dir, "", "link", id2, "refines", id1, "-m", "link 2->1")
	runCLI(t, dir, "", "link", id2, "depends-on", pid, "-m", "link 2->partner")

	_, n3, _ := runCLI(t, dir, "", "new", "--group", "ui", "--labels", "llr", "--text", "Rejected req", "-m", "add 3", "--json")
	var r3 struct{ Changed []struct{ ID string } }
	_ = json.Unmarshal([]byte(n3), &r3)
	id3 := r3.Changed[0].ID
	runCLI(t, dir, "", "modify", id3, "--status", "rejected", "-m", "reject 3")
	runCLI(t, dir, "", "link", id2, "replaces", id3, "-m", "replace 3")

	runCLI(t, dir, "", "snapshot", "new", "--name", "s1", "-m", "snap")

	// Extract embedded JSON payload helper
	extractPayload := func(html string) graphPayload {
		t.Helper()
		const startTag = `<script id="shall-data" type="application/json">`
		i := strings.Index(html, startTag)
		if i < 0 {
			t.Fatalf("missing embedded data script")
		}
		rest := html[i+len(startTag):]
		j := strings.Index(rest, "</script>")
		if j < 0 {
			t.Fatalf("missing closing script tag")
		}
		raw := rest[:j]
		// pwpzjwygxghxwykq: raw script text must never contain unescaped </script>
		if strings.Contains(raw, "<script>") || strings.Contains(raw, "</script>") {
			t.Errorf("embedded JSON contains unescaped script tags: %s", raw)
		}
		var pl graphPayload
		if err := json.Unmarshal([]byte(raw), &pl); err != nil {
			t.Fatalf("unmarshal embedded payload: %v", err)
		}
		return pl
	}

	// Default selection excludes rejected id3, includes id1 and id2, and puts partner pid & unshown id3 in Outside (kqzpjxkw, tgrpgyjv)
	code, htmlDef, errOut := runCLI(t, dir, "", "graph")
	if code != 0 {
		t.Fatalf("graph failed: %d %s", code, errOut)
	}
	plDef := extractPayload(htmlDef)
	if len(plDef.Requirements) != 2 {
		t.Fatalf("expected 2 non-ended requirements by default, got %d", len(plDef.Requirements))
	}
	if _, ok := plDef.Outside[pid]; !ok || plDef.Outside[pid].Partner != "sys" || plDef.Outside[pid].Text != "Partner requirement text" {
		t.Errorf("expected partner %s in outside map with text and partner name, got: %+v", pid, plDef.Outside[pid])
	}
	if _, ok := plDef.Outside[id3]; !ok || plDef.Outside[id3].Text != "Rejected req" {
		t.Errorf("expected unshown linked requirement %s in outside map with text, got: %+v", id3, plDef.Outside[id3])
	}

	// --group ui excludes id1 from Requirements but puts id1 in Outside (tgrpgyjv)
	code, htmlUI, _ := runCLI(t, dir, "", "graph", "--group", "ui")
	if code != 0 {
		t.Fatalf("graph --group ui failed")
	}
	plUI := extractPayload(htmlUI)
	if len(plUI.Requirements) != 1 || plUI.Requirements[0].ID != id2 {
		t.Fatalf("expected only %s in --group ui, got %+v", id2, plUI.Requirements)
	}
	if _, ok := plUI.Outside[id1]; !ok {
		t.Errorf("expected filtered-out target %s in outside map", id1)
	}

	// --all includes rejected id3; --labels, --filter, --snapshot work identically to list (kqzpjxkw)
	code, htmlAll, _ := runCLI(t, dir, "", "graph", "--all")
	if code != 0 || len(extractPayload(htmlAll).Requirements) != 3 {
		t.Errorf("graph --all expected 3 requirements")
	}
	code, htmlLbl, _ := runCLI(t, dir, "", "graph", "--labels", "hlr")
	if code != 0 || len(extractPayload(htmlLbl).Requirements) != 1 {
		t.Errorf("graph --labels hlr expected 1 requirement")
	}
	code, htmlFlt, _ := runCLI(t, dir, "", "graph", "--filter", `req.status == "active"`)
	if code != 0 || len(extractPayload(htmlFlt).Requirements) != 1 {
		t.Errorf("graph --filter expected 1 requirement")
	}
	code, htmlSnap, _ := runCLI(t, dir, "", "graph", "--snapshot", "s1")
	if code != 0 || extractPayload(htmlSnap).Snapshot != "s1" {
		t.Errorf("graph --snapshot s1 failed")
	}
}
