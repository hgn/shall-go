package repo

import (
	"testing"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

func modifyTestReq(t *testing.T, dir, id, newText, msg string, ts time.Time) string {
	t.Helper()
	tx, findings, err := BeginWrite(dir)
	if err != nil {
		t.Fatalf("BeginWrite: %v (%v)", err, findings)
	}
	defer tx.Close()
	tx.Date = ts
	lr := tx.Repo.Reqs[id]
	oldVer := lr.Version
	oldContent := lr.Req.Content.Clone()
	updated := lr.Req.Clone()
	updated.Content.Text = newText
	newVer, err := updated.Content.Version()
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	e := core.LogEntry{
		Prev:    []string{lr.HeadID},
		Version: newVer,
		Date:    ts,
		Author:  tx.Author,
		Message: msg,
	}
	e.ID, err = e.ComputeID()
	if err != nil {
		t.Fatalf("ComputeID: %v", err)
	}
	newLog := append(append([]core.LogEntry(nil), lr.Log...), e)
	if err := tx.WriteRequirementFiles(updated, newLog, &oldContent, oldVer); err != nil {
		t.Fatalf("WriteRequirementFiles: %v", err)
	}
	c, _, _, err := tx.Commit(msg)
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	return c
}

func TestMergeProperties(t *testing.T) {
	t.Parallel()
	dir := newTestShallRepo(t)
	_, common, err := gitx.FindRepoRoot(dir)
	if err != nil {
		t.Fatalf("FindRepoRoot: %v", err)
	}
	origBranch, err := gitx.CurrentBranch(dir)
	if err != nil {
		t.Fatalf("CurrentBranch: %v", err)
	}

	ts := time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)
	idShared := "ghjkmnpqrstvwxyz"
	idSideA := "hhhhhhhhhhhhhhhh"
	idSideB := "jjjjjjjjjjjjjjjj"
	addTestReq(t, dir, idShared, "Base shared text", ts)

	// Branch sideB
	if _, err := gitx.Run(dir, nil, "checkout", "-b", "sideB"); err != nil {
		t.Fatalf("checkout -b sideB: %v", err)
	}
	addTestReq(t, dir, idSideB, "Only on B", ts.Add(time.Minute))
	cB := modifyTestReq(t, dir, idShared, "Side B text", "edit B", ts.Add(2*time.Minute))

	// Back to origBranch (sideA)
	if _, err := gitx.Run(dir, nil, "checkout", origBranch); err != nil {
		t.Fatalf("checkout orig: %v", err)
	}
	addTestReq(t, dir, idSideA, "Only on A", ts.Add(3*time.Minute))
	cA := modifyTestReq(t, dir, idShared, "Side A text", "edit A", ts.Add(4*time.Minute))

	// Property 1: Merging a state with itself changes nothing (UpToDate, 0 conflicts)
	selfPlan, err := PlanMerge(dir, common, cA, cA)
	if err != nil {
		t.Fatalf("PlanMerge(self): %v", err)
	}
	if !selfPlan.UpToDate || selfPlan.HasConflicts() {
		t.Errorf("PlanMerge(self) must be UpToDate with 0 conflicts, got UpToDate=%v conflicts=%d", selfPlan.UpToDate, len(selfPlan.Conflicts))
	}

	// Property 2: Swapping mine and theirs yields mirrored conflicts
	planAB, err := PlanMerge(dir, common, cA, cB)
	if err != nil {
		t.Fatalf("PlanMerge(A, B): %v", err)
	}
	planBA, err := PlanMerge(dir, common, cB, cA)
	if err != nil {
		t.Fatalf("PlanMerge(B, A): %v", err)
	}
	if len(planAB.Conflicts) != 1 || len(planBA.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict in both directions, got %d and %d", len(planAB.Conflicts), len(planBA.Conflicts))
	}
	if planAB.Conflicts[0].ID != planBA.Conflicts[0].ID {
		t.Errorf("conflict ID mismatch: %s vs %s", planAB.Conflicts[0].ID, planBA.Conflicts[0].ID)
	}
	if planAB.Conflicts[0].Mine.Req.Content.Text != planBA.Conflicts[0].Theirs.Req.Content.Text ||
		planAB.Conflicts[0].Theirs.Req.Content.Text != planBA.Conflicts[0].Mine.Req.Content.Text {
		t.Errorf("swapping mine and theirs did not mirror conflict sides")
	}

	// Property 3: No log entry of either side is lost after ExecuteMerge
	dec := map[string]ConflictDecision{
		idShared: {
			ID:      idShared,
			Req:     planAB.Conflicts[0].Mine.Req.Clone(),
			Message: "resolve conflict",
		},
	}
	_, after, _, err := ExecuteMerge(dir, common, planAB, MergeOptions{
		Decisions: dec,
		CommitMsg: "merge sideB",
		Author:    "Test <t@example.org>",
		Now:       ts.Add(5 * time.Minute),
	})
	if err != nil {
		t.Fatalf("ExecuteMerge: %v", err)
	}
	afterEntries := map[string]bool{}
	for _, e := range after.Reqs[idShared].Log {
		afterEntries[e.ID] = true
	}
	for _, e := range planAB.OursRepo.Reqs[idShared].Log {
		if !afterEntries[e.ID] {
			t.Errorf("lost ours log entry %s after merge", e.ID)
		}
	}
	for _, e := range planAB.TheirsRepo.Reqs[idShared].Log {
		if !afterEntries[e.ID] {
			t.Errorf("lost theirs log entry %s after merge", e.ID)
		}
	}
	if _, ok := after.Reqs[idSideA]; !ok {
		t.Errorf("missing sideA requirement after merge")
	}
	if _, ok := after.Reqs[idSideB]; !ok {
		t.Errorf("missing sideB requirement after merge")
	}
}
