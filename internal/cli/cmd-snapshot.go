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
// Ref: qjsjjnwnnxxqnnpp:e4de8fe3ae7408f6fb9940299dc8153e581f1debe68e711e46935ba87395ce10, zgjjqqnxypkxtgzn:47c2af61a88c845c1f939217b5e4b3f9ad15e78e94f88335dc66f584c96ec0ea, tzqmkknhjkzhrkhv:b9b857b952596fed22b66a8dd56528363741b529d77287fb29cdebd276635f13, jxprjzwwwxqtmgnn:f07cf52ad75f8609a301d5cb1e51795c6c0acdcc76c308a093a4e6fa914e369a, ntmjpprzwsgtwhhp:63a319fa2dc2b0864999e634822f91178ba157464ca615c0c55f58cb19b819be, trvxjpmywzkytzkq:0e331e7f2f70b7dc9d7b2a62c23805a22a6d3fc12d9985762bea98d777da5988, tyhxmwspwzwyjzmm:12710bcc2015096c506056f85ce8c0360060d0d473d74a67083df58935da9cae, pgkzkqvnqznyvvxk:79c55761841ca6215825632440e34cccca3d4740ccd1dba5fb6b8a059a866bf0, nxqjgqmksrkszwhp:f5dfb6e19b59af2cc659ef3e706dc268ee16f469af3e6baf8f6f54f8b527390d, kjqksvhxqrjkrqqj:c52842b9a52a506c35f54eefa1bf99225338ead0caf2f749f6baacdf6573713a, tzwqgvkngjpkyhvk:ae248a2b9f95c7146343032c886ff83eec70415f5560afcb18028812c4ac0096, wtgqkqgwmrwthhyw:302b84473a0641df787c21182e0858fb6eb2cf06a02b612094f3709ee9f9a6c6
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

	// tzqmkknhjkzhrkhv:b9b857b952596fed22b66a8dd56528363741b529d77287fb29cdebd276635f13: fail if snapshot with this name exists
	for _, s := range tx.Repo.Snapshots {
		if s.Meta.Name == name {
			return 2, fmt.Errorf("snapshot %q already exists", name)
		}
	}

	// Build refs.txt for all requirements including rejected/retired (qgrnypkpytkjnknk:b8fea9607e97b7c7316c77bd2f6dd875504dd23fa23edec47a0edfc6f3d89da8)
	var refs []core.SnapshotRef
	for id, lr := range tx.Repo.Reqs {
		refs = append(refs, core.SnapshotRef{
			ID:      id,
			Version: lr.Version,
			Head:    lr.HeadID,
		})
	}
	refsBytes := core.FormatSnapshotRefs(refs)

	// Unchanged copy of shall.toml (wtgqkqgwmrwthhyw:302b84473a0641df787c21182e0858fb6eb2cf06a02b612094f3709ee9f9a6c6)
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
