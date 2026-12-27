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
// Ref: jjwnxyxphsyrgvkr:9f06ea766897dacad680445ff05ad31d7207dcb9ec64d8995d27632824926928, jhqnzpvvmtzvtjgh:0ac2dfe51623c136625e52d13d751daa2af7379acfd85f63a37ad7770dac380a, zrshmswnnvsmskzw:86e2f36de418c7c60410fc1174b733b03a07d3e74bce9cb412e09b71961fa6ee, nrtqpwhvvjqvzjhm:5b47e1ae7c1f191722c182cd3528e8cd02d593a0e792f013e59642aebc058b8a, qmxqxwjgswnzyvrz:e22c7f9c9de8e579f377e0d64ae2094f7d9da5558d5cc167c9d2764ad09b34c9, vhsmjjntrxnjkkvs:7573118e4007d525a273e1e9033c1366e81e54101dea8c9032d72059c5308387
func (a *App) cmdLink(args []string) (int, error) {
	return a.runLinkUnlink(args, true)
}

// cmdUnlink implements `shall unlink <id|anchor> <type> <id> -m <message> [--json]`.
// Ref: rhpkgqqjkphksmjj:fc163ae5f0d96a6f7a3e9dc4cd3aa9dd6d45260c11f09ea4cfccfc269dec1fb5, hsvkzszzktyjyqqm:19285eac8f7100bed83effba6cbbe226d552b379bfb630f6123e31f844a82dec, jjnrxkjxggnwwxyj:b236c0aba210159c6f69a49549d1244d7b3e93eac27d4b3739de1de3d1dc6586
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

	// jhqnzpvvmtzvtjgh:0ac2dfe51623c136625e52d13d751daa2af7379acfd85f63a37ad7770dac380a: target must be an ID, an anchor is refused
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
			// nrtqpwhvvjqvzjhm:5b47e1ae7c1f191722c182cd3528e8cd02d593a0e792f013e59642aebc058b8a: adding an existing link is no change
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
			// hsvkzszzktyjyqqm:19285eac8f7100bed83effba6cbbe226d552b379bfb630f6123e31f844a82dec: removing a non-existent link fails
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
