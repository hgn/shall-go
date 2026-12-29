package repo

import (
	"errors"
	"fmt"
	"io/fs"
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
	// BaseCommits are the best common ancestors, several after branches were merged crosswise.
	BaseCommits   []string
	OursCommit    string
	TheirsCommit  string
	OursRepo      *Repository
	TheirsRepo    *Repository
	FastForward   bool
	UpToDate      bool
	Conflicts     []Conflict
	TermConflicts []TermConflict
	MergedConfig  *core.Config
	Notices       []Finding
	// common holds, by requirement, the IDs of the log entries of the common ancestors.
	common map[string]map[string]bool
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
	bases, err := mergeBases(top, oursCommit, theirsCommit)
	if err != nil {
		return nil, err
	}
	if len(bases) == 0 {
		return nil, errors.New("no common commit between current branch and target")
	}

	if len(bases) == 1 && bases[0] == theirsCommit {
		return &MergePlan{BaseCommits: bases, OursCommit: oursCommit, TheirsCommit: theirsCommit, UpToDate: true}, nil
	}
	if len(bases) == 1 && bases[0] == oursCommit {
		return &MergePlan{BaseCommits: bases, OursCommit: oursCommit, TheirsCommit: theirsCommit, FastForward: true}, nil
	}

	common, err := commonLogEntries(top, gitCommonDir, bases)
	if err != nil {
		return nil, err
	}
	oursRepo, err := OpenAtCommit(top, oursCommit, gitCommonDir)
	if err != nil {
		return nil, fmt.Errorf("load current commit: %w", err)
	}
	theirsRepo, err := OpenAtCommit(top, theirsCommit, gitCommonDir)
	if err != nil {
		return nil, fmt.Errorf("load target commit: %w", err)
	}

	baseCfg, err := baseConfig(top, gitCommonDir, bases)
	if err != nil {
		return nil, err
	}
	mergedCfg, err := mergeConfigs(top, gitCommonDir, baseCfg, oursRepo.Config, theirsRepo.Config, false)
	if err != nil {
		return nil, err
	}

	return &MergePlan{
		BaseCommits:   bases,
		OursCommit:    oursCommit,
		TheirsCommit:  theirsCommit,
		OursRepo:      oursRepo,
		TheirsRepo:    theirsRepo,
		Conflicts:     findRequirementConflicts(oursRepo, theirsRepo, common),
		TermConflicts: findTermConflicts(oursRepo, theirsRepo),
		MergedConfig:  mergedCfg,
		common:        common,
		Notices:       findDuplicateSnapshotNotices(oursRepo, theirsRepo),
	}, nil
}

// mergeBases returns all best common ancestors of commit and the others together.
func mergeBases(top, commit string, others ...string) ([]string, error) {
	args := append([]string{"--no-replace-objects", "merge-base", "--all", commit}, others...)
	out, err := gitx.Run(top, nil, args...)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("find common ancestors: %w", err)
	}
	return strings.Fields(out), nil
}

// commonLogEntries collects the log entries of all common ancestors.
func commonLogEntries(top, gitCommonDir string, bases []string) (map[string]map[string]bool, error) {
	common := map[string]map[string]bool{}
	for _, base := range bases {
		r, err := OpenAtCommit(top, base, gitCommonDir)
		if err != nil {
			return nil, fmt.Errorf("load base commit: %w", err)
		}
		for id, lr := range r.Reqs {
			if common[id] == nil {
				common[id] = map[string]bool{}
			}
			for _, e := range lr.Log {
				common[id][e.ID] = true
			}
		}
	}
	return common, nil
}

