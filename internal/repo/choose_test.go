package repo

import (
	"testing"

	"github.com/hgn/shall-go/internal/core"
)

// Checks:
// - trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71
func TestChooseSideByLogs(t *testing.T) {
	t.Parallel()
	req := func(entries ...string) *LoadedReq {
		lr := &LoadedReq{HeadID: entries[len(entries)-1]}
		for _, id := range entries {
			lr.Log = append(lr.Log, core.LogEntry{ID: id})
		}
		return lr
	}
	cases := []struct {
		name                 string
		ours, theirs         *LoadedReq
		common               []string
		wantTheirs, conflict bool
	}{
		{"theirs went on", req("a"), req("a", "b"), []string{"a"}, true, false},
		{"ours went on", req("a", "b"), req("a"), []string{"a"}, false, false},
		// theirs has what one of several ancestors lacks, ours has all of it
		{"theirs has all of ours", req("a", "b"), req("a", "b", "c"), []string{"a"}, true, false},
		{"both went on", req("a", "b"), req("a", "c"), []string{"a"}, false, true},
		// shall recover takes entries back, which is a change of that side
		{"ours recovered", req("a"), req("a", "b"), []string{"a", "b"}, false, false},
		{"theirs recovered", req("a", "b"), req("a"), []string{"a", "b"}, true, false},
		{"ours recovered, theirs went on", req("a"), req("a", "b", "c"), []string{"a", "b"}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			common := map[string]bool{}
			for _, id := range tc.common {
				common[id] = true
			}
			if got := changedOnSide(tc.ours, tc.theirs, common) && changedOnSide(tc.theirs, tc.ours, common); got != tc.conflict {
				t.Errorf("conflict: got %v", got)
			}
			if tc.conflict {
				return
			}
			if got := chooseSide(tc.ours, tc.theirs, common) == tc.theirs; got != tc.wantTheirs {
				t.Errorf("theirs chosen: got %v", got)
			}
		})
	}
}
