package core

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readTestExample(t *testing.T, name string) []byte {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "examples", name)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read example %s: %v", name, err)
	}
	return b
}

// Checks:
// - 395fcda1-65e1-477c-a6e3-2f3b0cdbc65b:24e2706ed44802505fbeac0e61efe051c09871ca32fcbf7a9d2da347c2c160eb
// - 97aa2f33-5a61-47bb-b785-a3b3c2e25b31:9671670a86afd55189aea3e0e52348472ac8fb51517f442766abee309e4587cb
// - 19ca5469-97dc-410b-bf84-4afba6710853:d96a7511a8522b9cbc1f6b4c6a725887c909e68d7b66cf32c690d6ab02b35d00
func TestVersionExamples(t *testing.T) {
	type example struct {
		TOML      string `json:"toml"`
		Canonical string `json:"canonical"`
		Version   string `json:"version"`
	}
	var examples []example
	if err := json.Unmarshal(readTestExample(t, "version-examples.json"), &examples); err != nil {
		t.Fatalf("unmarshal version-examples.json: %v", err)
	}
	if len(examples) == 0 {
		t.Fatal("expected non-empty version examples")
	}
	for i, ex := range examples {
		c, err := ParseVersionFile([]byte(ex.TOML))
		if err != nil {
			t.Fatalf("example %d: ParseVersionFile: %v", i, err)
		}
		canon, err := CanonicalJSON(c.ToMap())
		if err != nil {
			t.Fatalf("example %d: CanonicalJSON: %v", i, err)
		}
		if string(canon) != ex.Canonical {
			t.Errorf("example %d canonical mismatch:\n got: %s\nwant: %s", i, string(canon), ex.Canonical)
		}
		ver, err := c.Version()
		if err != nil {
			t.Fatalf("example %d: Version: %v", i, err)
		}
		if ver != ex.Version {
			t.Errorf("example %d version mismatch:\n got: %s\nwant: %s", i, ver, ex.Version)
		}
	}
}

// Checks:
// - 8e834c96-d9f1-42bd-bbe2-3dd2bb8e77cf:4197daaa59cd3daa964676c58fcde5a5d2c2bef334155dcb4e72f46143c95c78
// - 551606c2-5b49-433d-b3ad-83bb7d6be0bb:e653fd620a24c3f177439dc28df0a0b3b8367f41dd4e4a70a993b6fcb6cfedad
// - 9721e0e2-fea8-4cd6-a85c-0c8c0e125600:0bcccecd32e2eabeb2bb6fef68a1260a4b5db574ec52b2893a2b150a571d72ee
// - f95fcd5c-fd10-4204-b8eb-003cd716ee88:40ac5cf5383cc6418991028cc6a1e3d3c125e6b6ca6bd04adbae7c7380b6a415
// - 07027b20-be2f-430f-8a1d-abe14616d27e:82b6744947492e9807250fc0e9065a124dc11afdb4b4f7cac76aba30922a97f8
// - 7bb6f06a-f362-4fee-a9c5-0f735d5033e8:135296370f1c3c4552bb2bdca43b351e9fc33b51f155cbe944ea65cf54ad178e
// - 61d7cd05-a637-48a5-af9c-afdb9fc7dee3:7279dea96e53bc38124f4b0e8413b9591e6284790403978fd4482b5dd5b694fd
// - fc5aa454-ab4f-479e-9c4c-5c40af3a47bd:66826868088514e414c9e6e8c73e1b3a40adcb4bc9a3bcdf308b1616a533d435
// - c8218799-c4c0-4cdd-9ebf-b9a528bab613:7f250b1fa251ae530e71281496068c7624a317e5c894f1f9f150964bafdcfbb9
func TestLogExampleAndReplay(t *testing.T) {
	entries, err := ParseLog(readTestExample(t, "log.toml"))
	if err != nil {
		t.Fatalf("ParseLog: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 log entries, got %d", len(entries))
	}
	if err := ValidateLogStructure(entries); err != nil {
		t.Fatalf("ValidateLogStructure: %v", err)
	}

	// Check first-entry.txt canonical JSON
	wantCanon := strings.TrimSuffix(string(readTestExample(t, "first-entry.txt")), "\n")
	gotCanon, err := CanonicalJSON(entries[0].HashableMap())
	if err != nil {
		t.Fatalf("CanonicalJSON first entry: %v", err)
	}
	if string(gotCanon) != wantCanon {
		t.Errorf("first-entry canonical JSON mismatch:\n got: %s\nwant: %s", string(gotCanon), wantCanon)
	}

	// Check all three entry IDs
	for i, e := range entries {
		id, err := e.ComputeID()
		if err != nil {
			t.Fatalf("entry %d ComputeID: %v", i, err)
		}
		if id != e.ID {
			t.Errorf("entry %d ID mismatch:\n got: %s\nwant: %s", i, id, e.ID)
		}
	}

	// Replay log and compare with requirement.toml example
	req, err := ParseRequirement(readTestExample(t, "requirement.toml"))
	if err != nil {
		t.Fatalf("ParseRequirement: %v", err)
	}
	reqVer, err := req.Content.Version()
	if err != nil {
		t.Fatalf("req.Content.Version: %v", err)
	}
	st, err := ReplayLog(entries, "")
	if err != nil {
		t.Fatalf("ReplayLog: %v", err)
	}
	if err := StatesMatchRequirement(st, req, reqVer); err != nil {
		t.Fatalf("StatesMatchRequirement: %v", err)
	}

	// Round-trip format and parse
	formatted := FormatLogTOML(entries)
	entries2, err := ParseLog(formatted)
	if err != nil {
		t.Fatalf("ParseLog round-trip: %v", err)
	}
	for i := range entries {
		id2, err := entries2[i].ComputeID()
		if err != nil || id2 != entries[i].ID {
			t.Fatalf("round-trip entry %d ID mismatch: %s vs %s (err=%v)", i, id2, entries[i].ID, err)
		}
	}
}

