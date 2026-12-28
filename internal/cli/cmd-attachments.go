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
	p, desc, msg, err := parseAttachFlags(args, a.Stdin)
	if err != nil {
		return 2, err
	}
	data, newAtt, err := readAttachmentInput(a.WorkDir, a.Stdin, p, desc)
	if err != nil {
		return 2, err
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

	changed, err := upsertAttachment(updated, newAtt, isBinding)
	if err != nil {
		return 2, err
	}
	if !changed {
		return a.outputNoOpMutate(p.Bools["json"], tx.Repo.Root)
	}

	if err := writeAttachmentBlob(tx, updated.ID, newAtt.Hash, data); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	var setMap map[string]any
	if !isBinding {
		setMap = map[string]any{"attachment": updated.Attachments}
	}
	return a.commitAndOutputReqMutation(tx, reqMutation{
		lr:         lr,
		updated:    updated,
		oldVer:     oldVer,
		oldContent: oldContent,
		setMap:     setMap,
		msg:        msg,
		jsonMode:   p.Bools["json"],
	})
}

func parseAttachFlags(args []string, stdin io.Reader) (*ParsedArgs, string, string, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "description"},
		{Name: "content", IsBool: true},
		{Name: "name"},
		{Name: "type"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, stdin, false)
	if err != nil {
		return nil, "", "", err
	}
	if len(p.Args) != 2 {
		return nil, "", "", errors.New("usage: shall attach <id|anchor> <file> --description <text> [--content] [--name <n>] [--type <t>] -m <message>")
	}
	if !p.HasFlag("description") {
		return nil, "", "", errors.New("attach requires --description")
	}
	desc, err := core.NormalizeString(p.Flags["description"])
	if err != nil || desc == "" {
		return nil, "", "", errors.New("--description must not be empty")
	}
	if !p.HasFlag("m") {
		return nil, "", "", errors.New("attach requires -m")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return nil, "", "", errors.New("-m message must not be empty")
	}
	return p, desc, msg, nil
}

func readAttachmentInput(workDir string, stdin io.Reader, p *ParsedArgs, desc string) ([]byte, core.Attachment, error) {
	fileArg := p.Args[1]
	var data []byte
	var attName, attType string
	var err error

	if fileArg == "-" {
		if p.StdinUsed {
			return nil, core.Attachment{}, errors.New("standard input (-) can only be used once per command")
		}
		if !p.HasFlag("name") || !p.HasFlag("type") {
			return nil, core.Attachment{}, errors.New("attaching from standard input (-) requires --name and --type")
		}
		data, err = io.ReadAll(stdin)
		if err != nil {
			return nil, core.Attachment{}, fmt.Errorf("reading standard input: %w", err)
		}
		attName, attType = p.Flags["name"], p.Flags["type"]
	} else {
		path := fileArg
		if !filepath.IsAbs(path) {
			path = filepath.Join(workDir, path)
		}
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, core.Attachment{}, fmt.Errorf("read file %s: %w", fileArg, err)
		}
		attName, attType, err = resolveAttachmentNameAndType(fileArg, p)
		if err != nil {
			return nil, core.Attachment{}, err
		}
	}

	if !core.IsValidName(attName) {
		return nil, core.Attachment{}, fmt.Errorf("invalid attachment name %q", attName)
	}
	if !core.IsValidMediaType(attType) {
		return nil, core.Attachment{}, fmt.Errorf("invalid attachment media type %q", attType)
	}
	return data, core.Attachment{
		Name:        attName,
		Type:        attType,
		Hash:        core.SHA256Bytes(data),
		Description: desc,
	}, nil
}

func resolveAttachmentNameAndType(fileArg string, p *ParsedArgs) (string, string, error) {
	var err error
	attName := p.Flags["name"]
	if !p.HasFlag("name") {
		attName, err = core.DeriveAttachmentName(fileArg)
		if err != nil {
			return "", "", err
		}
	}
	attType := p.Flags["type"]
	if !p.HasFlag("type") {
		attType, err = core.MediaTypeFromFilename(fileArg)
		if err != nil {
			return "", "", err
		}
	}
	return attName, attType, nil
}