// changedOnSide reports whether side changed a requirement, judging by the logs
// (trvsmxgjgrtjmgzq:7728060ca3cc1f3dfe7d0b2a084f4c3cf49cfecf236a536efdc2e20c80cbad71): it has an
// entry that neither the other side nor a common ancestor has, or it lacks one of a common
// ancestor, which only shall recover brings about. Logs that only grow make this the question
// whether the other side lacks one of its entries, whichever common ancestor there is.
func changedOnSide(side, other *LoadedReq, common map[string]bool) bool {
	known := map[string]bool{}
	for _, e := range other.Log {
		known[e.ID] = true
	}
	own := 0
	for _, e := range side.Log {
		if common[e.ID] {
			own++
		} else if !known[e.ID] {
			return true
		}
	}
	return own < len(common)
}

// chooseSide returns the state of a requirement that is not in conflict.
func chooseSide(ours, theirs *LoadedReq, common map[string]bool) *LoadedReq {
	switch {
	case ours == nil:
		return theirs
	case theirs == nil:
		return ours
	case !changedOnSide(ours, theirs, common) && changedOnSide(theirs, ours, common):
		return theirs
	}
	return ours
}

func findRequirementConflicts(oursRepo, theirsRepo *Repository, common map[string]map[string]bool) []Conflict {
	allIDs := map[string]bool{}
	for id := range oursRepo.Reqs {
		allIDs[id] = true
	}
	for id := range theirsRepo.Reqs {
		allIDs[id] = true
	}
	var conflicts []Conflict
	for _, id := range sortedKeys(allIDs) {
		oLR, tLR := oursRepo.Reqs[id], theirsRepo.Reqs[id]
		if oLR == nil || tLR == nil || oLR.HeadID == tLR.HeadID {
			continue
		}
		if changedOnSide(oLR, tLR, common[id]) && changedOnSide(tLR, oLR, common[id]) {
			conflicts = append(conflicts, Conflict{ID: id, Mine: oLR, Theirs: tLR})
		}
	}
	return conflicts
}

func findTermConflicts(oursRepo, theirsRepo *Repository) []TermConflict {
	allTermHashes := map[string]bool{}
	for h := range oursRepo.Terms {
		allTermHashes[h] = true
	}
	for h := range theirsRepo.Terms {
		allTermHashes[h] = true
	}
	var conflicts []TermConflict
	for _, h := range sortedKeys(allTermHashes) {
		oLT, tLT := oursRepo.Terms[h], theirsRepo.Terms[h]
		if termHasEntriesOtherLacks(oLT, tLT) && termHasEntriesOtherLacks(tLT, oLT) &&
			oLT != nil && tLT != nil && oLT.Term != nil && tLT.Term != nil && !oLT.Term.SameState(tLT.Term) {
			conflicts = append(conflicts, TermConflict{Hash: h, Mine: oLT, Theirs: tLT})
		}
	}
	sort.Slice(conflicts, func(i, j int) bool {
		return core.TermLower(conflicts[i].Mine.Term.Term) < core.TermLower(conflicts[j].Mine.Term.Term)
	})
	return conflicts
}

func findDuplicateSnapshotNotices(oursRepo, theirsRepo *Repository) []Finding {
	snapNames := map[string]map[string]bool{}
	for _, s := range append(append([]*LoadedSnapshot(nil), oursRepo.Snapshots...), theirsRepo.Snapshots...) {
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
	var notices []Finding
	for _, name := range dupNames {
		notices = append(notices, Finding{
			Code:    "snapshot-name",
			Message: fmt.Sprintf("multiple snapshots share name %q after merge", name),
			IDs:     []string{},
		})
	}
	return notices
}

// baseConfig returns the configuration that both sides started from. With several best common
// ancestors it is their merge, as Git builds a virtual ancestor, so that what one of them had is
// known to both sides.
func baseConfig(top, gitCommonDir string, bases []string) (*core.Config, error) {
	var merged *core.Config
	for i, base := range bases {
		cfg, err := configAt(top, base)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			merged = cfg
			continue
		}
		older, err := mergeBases(top, base, bases[:i]...)
		if err != nil {
			return nil, err
		}
		olderCfg, err := baseConfig(top, gitCommonDir, older)
		if err != nil {
			return nil, err
		}
		merged, err = mergeConfigs(top, gitCommonDir, olderCfg, merged, cfg, true)
		if err != nil {
			return nil, err
		}
	}
	if merged == nil {
		merged = core.DefaultConfig()
	}
	return merged, nil
}

