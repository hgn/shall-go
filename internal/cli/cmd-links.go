package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdLink implements `shall link <id|anchor> <type> <id> -m <message> [--json]`.
// Ref: 22c5ded6, 2175f6bb, f89149c5, 58a76c1b, 74d7dc20, b194225a
func (a *App) cmdLink(args []string) (int, error) {
	return a.runLinkUnlink(args, true)
}

// cmdUnlink implements `shall unlink <id|anchor> <type> <id> -m <message> [--json]`.
// Ref: 81630772, 19b3f9ff, 2258d32d
func (a *App) cmdUnlink(args []string) (int, error) {
	return a.runLinkUnlink(args, false)
}

func (a *App) runLinkUnlink(args []string, isAdd bool) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	cmdName := "link"
	if !isAdd {
		cmdName = "unlink"
	}
	if len(p.Args) != 3 {
		return 2, fmt.Errorf("usage: shall %s <id|anchor> <type> <target-id> -m <message>", cmdName)
	}
	if !p.HasFlag("m") {
		return 2, fmt.Errorf("%s requires -m", cmdName)
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("-m message must not be empty")
	}

	linkType := p.Args[1]
	if !core.IsValidLinkType(linkType) {
		return 2, fmt.Errorf("invalid link type %q (must be refines, depends-on, or replaces)", linkType)
	}

	// 2175f6bb: target must be an ID, an anchor is refused
	if strings.Contains(p.Args[2], ":") {
		return 2, errors.New("link target must be an ID, not an anchor")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	lr, err := resolveWritableTarget(tx.Repo, p.Args[0])
	if err != nil {
		return 2, err
	}

	targetID, err := tx.Repo.ResolveID(p.Args[2], true)
	if err != nil {
		return 2, err
	}

	link := core.Link{Type: linkType, Target: targetID}
	updated := lr.Req.Clone()

	existsIdx := -1
	for i, l := range updated.Links {
		if l == link {
			existsIdx = i
			break
		}
	}

	if isAdd {
		if existsIdx >= 0 {
			// 58a76c1b: adding an existing link is no change
			sn := gitx.SyncNeeded(tx.Repo.Root)
			if p.Bools["json"] {
				return 0, WriteJSON(a.Stdout, mutateOutput{
					Commit:     nil,
					Changed:    []changedItem{},
					SyncNeeded: sn,
				})
			}
			fmt.Fprintln(a.Stdout, "No changes.")
			PrintSyncNeededText(a.Stdout, sn)
			return 0, nil
		}
		updated.Links = append(updated.Links, link)
		core.SortLinks(updated.Links)
	} else {
		if existsIdx < 0 {
			// 19b3f9ff: removing a non-existent link fails
			return 2, fmt.Errorf("link %s does not exist on %s", link, lr.ID)
		}
		updated.Links = append(updated.Links[:existsIdx], updated.Links[existsIdx+1:]...)
	}

	entry := core.LogEntry{
		Prev:    []string{lr.HeadID},
		Version: lr.Version,
		Date:    tx.Date,
		Author:  tx.Author,
		Agent:   tx.Agent,
		Message: msg,
	}
	if isAdd {
		entry.LinkAdd = []string{link.String()}
	} else {
		entry.LinkRemove = []string{link.String()}
	}
	eid, err := entry.ComputeID()
	if err != nil {
		return 2, err
	}
	entry.ID = eid

	newLog := append(append([]core.LogEntry(nil), lr.Log...), entry)
	if err := tx.WriteRequirementFiles(updated, newLog, nil, ""); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	notices := repo.FilterLinkNotices(after, map[string]bool{updated.ID: true})
	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		fromVer := lr.Version
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit: &commit,
			Changed: []changedItem{
				{ID: updated.ID, From: &fromVer, To: lr.Version, Status: updated.Status},
			},
			Notices:    notices,
			SyncNeeded: sn,
		})
	}
	fmt.Fprintf(a.Stdout, "%s:%s\n", Shorten(updated.ID, 8), Shorten(lr.Version, 4))
	PrintFindingsText(a.Stdout, nil, notices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}