func upsertAttachment(req *core.Requirement, newAtt core.Attachment, isBinding bool) (bool, error) {
	targetList, otherList, otherKind := &req.Attachments, req.Content.Attachments, "a binding attachment"
	if isBinding {
		targetList, otherList, otherKind = &req.Content.Attachments, req.Attachments, "an illustration"
	}
	for _, a := range otherList {
		if a.Name == newAtt.Name {
			return false, fmt.Errorf("attachment %q already exists as %s; detach it first", newAtt.Name, otherKind)
		}
	}
	for i, att := range *targetList {
		if att.Name == newAtt.Name {
			if att == newAtt {
				return false, nil
			}
			(*targetList)[i] = newAtt
			core.SortAttachments(*targetList)
			return true, nil
		}
	}
	*targetList = append(*targetList, newAtt)
	core.SortAttachments(*targetList)
	return true, nil
}

func writeAttachmentBlob(tx *repo.WriteTx, reqID, hash string, data []byte) error {
	if err := tx.MarkDirty(); err != nil {
		return err
	}
	attDir := filepath.Join(tx.Repo.Root, "requirements", reqID, "attachments")
	if err := os.MkdirAll(attDir, 0755); err != nil {
		return err
	}
	attPath := filepath.Join(attDir, hash)
	if _, err := os.Stat(attPath); os.IsNotExist(err) {
		return os.WriteFile(attPath, data, 0644)
	}
	return nil
}

type reqMutation struct {
	lr         *repo.LoadedReq
	updated    *core.Requirement
	oldVer     string
	oldContent core.Content
	setMap     map[string]any
	msg        string
	jsonMode   bool
}

func (a *App) commitAndOutputReqMutation(tx *repo.WriteTx, m reqMutation) (int, error) {
	newVer, err := m.updated.Content.Version()
	if err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	contentChanged := newVer != m.oldVer
	entry := core.LogEntry{
		Prev:    []string{m.lr.HeadID},
		Version: newVer,
		Date:    tx.Date,
		Author:  tx.Author,
		Agent:   tx.Agent,
		Message: m.msg,
		Set:     m.setMap,
	}
	eid, err := entry.ComputeID()
	if err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	entry.ID = eid

	newLog := append(append([]core.LogEntry(nil), m.lr.Log...), entry)
	var saveOld *core.Content
	var saveOldHash string
	if contentChanged {
		saveOld = &m.oldContent
		saveOldHash = m.oldVer
	}
	if err := tx.WriteRequirementFiles(m.updated, newLog, saveOld, saveOldHash); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	commit, after, chk, err := tx.Commit(m.msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	var notices []repo.Finding
	if contentChanged {
		if aff := repo.ComputeAffectedNotice(after, map[string]bool{m.updated.ID: true}, map[string]bool{m.updated.ID: true}); aff != nil {
			notices = append(notices, *aff)
		}
	}
	notices = append(notices, repo.FilterLinkNotices(after, map[string]bool{m.updated.ID: true})...)

	sn := gitx.SyncNeeded(tx.Repo.Root)
	if m.jsonMode {
		fromVer := m.oldVer
		return 0, WriteJSON(a.Stdout, mutateOutput{
			Commit:     &commit,
			Changed:    []changedItem{{ID: core.FormatReqID(m.updated.ID), From: &fromVer, To: newVer, Status: m.updated.Status}},
			Notices:    notices,
			SyncNeeded: sn,
		})
	}
	outf(a.Stdout, "%s:%s\n", core.FormatShortReqID(m.updated.ID, 8), Shorten(newVer, 4))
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
	outln(a.Stdout, "No changes.")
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

	setMap, err := removeAttachmentByName(updated, attName)
	if err != nil {
		return 2, err
	}
	return a.commitAndOutputReqMutation(tx, reqMutation{
		lr:         lr,
		updated:    updated,
		oldVer:     oldVer,
		oldContent: oldContent,
		setMap:     setMap,
		msg:        msg,
		jsonMode:   p.Bools["json"],
	})
}

func removeAttachmentByName(req *core.Requirement, attName string) (map[string]any, error) {
	for i, att := range req.Content.Attachments {
		if att.Name == attName {
			req.Content.Attachments = append(req.Content.Attachments[:i], req.Content.Attachments[i+1:]...)
			if len(req.Content.Attachments) == 0 {
				req.Content.Attachments = nil
			}
			return nil, nil
		}
	}
	for i, att := range req.Attachments {
		if att.Name == attName {
			req.Attachments = append(req.Attachments[:i], req.Attachments[i+1:]...)
			if len(req.Attachments) == 0 {
				req.Attachments = nil
			}
			newIllus := req.Attachments
			if newIllus == nil {
				newIllus = []core.Attachment{}
			}
			return map[string]any{"attachment": newIllus}, nil
		}
	}
	return nil, fmt.Errorf("attachment %q not found on requirement %s", attName, core.FormatReqID(req.ID))
}
