package repo

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// FindingsError is an error carrying structured integrity findings.
type FindingsError struct {
	Message  string
	Findings []Finding
}

func (e *FindingsError) Error() string {
	return e.Message
}

// Conflict describes a requirement modified on both sides of a merge.
type Conflict struct {
	ID     string
	Base   *LoadedReq // nil if created on both sides (impossible with UUIDv4, handled defensively)
	Mine   *LoadedReq
	Theirs *LoadedReq
}

// ConflictDecision describes the resolved state and message for one conflict.
type ConflictDecision struct {
	ID      string
	Req     *core.Requirement
	Message string
}

// TermConflict describes a glossary term modified on both sides of a merge to different states (tygqhgxqnmzhsjjv:4454b580db056245807ad23281ac4fdc057cccce7d3555ab4a8f46ea85a81e72).
type TermConflict struct {
	Hash   string
	Base   *LoadedTerm
	Mine   *LoadedTerm
	Theirs *LoadedTerm
}

// TermConflictDecision describes the resolved state and message for one term conflict.
type TermConflictDecision struct {
	Hash    string
	Term    *core.Term
	Message string
}

// MergePlan holds the analysis of a 3-way merge between oursCommit and theirsCommit.
type MergePlan struct {
	BaseCommit    string
	OursCommit    string
	TheirsCommit  string
	BaseRepo      *Repository
	OursRepo      *Repository
	TheirsRepo    *Repository
	FastForward   bool
	UpToDate      bool
	Conflicts     []Conflict
	TermConflicts []TermConflict
	MergedConfig  *core.Config
	Notices       []Finding
}

// HasConflicts returns true if there are any requirement or term conflicts.
func (p *MergePlan) HasConflicts() bool {
	return len(p.Conflicts) > 0 || len(p.TermConflicts) > 0
}

