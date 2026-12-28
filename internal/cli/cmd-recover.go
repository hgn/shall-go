package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdRecover implements `shall recover [--history] [--discard] [--dry-run] [-m <message>] [--json]`.
// Ref: jknjqqqhpvhvvnyw:9a39fa2c4d650626bc7c7f94bec9cb389ef60d238ed1ef9c89ad24a20b455134, jmkvnjmtqzryvjgn:a7b9d68387b8b1c85fcb56729d4e514f03da00ca9aad1d31bf91258b8b9e8f06, mhgrrxpwxnjtyxrq:97f4025a3d25ce8071353dc131cc814cbf70f2011677b6b5ba01bb62e145d619, ntsgqqyxtkxkvnym:011633fb0635010f17417ce289e2fa69df2cea724db43b7bc8879ecf3a341308, pmjxnyvskzqrpsry:d5323d023749b1e6f5303227729bad4074a5ada9420204bcdd6f4e82cceda547, sjjmtgywpptjnjth:c5d47fe3f253c585d7c219f555abc9b192b987dca1595f7ae090acc169ffa5d9, svsjwzjgjwwgmjss:a23481a9b1168feb83cf4093ba9828cd546b9e57f7d8a8a26ca81a92b426803a, thxktzyzxjmwrhwm:0c6fd4375486346ffd9c2fae1e2242b5f01a07b51f3b7de7d8a08cac446345c5, ynwkzqkxmprhggyv:225478d7734c9555660459e69d88538459c2d1dedf40bc6189b362b9cffd04da, yznnkxttmhsmwqrs:f19ae409a7660fd145595669f3de8a558476e7ef2c0113566b6fd93254e070b4, msswrtjgjgjqppgq:6439c33be6604c622efd1028fa4efaf2d1f62194c85d57b10178b5c0ce669cd5, zmyxkzhpgrnnwjyg:5226118a454728e8feca16efbfb00ebb3bfaa0eff1cf568ca0cb87cf6a40e0d7
func (a *App) cmdRecover(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "history", IsBool: true},
		{Name: "discard", IsBool: true},
		{Name: "dry-run", IsBool: true},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("recover takes no positional arguments")
	}

	top, common, err := gitx.FindRepoRoot(a.WorkDir)
	if err != nil {
		return 2, fmt.Errorf("not inside a Shall repository: %w", err)
	}
	if !gitx.HasCommits(top) {
		return 2, errors.New("repository has no commits")
	}

	releaseSig := gitx.GuardSignals()
	defer releaseSig()
	if gitx.IsInterrupted() {
		return 2, gitx.ErrInterrupted
	}

	lock, err := repo.AcquireLock(common)
	if err != nil {
		return 2, err
	}
	defer lock.Release()

	if !p.Bools["dry-run"] {
		gitx.RenewHooksIfOutdated(top, common)
	}

	head, err := gitx.HeadCommit(top)
	if err != nil {
		return 2, err
	}

	// yznnkxttmhsmwqrs:f19ae409a7660fd145595669f3de8a558476e7ef2c0113566b6fd93254e070b4: fail if current commit has an unknown spec-version
	if _, err := repo.OpenAtCommit(top, head, common); err != nil {
		var unk *core.UnknownSpecVersionError
		if errors.As(err, &unk) {
			return 2, unk
		}
	}

	// mhgrrxpwxnjtyxrq:97f4025a3d25ce8071353dc131cc814cbf70f2011677b6b5ba01bb62e145d619: fail if uncommitted changes exist unless --discard
	dirty, err := gitx.ShallUncommittedFiles(top)
	if err != nil {
		return 2, err
	}
	if len(dirty) > 0 && !p.Bools["discard"] {
		return 2, fmt.Errorf("uncommitted changes in Shall files (use --discard to throw them away): %s", strings.Join(dirty, ", "))
	}

	// Follow first parents from HEAD (jknjqqqhpvhvvnyw:9a39fa2c4d650626bc7c7f94bec9cb389ef60d238ed1ef9c89ad24a20b455134)
	out, err := gitx.Run(top, nil, "--no-replace-objects", "rev-list", "--first-parent", "HEAD")
	if err != nil {
		return 2, err
	}
	firstParents := strings.Fields(out)

	var histRep *repo.HistoryReport
	if p.Bools["history"] {
		histRep, err = repo.AnalyzeHistory(top, common, head, "")
		if err != nil {
			return 2, err
		}
		if histRep.Shallow {
			return 2, errors.New("cannot run recover --history on a shallow repository")
		}
	}

	// Find newest valid (or sound with --history) commit along first-parent chain
	targetCommit := ""
	var takenBack []string
	for _, c := range firstParents {
		if p.Bools["history"] {
			cs := histRep.ByCommit[c]
			if cs != nil && !cs.Ignored && !cs.UnknownSpec && cs.Sound {
				targetCommit = c
				break
			}
		} else {
			cr, oerr := repo.OpenAtCommit(top, c, common)
			if oerr != nil {
				// yznnkxttmhsmwqrs:f19ae409a7660fd145595669f3de8a558476e7ef2c0113566b6fd93254e070b4: skip earlier commits with unknown spec-version
				takenBack = append(takenBack, c)
				continue
			}
			chk := cr.Check()
			if !chk.HasBlockingErrors() {
				targetCommit = c
				break
			}
		}
		takenBack = append(takenBack, c)
	}

	if targetCommit == "" {
		return 2, errors.New("no valid commit found to recover to")
	}

	// Verify that with --history, restoring targetCommit on top of HEAD would be sound (ynwkzqkxmprhggyv:225478d7734c9555660459e69d88538459c2d1dedf40bc6189b362b9cffd04da)
	if p.Bools["history"] && targetCommit != head {
		// Check if any nearest sound ancestor of HEAD (e.g. from a side branch of a merge)
		// has entries/snapshots not present in targetCommit.
		if err := verifyRecoverySoundness(top, common, head, targetCommit, histRep); err != nil {
			return 2, err
		}
	}

	if takenBack == nil {
		takenBack = []string{}
	}
	discarded := dirty
	if discarded == nil {
		discarded = []string{}
	}

	// svsjwzjgjwwgmjss:a23481a9b1168feb83cf4093ba9828cd546b9e57f7d8a8a26ca81a92b426803a: valid repository without uncommitted changes -> no-op
	if targetCommit == head && len(discarded) == 0 {
		return a.outputRecover(p.Bools["json"], top, nil, head, takenBack, discarded)
	}

	// thxktzyzxjmwrhwm:0c6fd4375486346ffd9c2fae1e2242b5f01a07b51f3b7de7d8a08cac446345c5: --dry-run only shows what would happen
	if p.Bools["dry-run"] {
		return a.outputRecover(p.Bools["json"], top, nil, targetCommit, takenBack, discarded)
	}

	// Validate message and author date before mutating working tree
	msg := p.Flags["m"]
	if msg == "" {
		parts := []string{"recover"}
		if p.Bools["history"] {
			parts = append(parts, "--history")
		}
		if p.Bools["discard"] {
			parts = append(parts, "--discard")
		}
		msg = strings.Join(parts, " ")
	} else {
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return 2, errors.New("message must not be empty")
		}
	}
	authorDate, derr := gitx.AuthorDate()
	if derr != nil {
		return 2, derr
	}
	if gitx.IsInterrupted() {
		return 2, gitx.ErrInterrupted
	}

	// Discard uncommitted Shall changes first
	if len(discarded) > 0 {
		if rbErr := gitx.RollbackShallFiles(top); rbErr != nil {
			return 2, fmt.Errorf("discard uncommitted Shall files: %w", rbErr)
		}
	}

	rollbackRecover := func(origErr error) (int, error) {
		if rbErr := gitx.RollbackShallFiles(top); rbErr != nil {
			return 2, fmt.Errorf("%w (could not restore previous state; run shall recover: %v)", origErr, rbErr)
		}
		return 2, origErr
	}

	var commitPtr *string
	if targetCommit != head {
		if gitx.IsInterrupted() {
			return rollbackRecover(gitx.ErrInterrupted)
		}
		// Restore all Shall files from targetCommit
		// Remove current Shall paths first so files added after targetCommit are removed
		for _, sp := range gitx.ShallPaths {
			if rerr := os.RemoveAll(filepath.Join(top, sp)); rerr != nil {
				return rollbackRecover(rerr)
			}
		}
		// Checkout Shall paths that exist in targetCommit
		for _, sp := range gitx.ShallPaths {
			if gitx.IsInterrupted() {
				return rollbackRecover(gitx.ErrInterrupted)
			}
			if repo.HasFileInCommit(top, targetCommit, sp) {
				if _, err := gitx.Run(top, nil, "--no-replace-objects", "checkout", targetCommit, "--", sp); err != nil {
					return rollbackRecover(err)
				}
			} else {
				// For directories (requirements, snapshots, terms), check ls-tree
				if lsOut, err := gitx.Run(top, nil, "--no-replace-objects", "ls-tree", targetCommit, sp); err == nil && strings.TrimSpace(lsOut) != "" {
					if _, err := gitx.Run(top, nil, "--no-replace-objects", "checkout", targetCommit, "--", sp); err != nil {
						return rollbackRecover(err)
					}
				}
			}
		}

		c, err := gitx.StageAndCommit(top, msg, authorDate)
		if err != nil {
			return rollbackRecover(err)
		}
		commitPtr = &c
	}

	return a.outputRecover(p.Bools["json"], top, commitPtr, targetCommit, takenBack, discarded)
}

