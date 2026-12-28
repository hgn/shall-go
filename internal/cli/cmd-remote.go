package cli

import (
	"errors"
	"fmt"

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
// Ref: wtystjpmywvkyqhk:e6a3257dfda792c35c4215123e6594b5ad7696590638757d67dcbe74ebf866c4, mrsgjtnjjnvjmgvg:c98af49e58550204c75763d3101508dc4fdd83d6ac2338f0b6af553396d5b04b, jswwpvgytvryghjj:d41a4a89f8539b617bdf120f77ed86e6e93443403bd2061784dde6d6cf468e55, qwwzjywwvthpmyjr:401a57c56478f467a53ac86f2804522b91a2529b1fdf9b1d8e8f5b9220002f28, rgvmtqrkjwgwnvhw:ba03cf890d6e08d6312cae99c0caadb542b372bb33c006713309907c59f4f157, rxskrhymsntnttzj:e30b160ea60f373b3697a90331fd4ca07b17ef84f09080f6ba6ae1db9a1b0bca, zpjywrjzpzrpwsvh:569806d0ba7a62ddf4017787b7a272c455c7933583d1595a47816fbf28569168, nqjvwvnjpxhqgrkq:6b3d86e402525075b4a039a82b801e60056f15621dc0797e84d1ca4bddabe250, jwhvzqrrpsyhghhh:8d8473e25774bf2be974ff51cdcb151db875f0fbbd36c71b202b7724301c7727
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
		return 2, fmt.Errorf("cannot fetch partner %q (%s): %w", name, normURL, fr.Err)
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
		return 2, tx.RollbackWithErr(err)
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

	// rgvmtqrkjwgwnvhw:ba03cf890d6e08d6312cae99c0caadb542b372bb33c006713309907c59f4f157: fail if any partner is missing (so we cannot determine whether a link needs it)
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
		return 2, tx.RollbackWithErr(err)
	}
	// Post-check will automatically verify no link-target error was introduced (rgvmtqrkjwgwnvhw:ba03cf890d6e08d6312cae99c0caadb542b372bb33c006713309907c59f4f157)!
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

	idx, rem, err := findPartnerConfigIndex(tx.Repo.Config.Remotes, name)
	if err != nil {
		return 2, err
	}
	newCommit, err := resolvePartnerUpdateCommit(tx.Repo, rem, targetRef, acceptRewritten)
	if err != nil {
		return 2, err
	}
	if newCommit == rem.Commit {
		return a.outputRemoteMutate(jsonMode, tx.Repo, nil, nil)
	}

	oldPartnerReqs := snapshotPartnerReqStates(tx.Repo.PartnerReqs)
	tx.Repo.Config.Remotes[idx].Commit = newCommit
	msg, err := normalizeOrDefaultMsg(rawMsg, fmt.Sprintf("remote update %s %s", name, Shorten(newCommit, 8)))
	if err != nil {
		return 2, err
	}

	if err := tx.WriteConfig(tx.Repo.Config); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}

	notices := computePartnerUpdateNotices(oldPartnerReqs, after)
	return a.outputRemoteMutate(jsonMode, after, &commit, notices)
}

func findPartnerConfigIndex(remotes []core.RemoteDecl, name string) (int, core.RemoteDecl, error) {
	for i, rem := range remotes {
		if rem.Name == name {
			return i, rem, nil
		}
	}
	return -1, core.RemoteDecl{}, fmt.Errorf("partner %q does not exist", name)
}

func resolvePartnerUpdateCommit(r *repo.Repository, rem core.RemoteDecl, targetRef string, acceptRewritten bool) (string, error) {
	fr := repo.FetchPartner(r.GitCommonDir, r.Root, rem.Name, rem.URL, rem.Commit)
	cacheDir := repo.PartnerCacheDir(r.GitCommonDir, repo.ResolvePartnerURL(r.Root, rem.URL))

	var newCommit string
	if targetRef == "" {
		if fr.Unreachable {
			return "", fmt.Errorf("cannot fetch partner %q: %w", rem.Name, fr.Err)
		}
		tip, err := repo.PartnerDefaultTip(cacheDir)
		if err != nil {
			return "", err
		}
		newCommit = tip
	} else {
		resolvedCommit, err := gitx.ResolveCommitID(cacheDir, targetRef)
		if err != nil {
			return "", fmt.Errorf("partner %q: %w", rem.Name, err)
		}
		newCommit = resolvedCommit
	}
	if newCommit == rem.Commit {
		return newCommit, nil
	}
	isBefore := gitx.IsAncestor(cacheDir, newCommit, rem.Commit)
	isAfter := gitx.IsAncestor(cacheDir, rem.Commit, newCommit)
	if !isBefore && !isAfter && !acceptRewritten {
		return "", fmt.Errorf("commit %s is neither ancestor nor descendant of recorded commit %s (use --accept-rewritten)", Shorten(newCommit, 8), Shorten(rem.Commit, 8))
	}
	return newCommit, nil
}

type partnerReqSnapshot struct{ ver, status string }

func snapshotPartnerReqStates(reqs map[string]*repo.LoadedReq) map[string]partnerReqSnapshot {
	out := make(map[string]partnerReqSnapshot, len(reqs))
	for id, pr := range reqs {
		if pr.Req != nil {
			out[id] = partnerReqSnapshot{ver: pr.Version, status: pr.Req.Status}
		}
	}
	return out
}

func normalizeOrDefaultMsg(rawMsg, defaultMsg string) (string, error) {
	if rawMsg == "" {
		return defaultMsg, nil
	}
	msg, err := core.NormalizeString(rawMsg)
	if err != nil || msg == "" {
		return "", errors.New("message must not be empty")
	}
	return msg, nil
}

func computePartnerUpdateNotices(oldPartnerReqs map[string]partnerReqSnapshot, after *repo.Repository) []repo.Finding {
	trigger := map[string]bool{}
	for id, pr := range after.PartnerReqs {
		if pr.Req == nil {
			continue
		}
		old, existed := oldPartnerReqs[id]
		if !existed {
			continue
		}
		if old.ver != pr.Version || becameEndedStatus(old.status, pr.Req.Status) {
			trigger[id] = true
		}
	}
	if aff := repo.ComputeAffectedNotice(after, trigger, nil); aff != nil {
		return []repo.Finding{*aff}
	}
	return nil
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
		if tip, err := repo.PartnerDefaultTip(cacheDir); err == nil && tip != "" {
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
		outln(w, line)
	}
}