// PlanMerge computes the 3-way merge plan between oursCommit and theirsCommit.
// Ref: hwmttsnhmwzpspqw:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830, trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71, nxqvgzxwysrhkkgx:e151b59a8287cbbc6430e2b6c48777868e151433e95046948a68aacf1f44d926, hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e, hhwhmxpvvshghmrk:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd, qqxgvqvmngtspmrw:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c, wgpwyjqhvvjykgty:3a7b6cbf414a9c885318afe977b9f7b62a9193540ef2ec3c9ffc0671a4268b4e
func PlanMerge(top, gitCommonDir, oursCommit, theirsCommit string) (*MergePlan, error) {
	if oursCommit == theirsCommit {
		return &MergePlan{OursCommit: oursCommit, TheirsCommit: theirsCommit, UpToDate: true}, nil
	}
	baseOut, err := gitx.Run(top, nil, "--no-replace-objects", "merge-base", oursCommit, theirsCommit)
	if err != nil {
		return nil, errors.New("no common commit between current branch and target")
	}
	baseCommit := strings.TrimSpace(baseOut)

	if baseCommit == theirsCommit {
		return &MergePlan{BaseCommit: baseCommit, OursCommit: oursCommit, TheirsCommit: theirsCommit, UpToDate: true}, nil
	}
	if baseCommit == oursCommit {
		return &MergePlan{BaseCommit: baseCommit, OursCommit: oursCommit, TheirsCommit: theirsCommit, FastForward: true}, nil
	}

	baseRepo, err := OpenAtCommit(top, baseCommit, gitCommonDir)
	if err != nil {
		return nil, fmt.Errorf("load base commit: %w", err)
	}
	oursRepo, err := OpenAtCommit(top, oursCommit, gitCommonDir)
	if err != nil {
		return nil, fmt.Errorf("load current commit: %w", err)
	}
	theirsRepo, err := OpenAtCommit(top, theirsCommit, gitCommonDir)
	if err != nil {
		return nil, fmt.Errorf("load target commit: %w", err)
	}

	plan := &MergePlan{
		BaseCommit:   baseCommit,
		OursCommit:   oursCommit,
		TheirsCommit: theirsCommit,
		BaseRepo:     baseRepo,
		OursRepo:     oursRepo,
		TheirsRepo:   theirsRepo,
	}

	// Find requirement conflicts (nxqvgzxwysrhkkgx:e151b59a8287cbbc6430e2b6c48777868e151433e95046948a68aacf1f44d926)
	allIDs := map[string]bool{}
	for id := range oursRepo.Reqs {
		allIDs[id] = true
	}
	for id := range theirsRepo.Reqs {
		allIDs[id] = true
	}
	var sortedIDs []string
	for id := range allIDs {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	for _, id := range sortedIDs {
		bLR := baseRepo.Reqs[id]
		oLR := oursRepo.Reqs[id]
		tLR := theirsRepo.Reqs[id]

		bHead := ""
		if bLR != nil {
			bHead = bLR.HeadID
		}
		oHead := ""
		if oLR != nil {
			oHead = oLR.HeadID
		}
		tHead := ""
		if tLR != nil {
			tHead = tLR.HeadID
		}

		oChanged := oHead != bHead
		tChanged := tHead != bHead

		if oChanged && tChanged && oHead != tHead {
			plan.Conflicts = append(plan.Conflicts, Conflict{
				ID:     id,
				Base:   bLR,
				Mine:   oLR,
				Theirs: tLR,
			})
		}
	}

	// Find term conflicts (tygqhgxqnmzhsjjv:4454b580db056245807ad23281ac4fdc057cccce7d3555ab4a8f46ea85a81e72, tthqkjhrgkpgrgww:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21)
	allTermHashes := map[string]bool{}
	for h := range oursRepo.Terms {
		allTermHashes[h] = true
	}
	for h := range theirsRepo.Terms {
		allTermHashes[h] = true
	}
	var sortedTermHashes []string
	for h := range allTermHashes {
		sortedTermHashes = append(sortedTermHashes, h)
	}
	sort.Strings(sortedTermHashes)
	for _, h := range sortedTermHashes {
		bLT := baseRepo.Terms[h]
		oLT := oursRepo.Terms[h]
		tLT := theirsRepo.Terms[h]

		oChanged := termHasEntriesOtherLacks(oLT, tLT)
		tChanged := termHasEntriesOtherLacks(tLT, oLT)
		if oChanged && tChanged && oLT != nil && tLT != nil && oLT.Term != nil && tLT.Term != nil {
			if !oLT.Term.SameState(tLT.Term) {
				plan.TermConflicts = append(plan.TermConflicts, TermConflict{
					Hash:   h,
					Base:   bLT,
					Mine:   oLT,
					Theirs: tLT,
				})
			}
		}
	}
	sort.Slice(plan.TermConflicts, func(i, j int) bool {
		return core.TermLower(plan.TermConflicts[i].Mine.Term.Term) < core.TermLower(plan.TermConflicts[j].Mine.Term.Term)
	})

	// Merge configuration declarations (hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e, hhwhmxpvvshghmrk:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd, qqxgvqvmngtspmrw:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c)
	mergedCfg, err := mergeConfigs(top, gitCommonDir, baseRepo.Config, oursRepo.Config, theirsRepo.Config)
	if err != nil {
		return nil, err
	}
	plan.MergedConfig = mergedCfg

	// Check duplicate snapshot names across both sides (wgpwyjqhvvjykgty:3a7b6cbf414a9c885318afe977b9f7b62a9193540ef2ec3c9ffc0671a4268b4e)
	snapNames := map[string]map[string]bool{}
	for _, s := range oursRepo.Snapshots {
		if snapNames[s.Meta.Name] == nil {
			snapNames[s.Meta.Name] = map[string]bool{}
		}
		snapNames[s.Meta.Name][s.Meta.ID] = true
	}
	for _, s := range theirsRepo.Snapshots {
		if snapNames[s.Meta.Name] == nil {
			snapNames[s.Meta.Name] = map[string]bool{}
		}
		snapNames[s.Meta.Name][s.Meta.ID] = true
	}
	var dupNames []string
	for name, ids := range snapNames {
		if len(ids) > 1 {
			dupNames = append(dupNames, name)
		}
	}
	sort.Strings(dupNames)
	for _, name := range dupNames {
		plan.Notices = append(plan.Notices, Finding{
			Code:    "snapshot-name",
			Message: fmt.Sprintf("multiple snapshots share name %q after merge", name),
			IDs:     []string{},
		})
	}

	return plan, nil
}

func mergeConfigs(top, gitCommonDir string, base, ours, theirs *core.Config) (*core.Config, error) {
	if base == nil {
		base = core.DefaultConfig()
	}
	if ours == nil {
		ours = core.DefaultConfig()
	}
	if theirs == nil {
		theirs = core.DefaultConfig()
	}

	out := core.DefaultConfig()

	// Groups: set 3-way merge
	baseG := groupSet(base.Groups)
	oursG := groupSet(ours.Groups)
	theirsG := groupSet(theirs.Groups)
	mergedG := map[string][]string{}
	for k, v := range oursG {
		if baseG[k] != nil && theirsG[k] == nil {
			// Removed on theirs
			continue
		}
		mergedG[k] = v
	}
	for k, v := range theirsG {
		if baseG[k] != nil && oursG[k] == nil {
			// Removed on ours
			continue
		}
		mergedG[k] = v
	}
	for _, v := range mergedG {
		out.Groups = append(out.Groups, v)
	}

	// Labels: set 3-way merge
	baseL := strSet(base.Labels)
	oursL := strSet(ours.Labels)
	theirsL := strSet(theirs.Labels)
	mergedL := map[string]bool{}
	for k := range oursL {
		if baseL[k] && !theirsL[k] {
			continue
		}
		mergedL[k] = true
	}
	for k := range theirsL {
		if baseL[k] && !oursL[k] {
			continue
		}
		mergedL[k] = true
	}
	for k := range mergedL {
		out.Labels = append(out.Labels, k)
	}
	sort.Strings(out.Labels)

	// Custom fields: 3-way merge (qqxgvqvmngtspmrw:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c)
	allFields := map[string]bool{}
	for k := range base.Fields {
		allFields[k] = true
	}
	for k := range ours.Fields {
		allFields[k] = true
	}
	for k := range theirs.Fields {
		allFields[k] = true
	}
	for k := range allFields {
		bf, inB := base.Fields[k]
		of, inO := ours.Fields[k]
		tf, inT := theirs.Fields[k]
		oChanged := inO != inB || (inO && !reflect.DeepEqual(of, bf))
		tChanged := inT != inB || (inT && !reflect.DeepEqual(tf, bf))
		switch {
		case !oChanged && !tChanged:
			if inO {
				out.Fields[k] = of
			}
		case oChanged && !tChanged:
			if inO {
				out.Fields[k] = of
			}
		case !oChanged && tChanged:
			if inT {
				out.Fields[k] = tf
			}
		default:
			if inO && inT && reflect.DeepEqual(of, tf) {
				out.Fields[k] = of
			} else if !inO && !inT {
				// Both removed
			} else {
				return nil, fmt.Errorf("conflicting declarations for custom field %q", k)
			}
		}
	}

	// Remotes: 3-way merge (hhwhmxpvvshghmrk:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd, qqxgvqvmngtspmrw:c80a90552dc71582adcdbcac1cff8b269742baf28f4a5cc41a9acee4a781cf1c)
	baseR := remoteMap(base.Remotes)
	oursR := remoteMap(ours.Remotes)
	theirsR := remoteMap(theirs.Remotes)
	var allNames []string
	seenNames := map[string]bool{}
	for _, r := range ours.Remotes {
		if !seenNames[r.Name] {
			seenNames[r.Name] = true
			allNames = append(allNames, r.Name)
		}
	}
	for _, r := range theirs.Remotes {
		if !seenNames[r.Name] {
			seenNames[r.Name] = true
			allNames = append(allNames, r.Name)
		}
	}
	for _, name := range allNames {
		br, inB := baseR[name]
		or, inO := oursR[name]
		tr, inT := theirsR[name]
		oChanged := inO != inB || (inO && or != br)
		tChanged := inT != inB || (inT && tr != br)
		switch {
		case !oChanged && !tChanged:
			if inO {
				out.Remotes = append(out.Remotes, or)
			}
		case oChanged && !tChanged:
			if inO {
				out.Remotes = append(out.Remotes, or)
			}
		case !oChanged && tChanged:
			if inT {
				out.Remotes = append(out.Remotes, tr)
			}
		default:
			if inO && inT && or == tr {
				out.Remotes = append(out.Remotes, or)
			} else if !inO && !inT {
				// Both removed
			} else if inO && inT && or.URL == tr.URL {
				// hhwhmxpvvshghmrk:a834bc8d751a0ccaa2b10d03e0626bef9f81c9b429d2e738a20de6639e45c2fd: if one commit descends from the other, use the later one
				resolved := ResolvePartnerURL(top, or.URL)
				cacheDir := PartnerCacheDir(gitCommonDir, resolved)
				if gitx.IsAncestor(cacheDir, or.Commit, tr.Commit) {
					out.Remotes = append(out.Remotes, tr)
				} else if gitx.IsAncestor(cacheDir, tr.Commit, or.Commit) {
					out.Remotes = append(out.Remotes, or)
				} else {
					return nil, fmt.Errorf("conflicting declarations for partner %q", name)
				}
			} else {
				return nil, fmt.Errorf("conflicting declarations for partner %q", name)
			}
		}
	}

	return out, nil
}

func groupSet(groups [][]string) map[string][]string {
	m := map[string][]string{}
	for _, g := range groups {
		m[core.FormatGroupPath(g)] = g
	}
	return m
}

func strSet(ss []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range ss {
		m[s] = true
	}
	return m
}

func remoteMap(rems []core.RemoteDecl) map[string]core.RemoteDecl {
	m := map[string]core.RemoteDecl{}
	for _, r := range rems {
		m[r.Name] = r
	}
	return m
}

// ExecuteMerge applies a MergePlan (with decisions for all conflicts) and creates a Git merge commit
// (or fast-forwards if plan.FastForward).
// Ref: hwmttsnhmwzpspqw:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830, qgqsrhjssxnrjhkz:42eeaa3ee1d71a3d211205f72fff90de6e7bb3dcd6bf317be7787403b450e221, ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611, pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57, ptjrhvztzjxtrynx:7497891a1dc848b5b8df2b7165d0555239592b7292d8b90b26ccacc80a31a67e, nvtypphhwzkthjjy:07db53aff49482f73e3f052ccae27eacd6abec111a50b5658bea4c323045908f, vsjwkmmtxthjymxx:f068c4369f71a88f72ccc56556c9a4af403a96e5b20f2d6bc814e288342c4bf5, gvhnzxxrhgphpmsp:f4060299b911c4eef477123f14dfdb93b8eb25c771e42290c4f4b59917dec2ab, prynyqqjhgrhsgjg:a7b55bb44a377d3ce3f5193684247c4f7fc576bc1d3928fecd9f16f64977fa7e, hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e, tthqkjhrgkpgrgww:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21, pzwhgkwsxvmrynnr:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c
func ExecuteMerge(top, gitCommonDir string, plan *MergePlan, decisions map[string]ConflictDecision, termDecisions map[string]TermConflictDecision, commitMsg, author, agent string, now time.Time) (commit string, after *Repository, notices []Finding, err error) {
	if plan.UpToDate {
		r, rerr := Open(top)
		return "", r, nil, rerr
	}

	if plan.FastForward {
		// Validate target commit integrity and history soundness before fast-forwarding (ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611, pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57)
		if plan.TheirsRepo != nil {
			chk := plan.TheirsRepo.Check()
			if chk.HasBlockingErrors() {
				return "", nil, nil, &FindingsError{
					Message:  fmt.Sprintf("incoming commit has integrity errors: %s", chk.Errors[0].Message),
					Findings: chk.Errors,
				}
			}
		}
		hRep, herr := AnalyzeHistory(top, gitCommonDir, plan.TheirsCommit, plan.BaseCommit)
		if herr != nil {
			return "", nil, nil, herr
		}
		if len(hRep.Errors) > 0 {
			return "", nil, nil, &FindingsError{
				Message:  fmt.Sprintf("incoming history is not sound: %s", hRep.Errors[0].Message),
				Findings: hRep.Errors,
			}
		}
		// Fast-forward current branch to theirsCommit (no merge commit)
		if gitx.IsInterrupted() {
			return "", nil, nil, gitx.ErrInterrupted
		}
		if _, err := gitx.Run(top, []string{"SHALL_COMMIT=1"}, "merge", "--ff-only", plan.TheirsCommit); err != nil {
			return "", nil, nil, err
		}
		after, err = Open(top)
		if err != nil {
			return "", nil, nil, err
		}
		return plan.TheirsCommit, after, plan.Notices, nil
	}

	// Verify all conflicts have decisions
	for _, c := range plan.Conflicts {
		if _, ok := decisions[c.ID]; !ok {
			return "", nil, nil, fmt.Errorf("conflict on requirement %s has no decision", c.ID)
		}
	}
	for _, tc := range plan.TermConflicts {
		if _, ok := termDecisions[tc.Hash]; !ok {
			return "", nil, nil, fmt.Errorf("conflict on term %q has no decision", tc.Mine.Term.Term)
		}
	}

	// Compute and validate the entire merge out-of-tree so a failed merge never
	// touches the working tree, index, or HEAD (vvmtmygnmxvgpqnq:4ae4ca9d6aafdae00953e3ba0648504a60332030559cb919a5e53728fa2571e6, gknnrshnyqtjqqkp:fa8f7d6e4661123bea55aed2cb439e531050fc7c2a859a4d0d8ffdbaa3fb095f, ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611).

	// 1. Write all merged Shall files into a temporary staging directory and validate them.
	stagingDir, err := os.MkdirTemp("", "shall-merge-stage-*")
	if err != nil {
		return "", nil, nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort cleanup of temporary staging directory
		_ = os.RemoveAll(stagingDir)
	}()

	if err := writeMergedShallFiles(stagingDir, plan, decisions, termDecisions, author, agent, now); err != nil {
		return "", nil, nil, err
	}

	stagedRepo, err := LoadFromStore(&FSStore{Root: stagingDir}, top, gitCommonDir, false)
	if err != nil {
		return "", nil, nil, err
	}
	chk := stagedRepo.Check()
	if chk.HasBlockingErrors() {
		return "", nil, nil, &FindingsError{
			Message:  fmt.Sprintf("merge result has integrity errors: %s", chk.Errors[0].Message),
			Findings: chk.Errors,
		}
	}

	// 2. Compute the 3-way Git tree merge in memory/object-DB and detect non-Shall conflicts (qgqsrhjssxnrjhkz:42eeaa3ee1d71a3d211205f72fff90de6e7bb3dcd6bf317be7787403b450e221).
	mtOut, mtErr := gitx.Run(top, nil, "merge-tree", "--write-tree", "--name-only", plan.OursCommit, plan.TheirsCommit)
	if mtErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(mtErr, &exitErr) || exitErr.ExitCode() != 1 {
			return "", nil, nil, mtErr
		}
	}
	mtLines := strings.Split(strings.TrimRight(mtOut, "\r\n"), "\n")
	if len(mtLines) == 0 || strings.TrimSpace(mtLines[0]) == "" {
		return "", nil, nil, fmt.Errorf("unexpected git merge-tree output")
	}
	mergedTreeOID := strings.TrimSpace(mtLines[0])
	if mtErr != nil {
		var nonShallConflicts []string
		for _, f := range mtLines[1:] {
			if f == "" {
				break // blank line separates conflicted path list from informational messages
			}
			if !isShallPath(f) {
				nonShallConflicts = append(nonShallConflicts, f)
			}
		}
		if len(nonShallConflicts) > 0 {
			return "", nil, nil, fmt.Errorf("non-Shall file conflicts: %s", strings.Join(nonShallConflicts, ", "))
		}
	}

	// 3. Build the final tree in a temporary Git index: merged non-Shall files + validated Shall files.
	tmpIdxDir, err := os.MkdirTemp("", "shall-merge-idx-*")
	if err != nil {
		return "", nil, nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort cleanup of temporary index directory
		_ = os.RemoveAll(tmpIdxDir)
	}()
	tmpIdx := filepath.Join(tmpIdxDir, "index")
	idxEnv := []string{"GIT_INDEX_FILE=" + tmpIdx}

	if _, err := gitx.Run(top, idxEnv, "read-tree", mergedTreeOID); err != nil {
		return "", nil, nil, err
	}
	rmArgs := append([]string{"rm", "-f", "-r", "--cached", "--ignore-unmatch", "--"}, gitx.ShallPaths...)
	if _, err := gitx.Run(top, idxEnv, rmArgs...); err != nil {
		return "", nil, nil, err
	}

	absGitDirOut, err := gitx.Run(top, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", nil, nil, err
	}
	absGitDir := strings.TrimSpace(absGitDirOut)

	var existingShall []string
	for _, sp := range gitx.ShallPaths {
		if _, statErr := os.Stat(filepath.Join(stagingDir, sp)); statErr == nil {
			existingShall = append(existingShall, sp)
		}
	}
	if len(existingShall) > 0 {
		addArgs := append([]string{"--git-dir=" + absGitDir, "--work-tree=" + stagingDir, "add", "-A", "--"}, existingShall...)
		if _, err := gitx.Run(stagingDir, idxEnv, addArgs...); err != nil {
			return "", nil, nil, err
		}
	}

	finalTreeOut, err := gitx.Run(top, idxEnv, "write-tree")
	if err != nil {
		return "", nil, nil, err
	}
	finalTreeOID := strings.TrimSpace(finalTreeOut)

	// 4. Create the merge commit in Git's object DB without touching HEAD or the working tree.
	dateStr := now.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	commitEnv := []string{
		"SHALL_COMMIT=1",
		"GIT_AUTHOR_DATE=" + dateStr,
		"GIT_COMMITTER_DATE=" + dateStr,
	}
	newHeadOut, err := gitx.Run(top, commitEnv, "commit-tree", finalTreeOID, "-p", plan.OursCommit, "-p", plan.TheirsCommit, "-m", commitMsg)
	if err != nil {
		return "", nil, nil, err
	}
	newHead := strings.TrimSpace(newHeadOut)

	// 5. Verify history soundness from baseCommit to newHead before updating HEAD (pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57).
	hRep, herr := AnalyzeHistory(top, gitCommonDir, newHead, plan.BaseCommit)
	if herr != nil {
		return "", nil, nil, herr
	}
	if len(hRep.Errors) > 0 {
		return "", nil, nil, &FindingsError{
			Message:  fmt.Sprintf("merge result is not sound: %s", hRep.Errors[0].Message),
			Findings: hRep.Errors,
		}
	}

	// 6. Advance current branch via fast-forward to newHead; preserves all dirty foreign files.
	if gitx.IsInterrupted() {
		return "", nil, nil, gitx.ErrInterrupted
	}
	if _, err := gitx.Run(top, []string{"SHALL_COMMIT=1"}, "merge", "--ff-only", newHead); err != nil {
		return "", nil, nil, err
	}

	after, err = Open(top)
	if err != nil {
		return "", nil, nil, err
	}
	notices = append(notices, plan.Notices...)
	return newHead, after, notices, nil
}

