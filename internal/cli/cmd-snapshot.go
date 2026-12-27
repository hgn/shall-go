package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdSnapshot implements `shall snapshot [new --name <name> [--description <text>] [-m <message>]] [--json]`.
// Ref: 729225c5, f022775d, af743351, 2d682fcc, 5a42668f, a8bd264e, ae1d4c96, 603f37b5, 5d720743, 32739b1d, afc70b35, ca07370c
func (a *App) cmdSnapshot(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "name"},
		{Name: "description"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	jsonMode := p.Bools["json"]

	if len(p.Args) == 0 {
		if p.HasFlag("name") || p.HasFlag("description") || p.HasFlag("m") {
			return 2, errors.New("unexpected options when listing snapshots")
		}
		r, err := repo.Open(a.WorkDir)
		if err != nil {
			return 2, err
		}
		if jsonMode {
			snaps := make([]map[string]any, 0, len(r.Snapshots))
			for _, s := range r.Snapshots {
				snaps = append(snaps, snapshotToJSON(s))
			}
			return 0, WriteJSON(a.Stdout, map[string]any{"snapshots": snaps})
		}
		for _, s := range r.Snapshots {
			desc := ""
			if s.Meta.Description != "" {
				desc = "  " + s.Meta.Description
			}
			fmt.Fprintf(a.Stdout, "%s  %s  %s  (%d)%s\n", s.DirName, s.Meta.Name, core.FormatTextDate(s.Meta.Date), len(s.Refs), desc)
		}
		return 0, nil
	}

	if len(p.Args) != 1 || p.Args[0] != "new" {
		return 2, errors.New("usage: shall snapshot [new --name <name> [--description <text>] [-m <message>]]")
	}
	if !p.HasFlag("name") {
		return 2, errors.New("snapshot new requires --name")
	}
	name := p.Flags["name"]
	if !core.IsValidSnapshotName(name) {
		return 2, fmt.Errorf("invalid snapshot name %q", name)
	}
	desc := ""
	if p.HasFlag("description") {
		var derr error
		desc, derr = core.NormalizeString(p.Flags["description"])
		if derr != nil || desc == "" {
			return 2, errors.New("--description must not be empty")
		}
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	// af743351: fail if snapshot with this name exists
	for _, s := range tx.Repo.Snapshots {
		if s.Meta.Name == name {
			return 2, fmt.Errorf("snapshot %q already exists", name)
		}
	}

	// Build refs.txt for all requirements including rejected/retired (7085e636)
	var refs []core.SnapshotRef
	for id, lr := range tx.Repo.Reqs {
		refs = append(refs, core.SnapshotRef{
			ID:      id,
			Version: lr.Version,
			Head:    lr.HeadID,
		})
	}
	refsBytes := core.FormatSnapshotRefs(refs)

	// Unchanged copy of shall.toml (ca07370c)
	cfgBytes, err := os.ReadFile(filepath.Join(tx.Repo.Root, "shall.toml"))
	if err != nil {
		return 2, err
	}

	meta := &core.SnapshotMeta{
		Name:        name,
		Description: desc,
		Date:        tx.Date,
		Author:      tx.Author,
		Agent:       tx.Agent,
		Refs:        core.SHA256Bytes(refsBytes),
		Config:      core.SHA256Bytes(cfgBytes),
	}
	sid, err := meta.ComputeID()
	if err != nil {
		return 2, err
	}
	meta.ID = sid

	dirName := meta.DirName()
	snapDir := filepath.Join(tx.Repo.Root, "snapshots", dirName)
	tx.MarkDirty()
	if err := os.MkdirAll(snapDir, 0755); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	if err := os.WriteFile(filepath.Join(snapDir, "meta.toml"), core.FormatSnapshotMetaTOML(meta), 0644); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	if err := os.WriteFile(filepath.Join(snapDir, "refs.txt"), refsBytes, 0644); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	if err := os.WriteFile(filepath.Join(snapDir, "shall.toml"), cfgBytes, 0644); err != nil {
		return 2, tx.RollbackWithErr(err)
	}

	msg := p.Flags["m"]
	if msg == "" {
		msg = fmt.Sprintf("snapshot new --name %s", name)
	} else {
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return 2, tx.RollbackWithErr(errors.New("message must not be empty"))
		}
	}

	commit, _, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	loadedSnap := &repo.LoadedSnapshot{
		DirName: dirName,
		Meta:    meta,
		Refs:    refs,
		Config:  tx.Repo.Config,
	}
	sn := gitx.SyncNeeded(tx.Repo.Root)
	if jsonMode {
		out := map[string]any{
			"commit":   commit,
			"snapshot": snapshotToJSON(loadedSnap),
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	fmt.Fprintf(a.Stdout, "%s  %s\n", dirName, name)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}