func configAt(top, commit string) (*core.Config, error) {
	if !HasFileInCommit(top, commit, "shall.toml") {
		return core.DefaultConfig(), nil
	}
	b, err := gitx.RunBytes(top, nil, "--no-replace-objects", "cat-file", "blob", commit+":shall.toml")
	if err != nil {
		return nil, fmt.Errorf("read shall.toml of common ancestor: %w", err)
	}
	cfg, err := core.ParseConfig(b)
	if err != nil {
		return nil, fmt.Errorf("shall.toml of common ancestor %s: %w", commit, err)
	}
	return cfg, nil
}

// mergeConfigs merges two configurations. In a virtual ancestor, declarations that cannot be
// merged are left out, so that the sides are compared with each other.
func mergeConfigs(top, gitCommonDir string, base, ours, theirs *core.Config, virtual bool) (*core.Config, error) {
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
	out.Groups = mergeConfigGroups(base.Groups, ours.Groups, theirs.Groups)
	out.Labels = mergeConfigLabels(base.Labels, ours.Labels, theirs.Labels)
	if err := mergeConfigFields(base.Fields, ours.Fields, theirs.Fields, out.Fields, virtual); err != nil {
		return nil, err
	}
	remotes, err := mergeConfigRemotes(top, gitCommonDir, base.Remotes, ours.Remotes, theirs.Remotes, virtual)
	if err != nil {
		return nil, err
	}
	out.Remotes = remotes
	return out, nil
}

func mergeConfigGroups(base, ours, theirs [][]string) [][]string {
	baseG, oursG, theirsG := groupSet(base), groupSet(ours), groupSet(theirs)
	mergedG := map[string][]string{}
	for k, v := range oursG {
		if baseG[k] != nil && theirsG[k] == nil {
			continue
		}
		mergedG[k] = v
	}
	for k, v := range theirsG {
		if baseG[k] != nil && oursG[k] == nil {
			continue
		}
		mergedG[k] = v
	}
	var out [][]string
	for _, v := range mergedG {
		out = append(out, v)
	}
	return out
}

func mergeConfigLabels(base, ours, theirs []string) []string {
	baseL, oursL, theirsL := strSet(base), strSet(ours), strSet(theirs)
	mergedL := map[string]bool{}
	for k := range oursL {
		if !baseL[k] || theirsL[k] {
			mergedL[k] = true
		}
	}
	for k := range theirsL {
		if !baseL[k] || oursL[k] {
			mergedL[k] = true
		}
	}
	return sortedKeys(mergedL)
}

func mergeConfigFields(base, ours, theirs, dst map[string]core.FieldDecl, virtual bool) error {
	allFields := map[string]bool{}
	for k := range base {
		allFields[k] = true
	}
	for k := range ours {
		allFields[k] = true
	}
	for k := range theirs {
		allFields[k] = true
	}
	for k := range allFields {
		bf, inB := base[k]
		of, inO := ours[k]
		tf, inT := theirs[k]
		oChanged := inO != inB || (inO && !reflect.DeepEqual(of, bf))
		tChanged := inT != inB || (inT && !reflect.DeepEqual(tf, bf))
		if !tChanged {
			if inO {
				dst[k] = of
			}
			continue
		}
		if !oChanged {
			if inT {
				dst[k] = tf
			}
			continue
		}
		if inO && inT && reflect.DeepEqual(of, tf) {
			dst[k] = of
		} else if (inO || inT) && !virtual {
			return fmt.Errorf("conflicting declarations for custom field %q", k)
		}
	}
	return nil
}