func writeMergedShallFiles(top string, plan *MergePlan, decisions map[string]ConflictDecision, termDecisions map[string]TermConflictDecision, author, agent string, now time.Time) error {
	if ga, err := plan.OursRepo.Store.ReadFile(".gitattributes"); err == nil {
		if err := os.WriteFile(filepath.Join(top, ".gitattributes"), ga, 0644); err != nil {
			return err
		}
	}
	if err := writeMergedSnapshots(top, plan); err != nil {
		return err
	}
	indexEntries, mergedReqs, err := writeMergedRequirements(top, plan, decisions, author, agent, now)
	if err != nil {
		return err
	}
	if err := writeMergedConfigAndIndex(top, plan, mergedReqs, indexEntries); err != nil {
		return err
	}
	return writeMergedTerms(top, plan, termDecisions, author, agent, now)
}

func writeMergedSnapshots(top string, plan *MergePlan) error {
	writeSnap := func(store FileStore, dirName string) error {
		dst := filepath.Join(top, "snapshots", dirName)
		if err := os.MkdirAll(dst, 0755); err != nil {
			return err
		}
		for _, fn := range []string{"meta.toml", "refs.txt", "shall.toml"} {
			b, err := store.ReadFile("snapshots/" + dirName + "/" + fn)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dst, fn), b, 0644); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range plan.OursRepo.Snapshots {
		if err := writeSnap(plan.OursRepo.Store, s.DirName); err != nil {
			return err
		}
	}
	for _, s := range plan.TheirsRepo.Snapshots {
		if err := writeSnap(plan.TheirsRepo.Store, s.DirName); err != nil {
			return err
		}
	}
	return nil
}