func verifyRecoverySoundness(gitDir, gitCommonDir, head, targetCommit string, rep *repo.HistoryReport) error {
	// Collect all sound commits in history that have no sound descendant (i.e. nearest sound commits to HEAD)
	targetRepo, err := repo.OpenAtCommit(gitDir, targetCommit, gitCommonDir)
	if err != nil {
		return err
	}
	targetEntries := map[string]map[string]bool{}
	for id, lr := range targetRepo.Reqs {
		m := map[string]bool{}
		for _, e := range lr.Log {
			m[e.ID] = true
		}
		targetEntries[id] = m
	}
	targetSnaps := map[string]bool{}
	for _, s := range targetRepo.Snapshots {
		targetSnaps[s.Meta.ID] = true
	}

	// Check every sound commit in rep: if it is NOT an ancestor of targetCommit, its entries/snaps
	// might be missing from targetCommit!
	for _, c := range rep.Order {
		cs := rep.ByCommit[c]
		if cs == nil || !cs.Sound || c == targetCommit {
			continue
		}
		if gitx.IsAncestor(gitDir, c, targetCommit) {
			continue
		}
		cr, oerr := repo.OpenAtCommit(gitDir, c, gitCommonDir)
		if oerr != nil {
			continue
		}
		for id, lr := range cr.Reqs {
			te, ok := targetEntries[id]
			if !ok {
				return fmt.Errorf("restoring %s would still not be sound: missing requirement %s from sound commit %s", Shorten(targetCommit, 8), id, Shorten(c, 8))
			}
			for _, e := range lr.Log {
				if !te[e.ID] {
					return fmt.Errorf("restoring %s would still not be sound: missing log entry %s for %s", Shorten(targetCommit, 8), Shorten(e.ID, 8), id)
				}
			}
		}
		for _, s := range cr.Snapshots {
			if !targetSnaps[s.Meta.ID] {
				return fmt.Errorf("restoring %s would still not be sound: missing snapshot %s", Shorten(targetCommit, 8), s.Meta.Name)
			}
		}
	}
	return nil
}

func (a *App) outputRecover(jsonMode bool, top string, commit *string, restored string, takenBack, discarded []string) (int, error) {
	sn := gitx.SyncNeeded(top)
	if jsonMode {
		out := map[string]any{
			"commit":     commit,
			"restored":   restored,
			"taken-back": takenBack,
			"discarded":  discarded,
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	if commit == nil && len(discarded) == 0 && len(takenBack) == 0 {
		fmt.Fprintln(a.Stdout, "Repository is valid; nothing to recover.")
	} else {
		fmt.Fprintf(a.Stdout, "Restored state of %s.\n", Shorten(restored, 4))
		if len(takenBack) > 0 {
			shortTB := make([]string, len(takenBack))
			for i, c := range takenBack {
				shortTB[i] = Shorten(c, 4)
			}
			fmt.Fprintf(a.Stdout, "Taken back: %s\n", strings.Join(shortTB, ", "))
		}
		if len(discarded) > 0 {
			fmt.Fprintf(a.Stdout, "Discarded: %s\n", strings.Join(discarded, ", "))
		}
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}