// Checks:
// - dad28315-96a0-466c-8dbf-270dab0bad93:4c983c20b6d6e471ea81cbe24ebcd37898f06c4a943fb69e601279f7dac7b82e
// - 32739b1d-7823-4877-a206-622a47dc578d:c52842b9a52a506c35f54eefa1bf99225338ead0caf2f749f6baacdf6573713a
// - afc70b35-0263-4e1b-b300-309538bbe0ca:ae248a2b9f95c7146343032c886ff83eec70415f5560afcb18028812c4ac0096
// - 603f37b5-7f5e-4bbd-8337-7b3a117d5fb5:79c55761841ca6215825632440e34cccca3d4740ccd1dba5fb6b8a059a866bf0
// - 5d720743-9839-4fc1-86cb-ad0ef060af88:f5dfb6e19b59af2cc659ef3e706dc268ee16f469af3e6baf8f6f54f8b527390d
// - ae1d4c96-cfce-42f4-b418-5594dc425afb:12710bcc2015096c506056f85ce8c0360060d0d473d74a67083df58935da9cae
func TestSnapshotExample(t *testing.T) {
	metaBytes := readTestExample(t, "meta.toml")
	refsBytes := readTestExample(t, "refs.txt")
	cfgBytes := readTestExample(t, "config.toml")
	wantCanon := strings.TrimSuffix(string(readTestExample(t, "canonical.txt")), "\n")

	meta, err := ParseSnapshotMeta(metaBytes)
	if err != nil {
		t.Fatalf("ParseSnapshotMeta: %v", err)
	}
	if SHA256Bytes(refsBytes) != meta.Refs {
		t.Errorf("refs hash mismatch: got %s want %s", SHA256Bytes(refsBytes), meta.Refs)
	}
	if SHA256Bytes(cfgBytes) != meta.Config {
		t.Errorf("config hash mismatch: got %s want %s", SHA256Bytes(cfgBytes), meta.Config)
	}
	gotCanon, err := CanonicalJSON(meta.HashableMap())
	if err != nil {
		t.Fatalf("CanonicalJSON meta: %v", err)
	}
	if string(gotCanon) != wantCanon {
		t.Errorf("snapshot canonical JSON mismatch:\n got: %s\nwant: %s", string(gotCanon), wantCanon)
	}
	gotID, err := meta.ComputeID()
	if err != nil {
		t.Fatalf("ComputeID: %v", err)
	}
	if gotID != meta.ID {
		t.Errorf("snapshot ID mismatch:\n got: %s\nwant: %s", gotID, meta.ID)
	}
	if meta.DirName() != "2027-01-16-b5636bb2" {
		t.Errorf("DirName mismatch: got %s", meta.DirName())
	}

	refs, err := ParseSnapshotRefs(refsBytes)
	if err != nil {
		t.Fatalf("ParseSnapshotRefs: %v", err)
	}
	if len(refs) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(refs))
	}
	if !bytes.Equal(FormatSnapshotRefs(refs), refsBytes) {
		t.Errorf("FormatSnapshotRefs round-trip mismatch")
	}
}

