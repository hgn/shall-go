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
// Ref: f167b82a, 3e985e5a, 7590206c, d9edeeb6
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
