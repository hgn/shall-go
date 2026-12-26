package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdRemote implements:
//
//	shall remote [--json]
//	shall remote add <name> <url> [-m <message>] [--json]
//	shall remote remove <name> [-m <message>] [--json]
//	shall remote update <name> [<commit>] [--accept-rewritten] [-m <message>] [--json]
//
// Ref: cae9a264, 48902a52, 29cc6b0e, 7ccf2ecc, 80b4a783, 8d9381e4, f62ec82f, 572bcb52, 2c1bf788
func (a *App) cmdRemote(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "accept-rewritten", IsBool: true},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	jsonMode := p.Bools["json"]

	if len(p.Args) == 0 {
		if p.HasFlag("m") || p.Bools["accept-rewritten"] {
			return 2, errors.New("unexpected options when listing remotes")
		}
		r, err := repo.Open(a.WorkDir)
		if err != nil {
			return 2, err
		}
		remotes := buildRemotesJSON(r)
		if jsonMode {
			return 0, WriteJSON(a.Stdout, map[string]any{"remotes": remotes})
		}
		printRemotesText(a.Stdout, remotes)
		return 0, nil
	}

	action := p.Args[0]
	switch action {
	case "add":
		if len(p.Args) != 3 || p.Bools["accept-rewritten"] {
			return 2, errors.New("usage: shall remote add <name> <url> [-m <message>]")
		}
		return a.cmdRemoteAdd(p.Args[1], p.Args[2], p.Flags["m"], jsonMode)
	case "remove":
		if len(p.Args) != 2 || p.Bools["accept-rewritten"] {
			return 2, errors.New("usage: shall remote remove <name> [-m <message>]")
		}
		return a.cmdRemoteRemove(p.Args[1], p.Flags["m"], jsonMode)
	case "update":
		if len(p.Args) != 2 && len(p.Args) != 3 {
			return 2, errors.New("usage: shall remote update <name> [<commit>] [--accept-rewritten] [-m <message>]")
		}
		targetCommit := ""
		if len(p.Args) == 3 {
			targetCommit = p.Args[2]
		}
		return a.cmdRemoteUpdate(p.Args[1], targetCommit, p.Bools["accept-rewritten"], p.Flags["m"], jsonMode)
	default:
		return 2, fmt.Errorf("unknown remote action %q", action)
	}
}

func (a *App) cmdRemoteAdd(name, rawURL, rawMsg string, jsonMode bool) (int, error) {
	if !core.IsValidName(name) {
		return 2, fmt.Errorf("invalid partner name %q", name)
	}
	normURL, err := core.NormalizeString(rawURL)
	if err != nil || normURL == "" {
		return 2, errors.New("partner url must not be empty")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	if _, exists := tx.Repo.Config.FindRemote(name); exists {
		return 2, fmt.Errorf("partner %q already exists", name)
	}

	fr := repo.FetchPartner(tx.Repo.GitCommonDir, tx.Repo.Root, name, normURL, "")
	if fr.Unreachable || fr.Newest == "" {
		return 2, fmt.Errorf("cannot fetch partner %q (%s): %v", name, normURL, fr.Err)
	}

	tx.Repo.Config.Remotes = append(tx.Repo.Config.Remotes, core.RemoteDecl{
		Name:   name,
		URL:    normURL,
		Commit: fr.Newest,
	})

	msg := rawMsg
	if msg == "" {
		msg = fmt.Sprintf("remote add %s %s", name, normURL)
	} else {
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return 2, errors.New("message must not be empty")
		}
	}

	if err := tx.WriteConfig(tx.Repo.Config); err != nil {
		tx.Rollback()
		return 2, err
	}
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}
	// Fetch transitive partners of the new partner
	_ = repo.FetchAllPartners(after)
	return a.outputRemoteMutate(jsonMode, after, &commit, nil)
}

func (a *App) cmdRemoteRemove(name, rawMsg string, jsonMode bool) (int, error) {
	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	if _, exists := tx.Repo.Config.FindRemote(name); !exists {
		return 2, fmt.Errorf("partner %q does not exist", name)
	}

	// 80b4a783: fail if any partner is missing (so we cannot determine whether a link needs it)
	for _, p := range tx.Repo.Partners {
		if p.Missing {
			return 2, fmt.Errorf("cannot remove partner %q: partner %q is not fetched", name, p.Name)
		}
	}

	var kept []core.RemoteDecl
	for _, rem := range tx.Repo.Config.Remotes {
		if rem.Name != name {
			kept = append(kept, rem)
		}
	}
	tx.Repo.Config.Remotes = kept

	msg := rawMsg
	if msg == "" {
		msg = fmt.Sprintf("remote remove %s", name)
	} else {
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return 2, errors.New("message must not be empty")
		}
	}

	if err := tx.WriteConfig(tx.Repo.Config); err != nil {
		tx.Rollback()
		return 2, err
	}
	// Post-check will automatically verify no link-target error was introduced (80b4a783)!
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}
	return a.outputRemoteMutate(jsonMode, after, &commit, nil)
}