func mergeConfigRemotes(top, gitCommonDir string, base, ours, theirs []core.RemoteDecl, virtual bool) ([]core.RemoteDecl, error) {
	baseR, oursR, theirsR := remoteMap(base), remoteMap(ours), remoteMap(theirs)
	var allNames []string
	seenNames := map[string]bool{}
	for _, r := range append(append([]core.RemoteDecl(nil), ours...), theirs...) {
		if !seenNames[r.Name] {
			seenNames[r.Name] = true
			allNames = append(allNames, r.Name)
		}
	}
	var out []core.RemoteDecl
	for _, name := range allNames {
		merged, keep, err := mergeSingleRemote(top, gitCommonDir, name, baseR, oursR, theirsR)
		if err != nil {
			if virtual {
				continue
			}
			return nil, err
		}
		if keep {
			out = append(out, merged)
		}
	}
	return out, nil
}

func mergeSingleRemote(top, gitCommonDir, name string, baseR, oursR, theirsR map[string]core.RemoteDecl) (core.RemoteDecl, bool, error) {
	br, inB := baseR[name]
	or, inO := oursR[name]
	tr, inT := theirsR[name]
	oChanged := inO != inB || (inO && or != br)
	tChanged := inT != inB || (inT && tr != br)
	if !tChanged {
		return or, inO, nil
	}
	if !oChanged {
		return tr, inT, nil
	}
	if inO && inT && or == tr {
		return or, true, nil
	}
	if !inO && !inT {
		return core.RemoteDecl{}, false, nil
	}
	if inO && inT && or.URL == tr.URL {
		cacheDir := PartnerCacheDir(gitCommonDir, ResolvePartnerURL(top, or.URL))
		if gitx.IsAncestor(cacheDir, or.Commit, tr.Commit) {
			return tr, true, nil
		}
		if gitx.IsAncestor(cacheDir, tr.Commit, or.Commit) {
			return or, true, nil
		}
	}
	return core.RemoteDecl{}, false, fmt.Errorf("conflicting declarations for partner %q", name)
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

// MergeOptions supplies conflict decisions and commit metadata for ExecuteMerge.
type MergeOptions struct {
	Decisions     map[string]ConflictDecision
	TermDecisions map[string]TermConflictDecision
	CommitMsg     string
	Author        string
	Agent         string
	Now           time.Time
}

// ExecuteMerge applies a MergePlan (with decisions for all conflicts) and creates a Git merge commit
// (or fast-forwards if plan.FastForward).
// Ref: hwmttsnhmwzpspqw:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830, qgqsrhjssxnrjhkz:42eeaa3ee1d71a3d211205f72fff90de6e7bb3dcd6bf317be7787403b450e221, ggtwgzmmgqshyznz:e7c378229d797e1042354a7b4c71446008471be5d6b82565efee6b144ce72611, pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57, ptjrhvztzjxtrynx:7497891a1dc848b5b8df2b7165d0555239592b7292d8b90b26ccacc80a31a67e, nvtypphhwzkthjjy:07db53aff49482f73e3f052ccae27eacd6abec111a50b5658bea4c323045908f, vsjwkmmtxthjymxx:f068c4369f71a88f72ccc56556c9a4af403a96e5b20f2d6bc814e288342c4bf5, gvhnzxxrhgphpmsp:f4060299b911c4eef477123f14dfdb93b8eb25c771e42290c4f4b59917dec2ab, prynyqqjhgrhsgjg:a7b55bb44a377d3ce3f5193684247c4f7fc576bc1d3928fecd9f16f64977fa7e, hrqpxmvmsqjtyvkg:744cbcb7e03a402a148dc7806369ed624c9495ca5cb80d94c2fdf9041e086b5e, tthqkjhrgkpgrgww:d1f781534ddecd21dca9eaf5175887b40ad8e53c41a2bc1362df5a92abed2a21, pzwhgkwsxvmrynnr:5d2ce2f6d8a1461df7a0ba7a88c525e15b21067fe74d7fc38445992480d3577c
func ExecuteMerge(top, gitCommonDir string, plan *MergePlan, opts MergeOptions) (commit string, after *Repository, notices []Finding, err error) {
	if plan.UpToDate {
		r, rerr := Open(top)
		return "", r, nil, rerr
	}
	if plan.FastForward {
		return executeFastForwardMerge(top, gitCommonDir, plan)
	}
	if err := verifyMergeDecisions(plan, opts.Decisions, opts.TermDecisions); err != nil {
		return "", nil, nil, err
	}

	// Compute and validate the entire merge out-of-tree so a failed merge never
	// touches the working tree, index, or HEAD (vvmtmygnmxvgpqnq, gknnrshnyqtjqqkp, ggtwgzmmgqshyznz).
	stagingDir, err := stageAndValidateMergeFiles(top, gitCommonDir, plan, opts)
	if err != nil {
		return "", nil, nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort cleanup of temporary staging directory
		_ = os.RemoveAll(stagingDir)
	}()

	mergedTreeOID, err := computeNonShallMergedTree(top, plan.OursCommit, plan.TheirsCommit)
	if err != nil {
		return "", nil, nil, err
	}
	finalTreeOID, err := buildMergedCommitTree(top, mergedTreeOID, stagingDir)
	if err != nil {
		return "", nil, nil, err
	}

	dateStr := opts.Now.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
	commitEnv := []string{
		"SHALL_COMMIT=1",
		"GIT_AUTHOR_DATE=" + dateStr,
		"GIT_COMMITTER_DATE=" + dateStr,
	}
	newHeadOut, err := gitx.RunProtected(top, commitEnv, "commit-tree", finalTreeOID, "-p", plan.OursCommit, "-p", plan.TheirsCommit, "-m", opts.CommitMsg)
	if err != nil {
		return "", nil, nil, err
	}
	newHead := strings.TrimSpace(newHeadOut)

	hRep, herr := AnalyzeHistory(top, gitCommonDir, newHead, plan.BaseCommits...)
	if herr != nil {
		return "", nil, nil, herr
	}
	if len(hRep.Errors) > 0 {
		return "", nil, nil, &FindingsError{
			Message:  fmt.Sprintf("merge result is not sound: %s", hRep.Errors[0].Message),
			Findings: hRep.Errors,
		}
	}

	if err := fastForward(top, gitCommonDir, newHead); err != nil {
		return "", nil, nil, err
	}
	after, err = Open(top)
	if err != nil {
		return "", nil, nil, err
	}
	return newHead, after, append([]Finding(nil), plan.Notices...), nil
}

// fastForward moves the current branch and the files to commit, which was checked before.
func fastForward(top, gitCommonDir, commit string) error {
	lock, err := AcquireFileLock(gitCommonDir)
	if err != nil {
		return err
	}
	defer lock.Release()
	releaseSig := gitx.GuardSignals()
	defer releaseSig()
	if gitx.IsInterrupted() {
		return gitx.ErrInterrupted
	}
	_, err = gitx.RunProtected(top, []string{"SHALL_COMMIT=1"}, "merge", "--ff-only", commit)
	return err
}

func executeFastForwardMerge(top, gitCommonDir string, plan *MergePlan) (string, *Repository, []Finding, error) {
	if plan.TheirsRepo != nil {
		chk := plan.TheirsRepo.Check()
		if chk.HasBlockingErrors() {
			return "", nil, nil, &FindingsError{
				Message:  fmt.Sprintf("incoming commit has integrity errors: %s", chk.Errors[0].Message),
				Findings: chk.Errors,
			}
		}
	}
	hRep, herr := AnalyzeHistory(top, gitCommonDir, plan.TheirsCommit, plan.BaseCommits...)
	if herr != nil {
		return "", nil, nil, herr
	}
	if len(hRep.Errors) > 0 {
		return "", nil, nil, &FindingsError{
			Message:  fmt.Sprintf("incoming history is not sound: %s", hRep.Errors[0].Message),
			Findings: hRep.Errors,
		}
	}
	if err := fastForward(top, gitCommonDir, plan.TheirsCommit); err != nil {
		return "", nil, nil, err
	}
	after, err := Open(top)
	if err != nil {
		return "", nil, nil, err
	}
	return plan.TheirsCommit, after, plan.Notices, nil
}

func verifyMergeDecisions(plan *MergePlan, decisions map[string]ConflictDecision, termDecisions map[string]TermConflictDecision) error {
	for _, c := range plan.Conflicts {
		if _, ok := decisions[c.ID]; !ok {
			return fmt.Errorf("conflict on requirement %s has no decision", core.FormatReqID(c.ID))
		}
	}
	for _, tc := range plan.TermConflicts {
		if _, ok := termDecisions[tc.Hash]; !ok {
			return fmt.Errorf("conflict on term %q has no decision", tc.Mine.Term.Term)
		}
	}
	return nil
}

func stageAndValidateMergeFiles(top, gitCommonDir string, plan *MergePlan, opts MergeOptions) (string, error) {
	stagingDir, err := os.MkdirTemp("", "shall-merge-stage-*")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			//nolint:errcheck // best-effort cleanup on merge staging or validation failure
			_ = os.RemoveAll(stagingDir)
		}
	}()
	if err := writeMergedShallFiles(stagingDir, plan, opts.Decisions, opts.TermDecisions, opts.Author, opts.Agent, opts.Now); err != nil {
		return "", err
	}
	stagedRepo, err := LoadFromStore(&FSStore{Root: stagingDir}, top, gitCommonDir, false)
	if err != nil {
		return "", err
	}
	chk := stagedRepo.Check()
	if chk.HasBlockingErrors() {
		return "", &FindingsError{
			Message:  fmt.Sprintf("merge result has integrity errors: %s", chk.Errors[0].Message),
			Findings: chk.Errors,
		}
	}
	keep = true
	return stagingDir, nil
}

