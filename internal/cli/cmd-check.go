package cli

import (
	"errors"
	"fmt"

	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

type checkOutput struct {
	Errors     []repo.Finding       `json:"errors"`
	Notices    []repo.Finding       `json:"notices,omitempty"`
	SyncNeeded *gitx.SyncNeededInfo `json:"sync-needed,omitempty"`
}

// cmdCheck implements `shall check [--history] [--json]`.
// Ref: zhpqvrjthhswttry:745281bdb697c0022b3ee83be4f9daef642b1b400c0137a7c8369625a1cbce25, kysrnyntxnzprpzk:36c5d12ec8d785d25a5abbc3fe70c76c2959a59f588fab2e686f569eb1a2e153, qnsgjgpwprjpkgss:f0df3f9b9153fc6092d0b551aeb40c9527459d1643c6815d289d3ca09973a672, xsyxyyvppgqvptzm:5523c381a542a2ec5b4abde2b7e1a032615b5faf6aab6ea034a9d0cf70c9063c
func (a *App) cmdCheck(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "history", IsBool: true},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("check takes no positional arguments")
	}

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	res := r.Check()
	if p.Bools["history"] {
		hRes, herr := r.CheckHistory()
		if herr != nil {
			return 2, herr
		}
		res.Errors = append(res.Errors, hRes.Errors...)
		res.Notices = append(res.Notices, hRes.Notices...)
	}

	sn := gitx.SyncNeeded(r.Root)
	exitCode := 0
	if len(res.Errors) > 0 {
		exitCode = 1
	}

	if p.Bools["json"] {
		out := checkOutput{
			Errors:     nonNilFindings(res.Errors),
			Notices:    res.Notices,
			SyncNeeded: sn,
		}
		if err := WriteJSON(a.Stdout, out); err != nil {
			return 2, err
		}
		return exitCode, nil
	}

	if len(res.Errors) == 0 && len(res.Notices) == 0 {
		fmt.Fprintln(a.Stdout, "OK.")
	} else {
		PrintFindingsText(a.Stdout, res.Errors, res.Notices)
	}
	PrintSyncNeededText(a.Stdout, sn)
	return exitCode, nil
}