func (a *App) cmdRemoteUpdate(name, targetRef string, acceptRewritten bool, rawMsg string, jsonMode bool) (int, error) {
	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	idx := -1
	for i, rem := range tx.Repo.Config.Remotes {
		if rem.Name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return 2, fmt.Errorf("partner %q does not exist", name)
	}
	rem := tx.Repo.Config.Remotes[idx]

	// Fetch latest from partner
	fr := repo.FetchPartner(tx.Repo.GitCommonDir, tx.Repo.Root, rem.Name, rem.URL, rem.Commit)
	resolved := repo.ResolvePartnerURL(tx.Repo.Root, rem.URL)
	cacheDir := repo.PartnerCacheDir(tx.Repo.GitCommonDir, resolved)

	newCommit := ""
	if targetRef == "" {
		if fr.Unreachable {
			return 2, fmt.Errorf("cannot fetch partner %q: %v", name, fr.Err)
		}
		tip, err := repo.PartnerDefaultTip(cacheDir)
		if err != nil {
			return 2, err
		}
		newCommit = tip
	} else {
		// Resolve commit prefix in partner cache
		out, err := gitx.Run(cacheDir, nil, "rev-parse", "--verify", targetRef+"^{commit}")
		if err != nil {
			return 2, fmt.Errorf("commit %q not found in partner %q", targetRef, name)
		}
		newCommit = strings.TrimSpace(out)
	}

	if newCommit == rem.Commit {
		return a.outputRemoteMutate(jsonMode, tx.Repo, nil, nil)
	}

	// 7ccf2ecc: refuse commit neither before nor after recorded commit unless --accept-rewritten
	isBefore := gitx.IsAncestor(cacheDir, newCommit, rem.Commit)
	isAfter := gitx.IsAncestor(cacheDir, rem.Commit, newCommit)
	if !isBefore && !isAfter && !acceptRewritten {
		return 2, fmt.Errorf("commit %s is neither ancestor nor descendant of recorded commit %s (use --accept-rewritten)", Shorten(newCommit, 8), Shorten(rem.Commit, 8))
	}

	// Record old partner requirement versions/statuses to compute affected notice (2c1bf788)
	oldPartnerReqs := map[string]struct{ ver, status string }{}
	for id, pr := range tx.Repo.PartnerReqs {
		if pr.Req != nil {
			oldPartnerReqs[id] = struct{ ver, status string }{pr.Version, pr.Req.Status}
		}
	}

	tx.Repo.Config.Remotes[idx].Commit = newCommit
	msg := rawMsg
	if msg == "" {
		msg = fmt.Sprintf("remote update %s %s", name, Shorten(newCommit, 8))
	} else {
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return 2, errors.New("message must not be empty")
		}
	}

	if err := tx.WriteConfig(tx.Repo.Config); err != nil {
		tx.Rollback()
		return 2, err
	}
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	// Compute affected notice for local requirements depending on changed/ended partner requirements (2c1bf788)
	trigger := map[string]bool{}
	for id, pr := range after.PartnerReqs {
		if pr.Req == nil {
			continue
		}
		old, existed := oldPartnerReqs[id]
		if !existed {
			continue
		}
		becameEnded := (old.status != core.StatusRejected && old.status != core.StatusRetired) &&
			(pr.Req.Status == core.StatusRejected || pr.Req.Status == core.StatusRetired)
		if old.ver != pr.Version || becameEnded {
			trigger[id] = true
		}
	}
	var notices []repo.Finding
	if aff := repo.ComputeAffectedNotice(after, trigger, nil); aff != nil {
		notices = append(notices, *aff)
	}

	return a.outputRemoteMutate(jsonMode, after, &commit, notices)
}

func (a *App) outputRemoteMutate(jsonMode bool, r *repo.Repository, commit *string, notices []repo.Finding) (int, error) {
	remotes := buildRemotesJSON(r)
	sn := gitx.SyncNeeded(r.Root)
	if jsonMode {
		out := map[string]any{
			"remotes": remotes,
			"commit":  commit,
		}
		if len(notices) > 0 {
			out["notices"] = notices
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	printRemotesText(a.Stdout, remotes)
	PrintFindingsText(a.Stdout, nil, notices)
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

func buildRemotesJSON(r *repo.Repository) []map[string]any {
	out := []map[string]any{}
	if r.Config == nil {
		return out
	}
	for _, rem := range r.Config.Remotes {
		rm := map[string]any{
			"name":   rem.Name,
			"url":    rem.URL,
			"commit": rem.Commit,
		}
		resolved := repo.ResolvePartnerURL(r.Root, rem.URL)
		cacheDir := repo.PartnerCacheDir(r.GitCommonDir, resolved)
		if tip, err := repo.PartnerDefaultTip(cacheDir); err == nil && tip != "" && tip != rem.Commit {
			rm["newest"] = tip
		}
		out = append(out, rm)
	}
	return out
}

func printRemotesText(w interface{ Write([]byte) (int, error) }, remotes []map[string]any) {
	for _, rm := range remotes {
		line := fmt.Sprintf("%s  %s  %s", rm["name"], rm["url"], Shorten(rm["commit"].(string), 8))
		if newest, ok := rm["newest"].(string); ok && newest != "" {
			line += fmt.Sprintf("  (newest: %s)", Shorten(newest, 8))
		}
		fmt.Fprintln(w, line)
	}
}
