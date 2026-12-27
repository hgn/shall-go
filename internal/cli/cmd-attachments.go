package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdAttach implements `shall attach <id|anchor> <file> --description <text> [--content] [--name <name>] [--type <type>] -m <message> [--json]`.
// Ref: qmnrxykqtnvtnrkp:bae86cfc30f8c6b1fa12ed5bc6c59e07d3fe301444e7e1d1269258d224f33e25, pnsmywqxzqqsgsmq:7d33fbde8a74cf1a4e6bef865a26cf5df7c34359cbf358ac8876fe6ac4067796, wyjrpzvjnhqxszzk:788cae600af4c0047ce061c64f892077c153e16b85dd6a5339dd00d31bc74dfa, nhtgmvjqpthnwzxv:0e7aa9b05b4dd0de64d363577472827e03ebca509043de118783ec9fc72cfd8e, snktprrzprysqxsr:ec2c2dfdd78ec482ac5d8328c35577a6789902496533bf92f6ce00dd07b30e50, zxgkqqmzwpzwxvmg:55d4156aedc78ef6512da33c0fc1338d42cbd09018e1e95e8e20ad3862b4d418, ptphhmxnmpxjypzs:e1363e4edfc513e1b569091eed6fc05599bd6f1cdf14bc1d27d1a11cc598ba81
func (a *App) cmdAttach(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "description"},
		{Name: "content", IsBool: true},
		{Name: "name"},
		{Name: "type"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 2 {
		return 2, errors.New("usage: shall attach <id|anchor> <file> --description <text> [--content] [--name <n>] [--type <t>] -m <message>")
	}
	if !p.HasFlag("description") {
		return 2, errors.New("attach requires --description")
	}
	desc, err := core.NormalizeString(p.Flags["description"])
	if err != nil || desc == "" {
		return 2, errors.New("--description must not be empty")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("attach requires -m")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("-m message must not be empty")
	}

	fileArg := p.Args[1]
	var data []byte
	var attName, attType string

	if fileArg == "-" {
		// pnsmywqxzqqsgsmq:7d33fbde8a74cf1a4e6bef865a26cf5df7c34359cbf358ac8876fe6ac4067796: stdin requires --name and --type
		if p.StdinUsed {
			return 2, errors.New("standard input (-) can only be used once per command")
		}
		if !p.HasFlag("name") || !p.HasFlag("type") {
			return 2, errors.New("attaching from standard input (-) requires --name and --type")
		}
		data, err = io.ReadAll(a.Stdin)
		if err != nil {
			return 2, fmt.Errorf("reading standard input: %w", err)
		}
		attName = p.Flags["name"]
		attType = p.Flags["type"]
	} else {
		path := fileArg
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.WorkDir, path)
		}
		data, err = os.ReadFile(path)
		if err != nil {
			return 2, fmt.Errorf("read file %s: %w", fileArg, err)
		}
		if p.HasFlag("name") {
			attName = p.Flags["name"]
		} else {
			attName, err = core.DeriveAttachmentName(fileArg)
			if err != nil {
				return 2, err
			}
		}
		if p.HasFlag("type") {
			attType = p.Flags["type"]
		} else {
			attType, err = core.MediaTypeFromFilename(fileArg)
			if err != nil {
				return 2, err
			}
		}
	}

	if !core.IsValidName(attName) {
		return 2, fmt.Errorf("invalid attachment name %q", attName)
	}
	if !core.IsValidMediaType(attType) {
		return 2, fmt.Errorf("invalid attachment media type %q", attType)
	}

	hash := core.SHA256Bytes(data)
	newAtt := core.Attachment{
		Name:        attName,
		Type:        attType,
		Hash:        hash,
		Description: desc,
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

	oldVer := lr.Version
	oldContent := lr.Req.Content.Clone()
	updated := lr.Req.Clone()
	isBinding := p.Bools["content"]

	// Check conflict across binding vs illustration (snktprrzprysqxsr:ec2c2dfdd78ec482ac5d8328c35577a6789902496533bf92f6ce00dd07b30e50)
	if isBinding {
		for _, a := range updated.Attachments {
			if a.Name == attName {
				return 2, fmt.Errorf("attachment %q already exists as an illustration; detach it first", attName)
			}
		}
		replaced := false
		for i, att := range updated.Content.Attachments {
			if att.Name == attName {
				if att == newAtt {
					return a.outputNoOpMutate(p.Bools["json"], tx.Repo.Root)
				}
				updated.Content.Attachments[i] = newAtt
				replaced = true
				break
			}
		}
		if !replaced {
			updated.Content.Attachments = append(updated.Content.Attachments, newAtt)
		}
		core.SortAttachments(updated.Content.Attachments)
	} else {
		for _, a := range updated.Content.Attachments {
			if a.Name == attName {
				return 2, fmt.Errorf("attachment %q already exists as a binding attachment; detach it first", attName)
			}
		}
		replaced := false
		for i, att := range updated.Attachments {
			if att.Name == attName {
				if att == newAtt {
					return a.outputNoOpMutate(p.Bools["json"], tx.Repo.Root)
				}
				updated.Attachments[i] = newAtt
				replaced = true
				break
			}
		}
		if !replaced {
			updated.Attachments = append(updated.Attachments, newAtt)
		}
		core.SortAttachments(updated.Attachments)
	}

	// Write attachment bytes to attachments/<hash>
	tx.MarkDirty()
	attDir := filepath.Join(tx.Repo.Root, "requirements", updated.ID, "attachments")
	if err := os.MkdirAll(attDir, 0755); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	attPath := filepath.Join(attDir, hash)
	if _, err := os.Stat(attPath); os.IsNotExist(err) {
		if err := os.WriteFile(attPath, data, 0644); err != nil {
			return 2, tx.RollbackWithErr(err)
		}
	}

	newVer, err := updated.Content.Version()
	if err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	contentChanged := newVer != oldVer

	var setMap map[string]any
	if !isBinding {
		setMap = map[string]any{
			"attachment": updated.Attachments,
		}
	}

	entry := core.LogEntry{
		Prev:    []string{lr.HeadID},
		Version: newVer,
		Date:    tx.Date,
		Author:  tx.Author,
		Agent:   tx.Agent,
		Message: msg,
		Set:     setMap,
	}
	eid, err := entry.ComputeID()
	if err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	entry.ID = eid

	newLog := append(append([]core.LogEntry(nil), lr.Log...), entry)
	var saveOld *core.Content
	var saveOldHash string
	if contentChanged {
		saveOld = &oldContent
		saveOldHash = oldVer
	}
	if err := tx.WriteRequirementFiles(updated, newLog, saveOld, saveOldHash); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	var notices []repo.Finding
	if contentChanged {
		if aff := repo.ComputeAffectedNotice(after, map[string]bool{updated.ID: true}, map[string]bool{updated.ID: true}); aff != nil {
			notices = append(notices, *aff)
		}
	}
	notices = append(notices, repo.FilterLinkNotices(after, map[string]bool{updated.ID: true})...)

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		fromVer := oldVer
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit: &commit,
			Changed: []changedItem{
				{ID: updated.ID, From: &fromVer, To: newVer, Status: updated.Status},
			},
			Notices:    notices,
			SyncNeeded: sn,
		})
	}
	fmt.Fprintf(a.Stdout, "%s:%s\n", Shorten(updated.ID, 8), Shorten(newVer, 4))
	PrintFindingsText(a.Stdout, nil, notices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// Helper for identical attach replacement (no-op)
func (a *App) outputNoOpMutate(jsonMode bool, repoRoot string) (int, error) {
	sn := gitx.SyncNeeded(repoRoot)
	if jsonMode {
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

// cmdDetach implements `shall detach <id|anchor> <name> -m <message> [--json]`.
// Ref: mpxtvmjggjnmtmmm:76d7be44c9032edaed00590111169b705bad2e83a419e4c59ea8167114289393, hsvkzszzktyjyqqm:19285eac8f7100bed83effba6cbbe226d552b379bfb630f6123e31f844a82dec, vtyytzrtwhxhsgym:8f8f03b5a13b6d355119ea59cdc914e339e7aa8fe85cac1633770ab1f32ed912, xvhnvvtpzvggpshs:6b1c08de121c0dfd3b88e08008f727ca191f933302c2c35d2631448c1088fd58, gppyzznxjxjpvgyy:85b36c6c38fc9fad994d5320473723fbf9da323ac1c84e43315ace2d442ceb4c
func (a *App) cmdDetach(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 2 {
		return 2, errors.New("usage: shall detach <id|anchor> <name> -m <message>")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("detach requires -m")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("-m message must not be empty")
	}
	attName := p.Args[1]

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	lr, err := resolveWritableTarget(tx.Repo, p.Args[0])
	if err != nil {
		return 2, err
	}

	oldVer := lr.Version
	oldContent := lr.Req.Content.Clone()
	updated := lr.Req.Clone()

	foundBinding := -1
	for i, att := range updated.Content.Attachments {
		if att.Name == attName {
			foundBinding = i
			break
		}
	}
	foundIllus := -1
	for i, att := range updated.Attachments {
		if att.Name == attName {
			foundIllus = i
			break
		}
	}
	if foundBinding < 0 && foundIllus < 0 {
		return 2, fmt.Errorf("attachment %q not found on requirement %s", attName, lr.ID)
	}

	var setMap map[string]any
	if foundBinding >= 0 {
		updated.Content.Attachments = append(updated.Content.Attachments[:foundBinding], updated.Content.Attachments[foundBinding+1:]...)
		if len(updated.Content.Attachments) == 0 {
			updated.Content.Attachments = nil
		}
	} else {
		updated.Attachments = append(updated.Attachments[:foundIllus], updated.Attachments[foundIllus+1:]...)
		if len(updated.Attachments) == 0 {
			updated.Attachments = nil
		}
		// vtyytzrtwhxhsgym:8f8f03b5a13b6d355119ea59cdc914e339e7aa8fe85cac1633770ab1f32ed912: record empty list in set when last illustration is removed
		newIllus := updated.Attachments
		if newIllus == nil {
			newIllus = []core.Attachment{}
		}
		setMap = map[string]any{
			"attachment": newIllus,
		}
	}

	newVer, err := updated.Content.Version()
	if err != nil {
		return 2, err
	}
	contentChanged := newVer != oldVer

	entry := core.LogEntry{
		Prev:    []string{lr.HeadID},
		Version: newVer,
		Date:    tx.Date,
		Author:  tx.Author,
		Agent:   tx.Agent,
		Message: msg,
		Set:     setMap,
	}
	eid, err := entry.ComputeID()
	if err != nil {
		return 2, err
	}
	entry.ID = eid

	newLog := append(append([]core.LogEntry(nil), lr.Log...), entry)
	var saveOld *core.Content
	var saveOldHash string
	if contentChanged {
		saveOld = &oldContent
		saveOldHash = oldVer
	}
	if err := tx.WriteRequirementFiles(updated, newLog, saveOld, saveOldHash); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	var notices []repo.Finding
	if contentChanged {
		if aff := repo.ComputeAffectedNotice(after, map[string]bool{updated.ID: true}, map[string]bool{updated.ID: true}); aff != nil {
			notices = append(notices, *aff)
		}
	}
	notices = append(notices, repo.FilterLinkNotices(after, map[string]bool{updated.ID: true})...)

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if p.Bools["json"] {
		fromVer := oldVer
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit: &commit,
			Changed: []changedItem{
				{ID: updated.ID, From: &fromVer, To: newVer, Status: updated.Status},
			},
			Notices:    notices,
			SyncNeeded: sn,
		})
	}
	fmt.Fprintf(a.Stdout, "%s:%s\n", Shorten(updated.ID, 8), Shorten(newVer, 4))
	PrintFindingsText(a.Stdout, nil, notices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}
