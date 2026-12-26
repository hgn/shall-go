package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// Checks:
// - 003ce316-ffed-4dd4-8764-6f25a6455285:be91b3cc6fbac800078e368c53f7ea066ef6efb83955f9aae6269b9629cc4cde
// - f28f58f3-b4b9-4884-b856-401374fdddd6:51f58f3648a4048913ec0b21950e7b046c97b85ead2c4b4dcd2d00fdfa15a4ec
// - ca6e10c0-1970-4911-8743-0ee3df214c53:ed12c0db000689b2f37fa95b98e689b2d150b5545c4cff2e38e11c4d8e05ff5c
// - 918e47e3-55fb-48a9-af43-985ffb2a5867:6649eef63c2832c925284f4bd8e45f6bc66dcb82b711b6909570c7e224e2c266
// - 0747bf9c-c9ad-4ea8-a17f-202053a75299:a59b5bcbc0eeba461fa4f1ba2ee2003517b6f8c5138e7369a59523ba3e2aad7e
// - 5383f6b0-c15c-408e-8001-3ff3b60a890d:c1b354bdb49ae30bbcd6c033874d0b985babbfb9f79aab656301d74b070cb597
// - f9460147-daae-4137-8a42-531648b0cfab:26b0e81d3e16f5fff648db7d9b786fee05a9b35ba024e869c8b44b48557a7d3e
// - d8df3bf1-8862-40ce-a6d6-1fdba8cb5f5e:0deae98f1aef267dca9cf30ce549eaa869c1c424a6a768fc4922fb0cc8b5f6b8
// - 03cee030-b080-44f7-8aae-57d514fd1b72:d0e36e7c2801a6668aac80f9a67920965f46f3d84a91515ae7b3c244f3f264ce
// - 7585fb6c-fdcc-4036-b6eb-5c75265e8ee9:f3303911c0f0b7ab3aa4e6cc7ba307358cce14ca90e15cb301b8704743bb8e7b
func TestGroupLabelField(t *testing.T) {
	dir := initTestRepo(t)

	// Add nested group -> declares parent automatically
	code, out, errOut := runCLI(t, dir, "", "group", "add", "gui:left", "--json")
	if code != 0 {
		t.Fatalf("group add failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "group", []byte(out))
	if !strings.Contains(out, `["gui"],["gui","left"]`) {
		t.Errorf("expected parent and child group, got %s", out)
	}

	// Cannot remove parent while child exists
	code, out, _ = runCLI(t, dir, "", "group", "remove", "gui", "--json")
	if code != 2 {
		t.Fatalf("expected exit 2 removing parent group with subgroup, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Label add and list
	code, out, _ = runCLI(t, dir, "", "label", "add", "hlr", "--json")
	if code != 0 {
		t.Fatalf("label add hlr failed: %d %s", code, out)
	}
	validateJSONSchema(t, "label", []byte(out))
	code, out, _ = runCLI(t, dir, "", "label", "add", "llr", "--json")
	if code != 0 {
		t.Fatalf("label add llr failed: %d %s", code, out)
	}
	validateJSONSchema(t, "label", []byte(out))

	// Field add, idempotent re-add, contradicting re-add, remove unused
	code, out, _ = runCLI(t, dir, "", "field", "add", "x-team", "--type", "string", "--default", "", "--json")
	if code != 0 {
		t.Fatalf("field add failed: %d %s", code, out)
	}
	validateJSONSchema(t, "field", []byte(out))

	// Re-add identical -> no-op (commit: null)
	code, out, _ = runCLI(t, dir, "", "field", "add", "x-team", "--type", "string", "--default", "", "--json")
	if code != 0 || !strings.Contains(out, `"commit":null`) {
		t.Fatalf("expected no-op on identical field add: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "field", []byte(out))

	// Re-add with different default -> fails
	code, out, _ = runCLI(t, dir, "", "field", "add", "x-team", "--type", "string", "--default", "other", "--json")
	if code != 2 {
		t.Fatalf("expected failure on contradicting field add, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// Remove unused field -> deletes declaration completely
	code, out, _ = runCLI(t, dir, "", "field", "remove", "x-team", "--json")
	if code != 0 || strings.Contains(out, `"x-team"`) {
		t.Fatalf("expected unused field to be deleted: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "field", []byte(out))

	// Check repo is still clean
	code, out, _ = runCLI(t, dir, "", "check", "--json")
	if code != 0 {
		t.Fatalf("check failed: %d %s", code, out)
	}
}

// Checks:
// - 61a4b040-9ab8-4e55-bf12-a89854816ada:830bfbca573700e0195ed8a3c474559682a4cf94cff4f85a458f96eecc164afe
// - 1eaab18d-18b8-4c6f-abcc-b8390269f0db:213745493ea7799816bb6a0eb801c4fe516a1a2e967f0a4b2f19cebe15de2370
// - 2668ec5a-7a45-4f55-a14c-5e080739ed43:5c2675b77466a08c2f41f6c97275d7782ff162681c156359350aec5b047136f0
// - 820ec13d-36e4-40e4-ac46-8624c292cc80:4d7131801257afed000b7f72beafd148bab231d1a3866e8387bec7d3a01dd19a
// - 08df60f4-ab92-46df-a8c0-87c7ea715928:93621ae7f513d879b129c5f412a86199b2a03886d4293fe32ee8d79d6663b52c
// - 40a48696-e851-4a0a-a3bd-32c2d2af37d1:115019c6d2dc4e6a4d7ffc2be426b5788c48559d037b6d78af62a88a3631a118
// - aa988fc1-d97c-45be-be63-758536959912:1c519e8b0aae2734d1b8354e24f600537595e32a8d888c3e38c488f80da154a1
// - 2eadf529-8dd9-4936-b85a-038afc3aa6fc:6a319a5a5646613a917b7935ca6eaff8585331f3ae7634e57d84d3d3a94bd462
// - f68d0eb1-6ca5-49cb-b456-9173f0ccd8ba:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5
// - b04886dd-1e99-4856-93c3-22096e1116c8:555479cb790f6286b6c6f8fc049c2de75cd3912d75f748a99922f2e18c67de16
func TestNewModifyShowListAndFilter(t *testing.T) {
	dir := initTestRepo(t)
	runCLI(t, dir, "", "group", "add", "gui:left")
	runCLI(t, dir, "", "label", "add", "hlr")
	runCLI(t, dir, "", "label", "add", "llr")
	runCLI(t, dir, "", "field", "add", "x-team", "--type", "string", "--default", "core")

	// Create requirement using stdin for --text
	code, out, errOut := runCLI(t, dir, "The system responds quickly.\n",
		"new", "--text", "-", "--group", "gui:left", "--labels", "llr", "--x-team", "ui", "-m", "initial", "--json")
	if code != 0 {
		t.Fatalf("new failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "new", []byte(out))

	var newResp struct {
		Changed []struct {
			ID string `json:"id"`
			To string `json:"to"`
		} `json:"changed"`
	}
	if err := json.Unmarshal([]byte(out), &newResp); err != nil {
		t.Fatal(err)
	}
	id := newResp.Changed[0].ID
	v1 := newResp.Changed[0].To

	// Modify text and status
	code, out, errOut = runCLI(t, dir, "", "modify", id+":"+v1[:6], "--text", "The system responds within 50 ms.", "--status", "active", "--rationale", "Measured.", "-m", "tighten latency", "--json")
	if code != 0 {
		t.Fatalf("modify failed: %d %s %s", code, out, errOut)
	}
	validateJSONSchema(t, "modify", []byte(out))

	// Modifying with stale anchor fails (aa988fc1)
	code, out, _ = runCLI(t, dir, "", "modify", id+":"+v1[:6], "--status", "retired", "-m", "stale", "--json")
	if code != 2 {
		t.Fatalf("expected failure with stale anchor, got %d", code)
	}
	validateJSONSchema(t, "error", []byte(out))

	// No-op modify produces commit: null
	code, out, _ = runCLI(t, dir, "", "modify", id, "--status", "active", "-m", "noop", "--json")
	if code != 0 || !strings.Contains(out, `"commit":null`) {
		t.Fatalf("expected no-op modify: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "modify", []byte(out))

	// Show current (--full --log --versions)
	code, out, _ = runCLI(t, dir, "", "show", id[:8], "--full", "--log", "--versions", "--json")
	if code != 0 {
		t.Fatalf("show failed: %d %s", code, out)
	}
	validateJSONSchema(t, "show", []byte(out))
	if !strings.Contains(out, `"current":true`) {
		t.Errorf("expected current:true, got %s", out)
	}

	// Show old anchor -> current:false
	code, out, _ = runCLI(t, dir, "", "show", id[:8]+":"+v1[:6], "--json")
	if code != 0 {
		t.Fatalf("show old anchor failed: %d %s", code, out)
	}
	validateJSONSchema(t, "show", []byte(out))
	if !strings.Contains(out, `"current":false`) {
		t.Errorf("expected current:false for old version, got %s", out)
	}

	// List with group, labels, and CEL filter
	code, out, _ = runCLI(t, dir, "", "list", "--group", "gui", "--labels", "llr", "--filter", `req.status == "active" && req["x-team"] == "ui" && timestamp(req.modified) > timestamp("2020-01-01T00:00:00Z")`, "--json")
	if code != 0 {
		t.Fatalf("list with CEL filter failed: %d %s", code, out)
	}
	validateJSONSchema(t, "list", []byte(out))
	if !strings.Contains(out, id) {
		t.Errorf("expected %s in list output, got %s", id, out)
	}

	// Retire x-team -> still appears in requirement, so retired = true
	code, out, _ = runCLI(t, dir, "", "field", "remove", "x-team", "--json")
	if code != 0 || !strings.Contains(out, `"retired":true`) {
		t.Fatalf("expected retired:true on used field remove: code=%d out=%s", code, out)
	}
	validateJSONSchema(t, "field", []byte(out))

	// Text list table output
	code, out, _ = runCLI(t, dir, "", "list")
	if code != 0 || !strings.Contains(out, "ID") || !strings.Contains(out, id[:8]) {
		t.Fatalf("list text failed: code=%d out=%s", code, out)
	}

	// Check repository integrity + history
	code, out, _ = runCLI(t, dir, "", "check", "--history", "--json")
	if code != 0 {
		t.Fatalf("check --history failed: %d %s", code, out)
	}
	validateJSONSchema(t, "check", []byte(out))
}