func copyRequirementFromStore(top string, store FileStore, id string) error {
	dst := filepath.Join(top, "requirements", id)
	if err := os.RemoveAll(dst); err != nil {
		return fmt.Errorf("remove existing requirement dir %s: %w", id, err)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	for _, fn := range []string{"requirement.toml", "log.toml"} {
		b, err := store.ReadFile("requirements/" + id + "/" + fn)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, fn), b, 0644); err != nil {
			return err
		}
	}
	for _, sub := range []string{"versions", "attachments"} {
		entries, err := store.ListDir("requirements/" + id + "/" + sub)
		if err != nil {
			continue
		}
		subDst := filepath.Join(dst, sub)
		if err := os.MkdirAll(subDst, 0755); err != nil {
			return err
		}
		for _, e := range entries {
			b, err := store.ReadFile("requirements/" + id + "/" + sub + "/" + e.Name)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(subDst, e.Name), b, 0644); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeConflictRequirement(top, id string, oLR, tLR *LoadedReq, dec ConflictDecision, author, agent string, now time.Time) (string, error) {
	dst := filepath.Join(top, "requirements", id)
	if err := os.RemoveAll(dst); err != nil {
		return "", fmt.Errorf("remove existing requirement dir %s: %w", id, err)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return "", err
	}
	copySideAssets := func(lr *LoadedReq) error {
		if lr == nil {
			return nil
		}
		verDir := filepath.Join(dst, "versions")
		if err := os.MkdirAll(verDir, 0755); err != nil {
			return fmt.Errorf("create versions dir for %s: %w", id, err)
		}
		for vh, vc := range lr.Versions {
			if err := os.WriteFile(filepath.Join(verDir, vh+".toml"), core.FormatContentTOML(&vc), 0644); err != nil {
				return fmt.Errorf("write version %s for %s: %w", vh, id, err)
			}
		}
		if entries, err := lr.Store.ListDir("requirements/" + id + "/attachments"); err == nil && len(entries) > 0 {
			attDir := filepath.Join(dst, "attachments")
			if err := os.MkdirAll(attDir, 0755); err != nil {
				return fmt.Errorf("create attachments dir for %s: %w", id, err)
			}
			for _, e := range entries {
				b, err := lr.Store.ReadFile("requirements/" + id + "/attachments/" + e.Name)
				if err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(attDir, e.Name), b, 0644); err != nil {
					return fmt.Errorf("write attachment %s for %s: %w", e.Name, id, err)
				}
			}
		}
		return nil
	}
	if err := copySideAssets(oLR); err != nil {
		return "", err
	}
	if err := copySideAssets(tLR); err != nil {
		return "", err
	}

	var combinedLog []core.LogEntry
	seenLog := map[string]bool{}
	for _, e := range oLR.Log {
		combinedLog = append(combinedLog, e)
		seenLog[e.ID] = true
	}
	for _, e := range tLR.Log {
		if !seenLog[e.ID] {
			combinedLog = append(combinedLog, e)
			seenLog[e.ID] = true
		}
	}

	newVer, err := dec.Req.Content.Version()
	if err != nil {
		return "", err
	}
	setMap, linkAdd, linkRemove := diffForMergeEntry(oLR.Req, dec.Req)
	mergeEntry := core.LogEntry{
		Prev:       []string{oLR.HeadID, tLR.HeadID},
		Version:    newVer,
		Date:       now,
		Author:     author,
		Agent:      agent,
		Message:    dec.Message,
		LinkAdd:    linkAdd,
		LinkRemove: linkRemove,
		Set:        setMap,
	}
	eid, err := mergeEntry.ComputeID()
	if err != nil {
		return "", err
	}
	mergeEntry.ID = eid
	combinedLog = append(combinedLog, mergeEntry)

	namedEarlier := false
	for _, e := range combinedLog[:len(combinedLog)-1] {
		if e.Version == newVer {
			namedEarlier = true
			break
		}
	}
	if !namedEarlier {
		if err := os.Remove(filepath.Join(dst, "versions", newVer+".toml")); err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("remove redundant version file %s for %s: %w", newVer, id, err)
		}
	}

	if err := os.WriteFile(filepath.Join(dst, "requirement.toml"), core.FormatRequirementTOML(dec.Req), 0644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dst, "log.toml"), core.FormatLogTOML(combinedLog), 0644); err != nil {
		return "", err
	}
	return eid, nil
}