func computeNonShallMergedTree(top, oursCommit, theirsCommit string) (string, error) {
	mtOut, mtErr := gitx.Run(top, nil, "merge-tree", "--write-tree", "--name-only", oursCommit, theirsCommit)
	if mtErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(mtErr, &exitErr) || exitErr.ExitCode() != 1 {
			return "", mtErr
		}
	}
	mtLines := strings.Split(strings.TrimRight(mtOut, "\r\n"), "\n")
	if len(mtLines) == 0 || strings.TrimSpace(mtLines[0]) == "" {
		return "", fmt.Errorf("unexpected git merge-tree output")
	}
	mergedTreeOID := strings.TrimSpace(mtLines[0])
	if mtErr != nil {
		var nonShallConflicts []string
		for _, f := range mtLines[1:] {
			if f == "" {
				break
			}
			if !isShallPath(f) {
				nonShallConflicts = append(nonShallConflicts, f)
			}
		}
		if len(nonShallConflicts) > 0 {
			return "", fmt.Errorf("non-Shall file conflicts: %s", strings.Join(nonShallConflicts, ", "))
		}
	}
	return mergedTreeOID, nil
}

func buildMergedCommitTree(top, mergedTreeOID, stagingDir string) (string, error) {
	tmpIdxDir, err := os.MkdirTemp("", "shall-merge-idx-*")
	if err != nil {
		return "", err
	}
	defer func() {
		//nolint:errcheck // best-effort cleanup of temporary index directory
		_ = os.RemoveAll(tmpIdxDir)
	}()
	idxEnv := []string{"GIT_INDEX_FILE=" + filepath.Join(tmpIdxDir, "index")}

	if _, err := gitx.Run(top, idxEnv, "read-tree", mergedTreeOID); err != nil {
		return "", err
	}
	rmArgs := append([]string{"rm", "-f", "-r", "--cached", "--ignore-unmatch", "--"}, gitx.ShallPaths...)
	if _, err := gitx.Run(top, idxEnv, rmArgs...); err != nil {
		return "", err
	}
	absGitDirOut, err := gitx.Run(top, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	var existingShall []string
	for _, sp := range gitx.ShallPaths {
		if _, statErr := os.Stat(filepath.Join(stagingDir, sp)); statErr == nil {
			existingShall = append(existingShall, sp)
		}
	}
	if len(existingShall) > 0 {
		addArgs := append([]string{"--git-dir=" + strings.TrimSpace(absGitDirOut), "--work-tree=" + stagingDir, "add", "-A", "--"}, existingShall...)
		if _, err := gitx.Run(stagingDir, idxEnv, addArgs...); err != nil {
			return "", err
		}
	}
	finalTreeOut, err := gitx.Run(top, idxEnv, "write-tree")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(finalTreeOut), nil
}

// writeMergedGitattributes keeps the lines of both sides
// (swmqpkkrygqyrpyz:d0f0f96473a05da915cdbf2f8a5f7eb17813a3714da75f90f88f082f69847f4a).
func writeMergedGitattributes(top string, plan *MergePlan) error {
	ours, err := plan.OursRepo.Store.ReadFile(".gitattributes")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	theirs, err := plan.TheirsRepo.Store.ReadFile(".gitattributes")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.WriteFile(filepath.Join(top, ".gitattributes"), mergeLines(ours, theirs), 0644)
}

// mergeLines returns the lines of ours, followed by those that only theirs has, in their order.
func mergeLines(ours, theirs []byte) []byte {
	have := map[string]bool{}
	for line := range strings.Lines(string(ours)) {
		have[strings.TrimSuffix(line, "\n")] = true
	}
	out := string(ours)
	for line := range strings.Lines(string(theirs)) {
		line = strings.TrimSuffix(line, "\n")
		if have[line] {
			continue
		}
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += line + "\n"
	}
	return []byte(out)
}

func writeMergedShallFiles(top string, plan *MergePlan, decisions map[string]ConflictDecision, termDecisions map[string]TermConflictDecision, author, agent string, now time.Time) error {
	if err := writeMergedGitattributes(top, plan); err != nil {
		return err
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
		return fmt.Errorf("remove existing requirement dir %s: %w", core.FormatReqID(id), err)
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
		return "", fmt.Errorf("remove existing requirement dir %s: %w", core.FormatReqID(id), err)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return "", err
	}
	if err := copyConflictSideAssets(dst, id, oLR); err != nil {
		return "", err
	}
	if err := copyConflictSideAssets(dst, id, tLR); err != nil {
		return "", err
	}

	combinedLog, newVer, eid, err := buildConflictMergeLog(oLR, tLR, dec, author, agent, now)
	if err != nil {
		return "", err
	}

	namedEarlier := false
	for _, e := range combinedLog[:len(combinedLog)-1] {
		if e.Version == newVer {
			namedEarlier = true
			break
		}
	}
	if !namedEarlier {
		if err := os.Remove(filepath.Join(dst, "versions", newVer+".toml")); err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("remove redundant version file %s for %s: %w", newVer, core.FormatReqID(id), err)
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

func copyConflictSideAssets(dst, id string, lr *LoadedReq) error {
	if lr == nil {
		return nil
	}
	verDir := filepath.Join(dst, "versions")
	if err := os.MkdirAll(verDir, 0755); err != nil {
		return fmt.Errorf("create versions dir for %s: %w", core.FormatReqID(id), err)
	}
	for vh, vc := range lr.Versions {
		if err := os.WriteFile(filepath.Join(verDir, vh+".toml"), core.FormatContentTOML(&vc), 0644); err != nil {
			return fmt.Errorf("write version %s for %s: %w", vh, core.FormatReqID(id), err)
		}
	}
	entries, err := lr.Store.ListDir("requirements/" + id + "/attachments")
	if err != nil || len(entries) == 0 {
		return nil
	}
	attDir := filepath.Join(dst, "attachments")
	if err := os.MkdirAll(attDir, 0755); err != nil {
		return fmt.Errorf("create attachments dir for %s: %w", core.FormatReqID(id), err)
	}
	for _, e := range entries {
		b, err := lr.Store.ReadFile("requirements/" + id + "/attachments/" + e.Name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(attDir, e.Name), b, 0644); err != nil {
			return fmt.Errorf("write attachment %s for %s: %w", e.Name, core.FormatReqID(id), err)
		}
	}
	return nil
}

func buildConflictMergeLog(oLR, tLR *LoadedReq, dec ConflictDecision, author, agent string, now time.Time) ([]core.LogEntry, string, string, error) {
	var combinedLog []core.LogEntry
	seenLog := map[string]bool{}
	for _, e := range append(append([]core.LogEntry(nil), oLR.Log...), tLR.Log...) {
		if !seenLog[e.ID] {
			combinedLog = append(combinedLog, e)
			seenLog[e.ID] = true
		}
	}
	newVer, err := dec.Req.Content.Version()
	if err != nil {
		return nil, "", "", err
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
		return nil, "", "", err
	}
	mergeEntry.ID = eid
	return append(combinedLog, mergeEntry), newVer, eid, nil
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
		oLR := plan.OursRepo.Reqs[id]
		tLR := plan.TheirsRepo.Reqs[id]

		if dec, isConflict := decisions[id]; isConflict {
			dec.Req = keepFieldsOfCurrent(dec.Req, oLR.Req, plan.MergedConfig, plan.OursRepo.Config)
			eid, err := writeConflictRequirement(top, id, oLR, tLR, dec, author, agent, now)
			if err != nil {
				return nil, nil, err
			}
			indexEntries = append(indexEntries, core.IndexEntry{ID: id, Head: eid})
			mergedReqs[id] = dec.Req
			continue
		}

		chosen := chooseSide(oLR, tLR, plan.common[id])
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
		if req != nil {
			ensureReqDeclarationsInConfig(cfg, req, plan.OursRepo.Config, plan.TheirsRepo.Config)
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

func ensureReqDeclarationsInConfig(cfg *core.Config, req *core.Requirement, oursCfg, theirsCfg *core.Config) {
	if len(req.Group) > 0 && !cfg.HasGroup(req.Group) {
		for i := 1; i <= len(req.Group); i++ {
			if sub := req.Group[:i]; !cfg.HasGroup(sub) {
				cfg.Groups = append(cfg.Groups, append([]string(nil), sub...))
			}
		}
	}
	for _, l := range req.Labels {
		if !cfg.HasLabel(l) {
			cfg.Labels = append(cfg.Labels, l)
		}
	}
	ensureCustomFieldDecls(cfg, req.Custom, oursCfg, theirsCfg)
	ensureCustomFieldDecls(cfg, req.Content.Custom, oursCfg, theirsCfg)
}

func ensureCustomFieldDecls(cfg *core.Config, fields map[string]any, oursCfg, theirsCfg *core.Config) {
	for k := range fields {
		if _, ok := cfg.Fields[k]; ok {
			continue
		}
		if f, ok := oursCfg.Fields[k]; ok {
			cfg.Fields[k] = f
		} else if f, ok := theirsCfg.Fields[k]; ok {
			cfg.Fields[k] = f
		}
	}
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

// keepFieldsOfCurrent returns resolved with every field that the current branch has set. The merge
// entry follows the log of the current branch, so a field cannot disappear again. If the chosen
// state does not have it, it has the default there, and stays in the requirement with that value
// (xjpqgxnzhwspqvsr:1f3e774a4db4082fb7ac185bc573eedc2667b1a22626133d422729f89a85d089).
func keepFieldsOfCurrent(resolved, current *core.Requirement, cfgs ...*core.Config) *core.Requirement {
	out := resolved.Clone()
	for name := range current.Custom {
		if _, ok := out.Custom[name]; ok {
			continue
		}
		for _, cfg := range cfgs {
			if decl, ok := cfg.Fields[name]; ok {
				if out.Custom == nil {
					out.Custom = map[string]any{}
				}
				out.Custom[name] = decl.Default
				break
			}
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
