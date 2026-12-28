package core

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNormalizeStringTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"plain", "hello world", "hello world", false},
		{"crlf-to-lf", "a\r\nb\rc", "a\nb\nc", false},
		{"tab-allowed", "a\tb\nc", "a\tb\nc", false},
		{"nfc", "e\u0301", "\u00e9", false},
		{"nul-rejected", "a\x00b", "", true},
		{"bell-rejected", "a\x07b", "", true},
		{"del-rejected", "a\x7fb", "", true},
		{"c1-rejected", "a\u0085b", "", true},
		{"invalid-utf8", string([]byte{0xff, 0xfe}), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeString(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NormalizeString(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Errorf("NormalizeString(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestCanonicalJSONTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"sorted-keys", map[string]any{"b": 1, "a": 2}, `{"a":2,"b":1}`},
		{"nested", map[string]any{"z": []any{true, false, int64(7)}, "a": "hi"}, `{"a":"hi","z":[true,false,7]}`},
		{"empty-obj", map[string]any{}, `{}`},
		{"unicode", map[string]any{"k": "äöü"}, `{"k":"äöü"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := CanonicalJSON(tc.in)
			if err != nil {
				t.Fatalf("CanonicalJSON error: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestLogReplayAndValidation(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	req := &Requirement{
		ID:     "ghjkmnpqrstvwxyz",
		Status: StatusDraft,
		Group:  []string{"core"},
		Labels: []string{"llr"},
		Content: Content{
			Text: "First text",
		},
	}
	v1, err := req.Content.Version()
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	e1 := LogEntry{
		Prev:    []string{},
		Version: v1,
		Date:    ts,
		Author:  "Test <t@example.org>",
		Message: "create",
		Set: map[string]any{
			"status":    StatusDraft,
			"group":     []string{"core"},
			"labels":    []string{"llr"},
			"rationale": "",
		},
	}
	e1.ID, err = e1.ComputeID()
	if err != nil {
		t.Fatalf("ComputeID e1: %v", err)
	}

	req.Status = StatusActive
	req.Links = []Link{{Type: LinkRefines, Target: "zyxwvtsrqpnmkjhg"}}
	e2 := LogEntry{
		Prev:    []string{e1.ID},
		Version: v1,
		Date:    ts.Add(time.Minute),
		Author:  "Test <t@example.org>",
		Message: "activate and link",
		LinkAdd: []string{"refines zyxwvtsrqpnmkjhg"},
		Set:     map[string]any{"status": StatusActive},
	}
	e2.ID, err = e2.ComputeID()
	if err != nil {
		t.Fatalf("ComputeID e2: %v", err)
	}

	entries := []LogEntry{e1, e2}
	if err := ValidateLogStructure(entries); err != nil {
		t.Fatalf("ValidateLogStructure: %v", err)
	}
	states, err := ReplayAllEntries(entries)
	if err != nil {
		t.Fatalf("ReplayAllEntries: %v", err)
	}
	if err := StatesMatchRequirement(states[e2.ID], req, v1); err != nil {
		t.Fatalf("StatesMatchRequirement: %v", err)
	}

	// Format -> Parse round-trip and idempotence
	b1 := FormatLogTOML(entries)
	parsed, err := ParseLog(b1)
	if err != nil {
		t.Fatalf("ParseLog round-trip: %v", err)
	}
	b2 := FormatLogTOML(parsed)
	if !bytes.Equal(b1, b2) {
		t.Errorf("FormatLogTOML not idempotent:\n%s\nvs\n%s", b1, b2)
	}

	// Corrupt structure: two heads must fail
	e2b := e2
	e2b.Message = "branch"
	e2b.ID, err = e2b.ComputeID()
	if err != nil {
		t.Fatalf("e2b.ComputeID: %v", err)
	}
	if err := ValidateLogStructure([]LogEntry{e1, e2, e2b}); err == nil {
		t.Errorf("expected ValidateLogStructure to reject two heads")
	}
}

func FuzzParseRequirement(f *testing.F) {
	seed := &Requirement{
		ID:        "ghjkmnpqrstvwxyz",
		Status:    StatusActive,
		Group:     []string{"core", "sub"},
		Labels:    []string{"llr"},
		Rationale: "Because.",
		Content:   Content{Text: "Must hold."},
	}
	f.Add(FormatRequirementTOML(seed))
	f.Add([]byte("id = \"bad\"\n"))
	f.Add([]byte("[[broken\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		req, err := ParseRequirement(data)
		if err != nil {
			return
		}
		b1 := FormatRequirementTOML(req)
		req2, err := ParseRequirement(b1)
		if err != nil {
			t.Fatalf("re-parse formatted requirement failed: %v\n%s", err, b1)
		}
		b2 := FormatRequirementTOML(req2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatRequirementTOML not idempotent:\n%s\n---\n%s", b1, b2)
		}
	})
}

func FuzzParseConfig(f *testing.F) {
	b, err := FormatConfig(DefaultConfig())
	if err != nil {
		f.Fatalf("FormatConfig: %v", err)
	}
	f.Add(b)
	f.Add([]byte("spec-version = \"0.1\"\n"))
	f.Add([]byte("invalid = [\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		cfg, err := ParseConfig(data)
		if err != nil {
			return
		}
		b1, err := FormatConfig(cfg)
		if err != nil {
			t.Fatalf("FormatConfig failed on parsed config: %v", err)
		}
		cfg2, err := ParseConfig(b1)
		if err != nil {
			t.Fatalf("re-parse formatted config failed: %v\n%s", err, b1)
		}
		b2, err := FormatConfig(cfg2)
		if err != nil {
			t.Fatalf("second FormatConfig failed: %v", err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatConfig not idempotent:\n%s\n---\n%s", b1, b2)
		}
	})
}

func FuzzParseLog(f *testing.F) {
	ts := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	e := LogEntry{
		ID:      strings.Repeat("a", 64),
		Prev:    []string{},
		Version: strings.Repeat("b", 64),
		Date:    ts,
		Author:  "Test <t@example.org>",
		Message: "init",
		Set:     map[string]any{"status": StatusDraft},
	}
	f.Add(FormatLogTOML([]LogEntry{e}))
	f.Add([]byte("[[entry]]\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		entries, err := ParseLog(data)
		if err != nil {
			return
		}
		b1 := FormatLogTOML(entries)
		entries2, err := ParseLog(b1)
		if err != nil {
			t.Fatalf("re-parse formatted log failed: %v\n%s", err, b1)
		}
		b2 := FormatLogTOML(entries2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatLogTOML not idempotent:\n%s\n---\n%s", b1, b2)
		}
	})
}

func FuzzParseTerm(f *testing.F) {
	ts := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	tm := &Term{
		Term:        "MUST",
		Status:      TermStatusActive,
		Description: "Absolute requirement.",
		Entries: []TermLogEntry{{
			Date:        ts,
			Author:      "Test <t@example.org>",
			Message:     "init",
			Term:        "MUST",
			Status:      TermStatusActive,
			Description: "Absolute requirement.",
		}},
	}
	f.Add(FormatTermTOML(tm))
	f.Add([]byte("term = \"x\"\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := ParseTerm(data)
		if err != nil {
			return
		}
		b1 := FormatTermTOML(parsed)
		parsed2, err := ParseTerm(b1)
		if err != nil {
			t.Fatalf("re-parse formatted term failed: %v\n%s", err, b1)
		}
		b2 := FormatTermTOML(parsed2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatTermTOML not idempotent:\n%s\n---\n%s", b1, b2)
		}
	})
}

func FuzzParseIndex(f *testing.F) {
	f.Add(FormatIndex([]IndexEntry{{ID: "ghjkmnpqrstvwxyz", Head: strings.Repeat("a", 64)}}))
	f.Add([]byte(""))
	f.Add([]byte("bad line\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		entries, err := ParseIndex(data)
		if err != nil {
			return
		}
		b1 := FormatIndex(entries)
		entries2, err := ParseIndex(b1)
		if err != nil {
			t.Fatalf("re-parse formatted index failed: %v\n%s", err, b1)
		}
		if !reflect.DeepEqual(entries, entries2) {
			t.Fatalf("index round-trip mismatch: %+v vs %+v", entries, entries2)
		}
		b2 := FormatIndex(entries2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatIndex not idempotent")
		}
	})
}

func FuzzParseSnapshotMeta(f *testing.F) {
	meta := &SnapshotMeta{
		ID:     strings.Repeat("a", 64),
		Name:   "rel-1.0",
		Date:   time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
		Refs:   strings.Repeat("b", 64),
		Config: strings.Repeat("c", 64),
	}
	f.Add(FormatSnapshotMetaTOML(meta))
	f.Add([]byte("id = \"bad\"\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := ParseSnapshotMeta(data)
		if err != nil {
			return
		}
		b1 := FormatSnapshotMetaTOML(m)
		m2, err := ParseSnapshotMeta(b1)
		if err != nil {
			t.Fatalf("re-parse snapshot meta failed: %v\n%s", err, b1)
		}
		b2 := FormatSnapshotMetaTOML(m2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatSnapshotMetaTOML not idempotent")
		}
	})
}

func FuzzParseSnapshotRefs(f *testing.F) {
	f.Add(FormatSnapshotRefs([]SnapshotRef{{
		ID:      "ghjkmnpqrstvwxyz",
		Version: strings.Repeat("a", 64),
		Head:    strings.Repeat("b", 64),
	}}))
	f.Add([]byte(""))
	f.Add([]byte("bad\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		refs, err := ParseSnapshotRefs(data)
		if err != nil {
			return
		}
		b1 := FormatSnapshotRefs(refs)
		refs2, err := ParseSnapshotRefs(b1)
		if err != nil {
			t.Fatalf("re-parse snapshot refs failed: %v", err)
		}
		if !reflect.DeepEqual(refs, refs2) {
			t.Fatalf("snapshot refs round-trip mismatch")
		}
		b2 := FormatSnapshotRefs(refs2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("FormatSnapshotRefs not idempotent")
		}
	})
}