// Checks:
// - ad567f82-6b90-412f-9958-6bcc1eb736fa:75035f75f59f9b4da3efe518fdd5d7bdf92e94213f526cd0db60b0bfbdaf2fac
// - 667ffdca-0352-44d2-9ce9-113400b34d50:3770671e3c3df535e6be94638defb4738b718af8be07db7c1ef88ea76f3addb1
// - 6ec88cc5-42de-4bd1-83da-5727743ce3f6:f41ab2a0eb6d0ef75d0491b5183dce6541dbcce8a8cc4aff145475fc07f36091
// - c531dfa0-5187-489c-aab2-84818204f4b4:7dd8c0746c4a441341820cd9d4b5808ca1da271300a18e4aeccc73e863757d3b
func TestConfigAndRequirementExamples(t *testing.T) {
	cfg, err := ParseConfig(readTestExample(t, "shall.toml"))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	if cfg.SpecVersion != "0.1" || len(cfg.Groups) != 2 || len(cfg.Labels) != 3 || len(cfg.Fields) != 1 || len(cfg.Remotes) != 1 {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
	out, err := FormatConfig(cfg)
	if err != nil {
		t.Fatalf("FormatConfig: %v", err)
	}
	if _, err := ParseConfig(out); err != nil {
		t.Fatalf("ParseConfig round-trip: %v", err)
	}

	// Missing parent group must fail
	if _, err := ParseConfig([]byte("spec-version = \"0.1\"\ngroups = [[\"gui\", \"left\"]]\n")); err == nil {
		t.Error("expected error for subgroup without parent")
	}

	req, err := ParseRequirement(readTestExample(t, "requirement.toml"))
	if err != nil {
		t.Fatalf("ParseRequirement: %v", err)
	}
	reqOut := FormatRequirementTOML(req)
	req2, err := ParseRequirement(reqOut)
	if err != nil {
		t.Fatalf("ParseRequirement round-trip: %v", err)
	}
	v1, _ := req.Content.Version()
	v2, _ := req2.Content.Version()
	if v1 != v2 {
		t.Errorf("version mismatch after round-trip: %s vs %s", v1, v2)
	}
}

// Checks:
// - beff216a-ce66-4dfe-904c-93f233c548c4:ec9780365f64f8e00c3fb7b27a8d24262f1056b44205f55bdfe8f92ce0aeccbf
// - 7d0685c7-f306-4c74-a09d-42f0fdf27559:6078dd3e0b4d2b4ccc8326e2323247f9b02fd9e2e32a6492f1524480c48e673b
// - 4592e918-d8bc-4a8d-a00e-781bb5715d42:5882765791af3a58cc074d2b010b3a2046e8cd92d9df9041ca98dffc7db80f01
// - b246bfe4-0c4e-469c-ab4c-6fce290620bd:64986b4b80d3048cbc8c6adec5185cbd6190598a16b0dc1ac9dfd9ec07dffef1
// - ce286fb2-517d-49ff-83a1-2cad8303bfef:788cae600af4c0047ce061c64f892077c153e16b85dd6a5339dd00d31bc74dfa
// - 51a04b27-6a15-4cfd-bb28-f1446a3d3b1a:0e7aa9b05b4dd0de64d363577472827e03ebca509043de118783ec9fc72cfd8e
// - 8524ac38-5cf6-4b92-8a54-abdf1c0144ec:4cd3ad276405cbd02fd74a6fe6a0caefb458adbe64508dbd8f0c722932e5e729
// - 24941be0-e6f9-4ce9-bea5-2c16a9e66efb:6bcd7cd7b6a5d14e8b13be7e295bf7751ee5b90c38611e06dcc28abfb5cb7f15
// - 5b21734a-4f9c-4875-9632-4f298d3d8178:cd12289e64e77f79443b3beda75c1154a8aaa58060bbeb4af8a7350e959381ed
func TestNormalizationUUIDAndHelpers(t *testing.T) {
	// NFD "e\u0301" -> NFC "\u00e9", CRLF/CR -> LF, strip Unicode White_Space
	n, err := NormalizeString(" \u00a0cafe\u0301\r\nline2\rline3\t ")
	if err != nil {
		t.Fatalf("NormalizeString: %v", err)
	}
	if n != "caf\u00e9\nline2\nline3" {
		t.Errorf("unexpected normalized string: %q", n)
	}
	if IsNormalizedString("cafe\u0301") {
		t.Error("NFD string should not be considered normalized")
	}
	if _, err := NormalizeString("bad\x00char"); err == nil {
		t.Error("expected error for NUL control character")
	}

	u, err := NewUUIDv4()
	if err != nil || !IsValidUUID(u) {
		t.Fatalf("NewUUIDv4 failed: %q %v", u, err)
	}

	attName, err := DeriveAttachmentName("Main View (v2).png")
	if err != nil || attName != "main-view-v2" {
		t.Errorf("DeriveAttachmentName got %q err=%v, want main-view-v2", attName, err)
	}
	mt, err := MediaTypeFromFilename("foo.SVG")
	if err != nil || mt != "image/svg+xml" {
		t.Errorf("MediaTypeFromFilename got %q err=%v", mt, err)
	}
	if _, err := MediaTypeFromFilename("foo.unknown"); err == nil {
		t.Error("expected error for unknown extension")
	}

	if err := CheckGitattributes([]byte("* -text\n")); err != nil {
		t.Errorf("valid .gitattributes rejected: %v", err)
	}
	if err := CheckGitattributes([]byte("*.toml text\n* -text\n")); err == nil {
		t.Error("expected error when *.toml sets text")
	}
	if err := CheckGitattributes([]byte("*.md text\n* -text\n")); err != nil {
		t.Errorf("non-shall path in .gitattributes should be allowed: %v", err)
	}

	idxBytes := FormatIndex([]IndexEntry{
		{ID: u, Head: strings.Repeat("a", 64)},
	})
	idx, err := ParseIndex(idxBytes)
	if err != nil || len(idx) != 1 || idx[0].ID != u {
		t.Fatalf("ParseIndex round-trip failed: %v %+v", err, idx)
	}
}
