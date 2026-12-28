package repo

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

func TestFindLinkCyclesTable(t *testing.T) {
	t.Parallel()
	mk := func(id string, targets ...string) *core.Requirement {
		links := make([]core.Link, 0, len(targets))
		for _, tgt := range targets {
			links = append(links, core.Link{Type: core.LinkRefines, Target: tgt})
		}
		return &core.Requirement{ID: id, Links: links}
	}

	cases := []struct {
		name       string
		reqs       map[string]*core.Requirement
		wantCycles int
	}{
		{
			name:       "dag-no-cycle",
			reqs:       map[string]*core.Requirement{"a": mk("a", "b"), "b": mk("b", "c"), "c": mk("c")},
			wantCycles: 0,
		},
		{
			name:       "self-loop",
			reqs:       map[string]*core.Requirement{"a": mk("a", "a")},
			wantCycles: 1,
		},
		{
			name:       "two-node-cycle",
			reqs:       map[string]*core.Requirement{"a": mk("a", "b"), "b": mk("b", "a")},
			wantCycles: 1,
		},
		{
			name: "three-node-cycle-plus-tail",
			reqs: map[string]*core.Requirement{
				"a": mk("a", "b"),
				"b": mk("b", "c"),
				"c": mk("c", "a"),
				"d": mk("d", "a"),
			},
			wantCycles: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := findLinkCycles(tc.reqs)
			if len(got) != tc.wantCycles {
				t.Errorf("findLinkCycles(%s) returned %d cycles (%v), want %d", tc.name, len(got), got, tc.wantCycles)
			}
		})
	}
}

func TestResolveSnapshotPrecedenceAndErrors(t *testing.T) {
	t.Parallel()
	ts1 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ts2 := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	s1 := &LoadedSnapshot{
		DirName: "2026-12-26-rel-1",
		Meta:    &core.SnapshotMeta{ID: "aaaa111111111111111111111111111111111111111111111111111111111111", Name: "rel-1", Date: ts1},
	}
	s2 := &LoadedSnapshot{
		DirName: "2026-12-27-rel-1",
		Meta:    &core.SnapshotMeta{ID: "aaaa222222222222222222222222222222222222222222222222222222222222", Name: "rel-1", Date: ts2},
	}
	s3 := &LoadedSnapshot{
		DirName: "2026-12-27-unique",
		Meta:    &core.SnapshotMeta{ID: "bbbb333333333333333333333333333333333333333333333333333333333333", Name: "unique", Date: ts2},
	}
	r := &Repository{Snapshots: []*LoadedSnapshot{s3, s2, s1}}

	cases := []struct {
		name    string
		ref     string
		wantID  string
		wantErr bool
	}{
		{"exact-unique-name", "unique", s3.Meta.ID, false},
		{"ambiguous-name", "rel-1", "", true},
		{"dir-name", "2026-12-26-rel-1", s1.Meta.ID, false},
		{"unique-id-prefix", "bbbb", s3.Meta.ID, false},
		{"ambiguous-id-prefix", "aaaa", "", true},
		{"disambiguated-id-prefix", "aaaa2", s2.Meta.ID, false},
		{"too-short-id", "bbb", "", true},
		{"not-found", "missing", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := r.ResolveSnapshot(tc.ref)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ResolveSnapshot(%q) err=%v wantErr=%v", tc.ref, err, tc.wantErr)
			}
			if !tc.wantErr && got.Meta.ID != tc.wantID {
				t.Errorf("ResolveSnapshot(%q) = %s, want %s", tc.ref, got.Meta.ID, tc.wantID)
			}
		})
	}
}

func newTestShallRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := gitx.Run(dir, nil, "init"); err != nil {
		t.Fatalf("git init: %v", err)
	}
	if _, err := gitx.Run(dir, nil, "config", "user.name", "Test"); err != nil {
		t.Fatalf("git config user.name: %v", err)
	}
	if _, err := gitx.Run(dir, nil, "config", "user.email", "test@example.org"); err != nil {
		t.Fatalf("git config user.email: %v", err)
	}
	cfgBytes, err := core.FormatConfig(core.DefaultConfig())
	if err != nil {
		t.Fatalf("FormatConfig: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shall.toml"), cfgBytes, 0644); err != nil {
		t.Fatalf("write shall.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shall.index"), []byte{}, 0644); err != nil {
		t.Fatalf("write shall.index: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* -text\n"), 0644); err != nil {
		t.Fatalf("write .gitattributes: %v", err)
	}
	ts := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	if _, err := gitx.StageAndCommit(dir, "init", ts); err != nil {
		t.Fatalf("init commit: %v", err)
	}
	return dir
}

func addTestReq(t *testing.T, dir, id, text string, ts time.Time) {
	t.Helper()
	tx, findings, err := BeginWrite(dir)
	if err != nil {
		t.Fatalf("BeginWrite: %v (%v)", err, findings)
	}
	defer tx.Close()
	tx.Date = ts
	req := &core.Requirement{
		ID:      id,
		Status:  core.StatusDraft,
		Content: core.Content{Text: text},
	}
	ver, err := req.Content.Version()
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	e := core.LogEntry{
		Prev:    []string{},
		Version: ver,
		Date:    ts,
		Author:  tx.Author,
		Message: "add " + id,
		Set: map[string]any{
			"status":    core.StatusDraft,
			"group":     []string{},
			"labels":    []string{},
			"rationale": "",
		},
	}
	e.ID, err = e.ComputeID()
	if err != nil {
		t.Fatalf("ComputeID: %v", err)
	}
	if err := tx.WriteRequirementFiles(req, []core.LogEntry{e}, nil, ""); err != nil {
		t.Fatalf("WriteRequirementFiles: %v", err)
	}
	if _, _, _, err := tx.Commit("add " + id); err != nil {
		t.Fatalf("Commit: %v", err)
	}
}

func TestAnalyzeHistoryDirect(t *testing.T) {
	t.Parallel()
	dir := newTestShallRepo(t)
	ts := time.Date(2026, 12, 27, 12, 1, 0, 0, time.UTC)
	id := "ghjkmnpqrstvwxyz"
	addTestReq(t, dir, id, "First requirement", ts)

	r, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	res, err := r.CheckHistory()
	if err != nil {
		t.Fatalf("CheckHistory: %v", err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("expected 0 history errors, got %+v", res.Errors)
	}
}