func writeMergedRequirements(top string, plan *MergePlan, decisions map[string]ConflictDecision, author, agent string, now time.Time) ([]core.IndexEntry, map[string]*core.Requirement, error) {
	allIDs := map[string]bool{}
	for id := range plan.OursRepo.Reqs {
		allIDs[id] = true
	}
	for id := range plan.TheirsRepo.Reqs {
		allIDs[id] = true
	}
	var sortedIDs []string
	for id := range allIDs {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	var indexEntries []core.IndexEntry
	mergedReqs := map[string]*core.Requirement{}

	for _, id := range sortedIDs {
		bLR := plan.BaseRepo.Reqs[id]
		oLR := plan.OursRepo.Reqs[id]
		tLR := plan.TheirsRepo.Reqs[id]

		if dec, isConflict := decisions[id]; isConflict {
			eid, err := writeConflictRequirement(top, id, oLR, tLR, dec, author, agent, now)
			if err != nil {
				return nil, nil, err
			}
			indexEntries = append(indexEntries, core.IndexEntry{ID: id, Head: eid})
			mergedReqs[id] = dec.Req
			continue
		}

		bHead := ""
		if bLR != nil {
			bHead = bLR.HeadID
		}
		var chosen *LoadedReq
		if oLR == nil {
			chosen = tLR
		} else if tLR == nil {
			chosen = oLR
		} else if oLR.HeadID == bHead {
			chosen = tLR
		} else {
			chosen = oLR
		}
		if err := copyRequirementFromStore(top, chosen.Store, id); err != nil {
			return nil, nil, err
		}
		indexEntries = append(indexEntries, core.IndexEntry{ID: id, Head: chosen.HeadID})
		mergedReqs[id] = chosen.Req
	}
	return indexEntries, mergedReqs, nil
}

func writeMergedConfigAndIndex(top string, plan *MergePlan, mergedReqs map[string]*core.Requirement, indexEntries []core.IndexEntry) error {
	cfg := plan.MergedConfig
	for _, req := range mergedReqs {
		if req == nil {
			continue
		}
		if len(req.Group) > 0 && !cfg.HasGroup(req.Group) {
			for i := 1; i <= len(req.Group); i++ {
				sub := req.Group[:i]
				if !cfg.HasGroup(sub) {
					cfg.Groups = append(cfg.Groups, append([]string(nil), sub...))
				}
			}
		}
		for _, l := range req.Labels {
			if !cfg.HasLabel(l) {
				cfg.Labels = append(cfg.Labels, l)
			}
		}
		for k := range req.Custom {
			if _, ok := cfg.Fields[k]; !ok {
				if f, ok := plan.OursRepo.Config.Fields[k]; ok {
					cfg.Fields[k] = f
				} else if f, ok := plan.TheirsRepo.Config.Fields[k]; ok {
					cfg.Fields[k] = f
				}
			}
		}
		for k := range req.Content.Custom {
			if _, ok := cfg.Fields[k]; !ok {
				if f, ok := plan.OursRepo.Config.Fields[k]; ok {
					cfg.Fields[k] = f
				} else if f, ok := plan.TheirsRepo.Config.Fields[k]; ok {
					cfg.Fields[k] = f
				}
			}
		}
	}

	cfgBytes, err := core.FormatConfig(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(top, "shall.toml"), cfgBytes, 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(top, "shall.index"), core.FormatIndex(indexEntries), 0644)
}

func writeMergedTerms(top string, plan *MergePlan, termDecisions map[string]TermConflictDecision, author, agent string, now time.Time) error {
	allTermHashes := map[string]bool{}
	for h := range plan.OursRepo.Terms {
		allTermHashes[h] = true
	}
	for h := range plan.TheirsRepo.Terms {
		allTermHashes[h] = true
	}
	if len(allTermHashes) == 0 {
		return nil
	}
	termsDir := filepath.Join(top, "terms")
	if err := os.MkdirAll(termsDir, 0755); err != nil {
		return err
	}
	var sortedTH []string
	for h := range allTermHashes {
		sortedTH = append(sortedTH, h)
	}
	sort.Strings(sortedTH)
	for _, h := range sortedTH {
		oLT := plan.OursRepo.Terms[h]
		tLT := plan.TheirsRepo.Terms[h]

		var merged *core.Term
		if dec, isConflict := termDecisions[h]; isConflict {
			merged = dec.Term.Clone()
			merged.Entries = mergeTermLogs(oLT.Term.Entries, tLT.Term.Entries, nil)
			merged.Entries = append(merged.Entries, core.TermLogEntry{
				Date:         now.UTC().Truncate(time.Second),
				Author:       author,
				Agent:        agent,
				Message:      dec.Message,
				Term:         merged.Term,
				Status:       merged.Status,
				Description:  merged.Description,
				Abbreviation: merged.Abbreviation,
			})
		} else {
			oChanged := termHasEntriesOtherLacks(oLT, tLT)
			tChanged := termHasEntriesOtherLacks(tLT, oLT)
			switch {
			case oChanged && tChanged && oLT != nil && tLT != nil && oLT.Term != nil && tLT.Term != nil:
				merged = oLT.Term.Clone()
				merged.Entries = mergeTermLogs(oLT.Term.Entries, tLT.Term.Entries, merged)
			case tChanged && tLT != nil && tLT.Term != nil:
				merged = tLT.Term.Clone()
			case oLT != nil && oLT.Term != nil:
				merged = oLT.Term.Clone()
			case tLT != nil && tLT.Term != nil:
				merged = tLT.Term.Clone()
			}
		}
		if merged != nil {
			if err := os.WriteFile(filepath.Join(termsDir, h+".toml"), core.FormatTermTOML(merged), 0644); err != nil {
				return err
			}
		}
	}
	return nil
}

// termHasEntriesOtherLacks returns true if a has any log entry not present in b (tthqkjhrgkpgrgww:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21).
func termHasEntriesOtherLacks(a, b *LoadedTerm) bool {
	if a == nil || a.Term == nil {
		return false
	}
	if b == nil || b.Term == nil {
		return len(a.Term.Entries) > 0
	}
	for _, ae := range a.Term.Entries {
		found := false
		for _, be := range b.Term.Entries {
			if ae.Equal(be) {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// mergeTermLogs merges two term logs per pzwhgkwsxvmrynnr:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c:
// common prefix first, then remaining mine, then entries of theirs not yet present (no duplicates).
// If targetState != nil and the last entry does not agree with targetState, moves mine's last entry to the end.
func mergeTermLogs(mine, theirs []core.TermLogEntry, targetState *core.Term) []core.TermLogEntry {
	k := 0
	for k < len(mine) && k < len(theirs) && mine[k].Equal(theirs[k]) {
		k++
	}
	out := make([]core.TermLogEntry, 0, len(mine)+len(theirs)-k)
	out = append(out, mine[:k]...)
	out = append(out, mine[k:]...)
	for _, te := range theirs[k:] {
		dup := false
		for _, existing := range out {
			if existing.Equal(te) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, te)
		}
	}
	if targetState != nil && len(out) > 0 && len(mine) > 0 {
		last := out[len(out)-1]
		if last.Term != targetState.Term || last.Status != targetState.Status || last.Description != targetState.Description || last.Abbreviation != targetState.Abbreviation {
			mineLast := mine[len(mine)-1]
			// Remove mineLast from its earlier position and append at end
			for i := len(out) - 1; i >= 0; i-- {
				if out[i].Equal(mineLast) {
					out = append(out[:i], out[i+1:]...)
					break
				}
			}
			out = append(out, mineLast)
		}
	}
	return out
}

func diffForMergeEntry(ours, resolved *core.Requirement) (setMap map[string]any, linkAdd, linkRemove []string) {
	setMap = map[string]any{}
	if resolved.Status != ours.Status {
		setMap["status"] = resolved.Status
	}
	if !core.EqualStringSlice(resolved.Group, ours.Group) {
		g := resolved.Group
		if g == nil {
			g = []string{}
		}
		setMap["group"] = g
	}
	if !core.EqualStringSlice(resolved.Labels, ours.Labels) {
		l := resolved.Labels
		if l == nil {
			l = []string{}
		}
		setMap["labels"] = l
	}
	if resolved.Rationale != ours.Rationale {
		setMap["rationale"] = resolved.Rationale
	}
	if !reflect.DeepEqual(resolved.Attachments, ours.Attachments) {
		a := resolved.Attachments
		if a == nil {
			a = []core.Attachment{}
		}
		setMap["attachment"] = a
	}
	for k, v := range resolved.Custom {
		if ov, ok := ours.Custom[k]; !ok || !reflect.DeepEqual(ov, v) {
			setMap[k] = v
		}
	}
	if len(setMap) == 0 {
		setMap = nil
	}

	oursLinks := map[core.Link]bool{}
	for _, l := range ours.Links {
		oursLinks[l] = true
	}
	resLinks := map[core.Link]bool{}
	for _, l := range resolved.Links {
		resLinks[l] = true
	}
	for l := range oursLinks {
		if !resLinks[l] {
			linkRemove = append(linkRemove, l.String())
		}
	}
	for l := range resLinks {
		if !oursLinks[l] {
			linkAdd = append(linkAdd, l.String())
		}
	}
	sort.Strings(linkAdd)
	sort.Strings(linkRemove)
	return setMap, linkAdd, linkRemove
}

func isShallPath(relPath string) bool {
	if relPath == "shall.toml" || relPath == "shall.index" || relPath == ".gitattributes" {
		return true
	}
	return strings.HasPrefix(relPath, "requirements/") || strings.HasPrefix(relPath, "snapshots/") || strings.HasPrefix(relPath, "terms/")
}
