package repo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
)

// CommitSoundness summarizes the soundness of one commit in history.
type CommitSoundness struct {
	Commit          string
	Ignored         bool
	UnknownSpec     bool
	Sound           bool
	HasBlockingErrs bool
	MissingReqs     []string
	MissingEntries  map[string][]string // reqID -> missing log entry IDs
	MissingSnaps    []string
	MissingTerms    []string // term names whose file or log entries are missing (ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0, nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b)
	BadReqs         []string // requirement IDs with integrity errors in this commit (sjhzhjyx)
	BadTerms        []string // term names with integrity errors in this commit (xhxnnmhw)
}

// HistoryReport holds the full history evaluation from root (or stopCommit) up to headCommit.
type HistoryReport struct {
	Head     string
	Shallow  bool
	ByCommit map[string]*CommitSoundness
	Order    []string // topological order (oldest to newest)
	Errors   []Finding
	Notices  []Finding

	nearestSound map[string][]string
	inventories  map[string]*commitInventory
}

// CheckHistory examines the history leading to HEAD.
// Ref: ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0, gsknkjsjnxvrjvzm:c8d071339e00c3201dcf4884bd1e48ebf5274644e39b727b8b943226f9b5c9cb, gyxtyqzktgjyhqkn:14ed949984147bf38e5b8382c6cb6db64918d111f6986b12acc109728b73b7f4, mtxmnwqpnpjjnsmv:8697b62f77ebc53636ec96c6c074dba7accb31b88bcec620f08db3bf2e8e84a1, mypsknppsytrrmkn:151c2810adaa5cd7b96d088b7e1d6ed095ee71e5195c937669bc2773d2bd97b4, nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b, qptswzsmjnrmyvtr:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e, wrgjvpmpjmmjthtw:b7ad2c99d7a9ebc4cb59e625dce1dc92d727ce88e4411264eddc5073c9c56903
func (r *Repository) CheckHistory() (*CheckResult, error) {
	// the history of the state that was loaded, HEAD may have moved on since
	var head string
	if s, ok := r.Store.(*GitTreeStore); ok {
		head = s.Commit
	} else {
		h, err := gitx.HeadCommit(r.Root)
		if err != nil {
			return nil, err
		}
		head = h
	}
	rep, err := AnalyzeHistory(r.Root, r.GitCommonDir, head, "")
	if err != nil {
		return nil, err
	}
	return &CheckResult{
		Errors:  rep.Errors,
		Notices: rep.Notices,
	}, nil
}

type cachedReqDir struct {
	req         *core.Requirement
	version     string
	headID      string
	logEntryIDs map[string]bool
	logVerByID  map[string]string
	selfErr     bool
}

type cachedSnapDir struct {
	id      string
	refs    []core.SnapshotRef
	selfErr bool
}

type cachedTermFile struct {
	term          *core.Term
	extractedName string
	selfErr       bool
}

type cachedCfg struct {
	cfg         *core.Config
	unknownSpec bool
	err         bool
}

// AnalyzeHistory evaluates soundness of all commits reachable from headCommit
// (or from the base commits on, if any are given, including them).
// Uses a single persistent `git --no-replace-objects cat-file --batch` reader and
// caches per-requirement and per-snapshot validation by Git tree OID so unchanged
// subtrees are parsed and verified only once across the entire history.
type historyCommitNode struct {
	hash    string
	parents []string
}

type commitInventory struct {
	reqTrees           map[string]string
	logEntries         map[string]map[string]bool
	unreadableReqs     map[string]bool
	snapshots          map[string]string
	unreadableSnapDirs map[string]bool
	termBlobs          map[string]string
	termNames          map[string]string
	termEntries        map[string][]core.TermLogEntry
	unreadableTerms    map[string]bool
}

type historyAnalyzer struct {
	gitCommonDir   string
	batch          *gitx.BatchReader
	rep            *HistoryReport
	inScope        map[string]bool
	gaCache        map[string]bool
	cfgCache       map[string]*cachedCfg
	reqCache       map[string]*cachedReqDir
	snapCache      map[string]*cachedSnapDir
	termCache      map[string]*cachedTermFile
	partnerIDCache map[string]map[string]bool
	hasShall       map[string]bool
}

func AnalyzeHistory(gitDir, gitCommonDir, headCommit string, baseCommits ...string) (*HistoryReport, error) {
	rep := &HistoryReport{
		Head:     headCommit,
		ByCommit: make(map[string]*CommitSoundness),
		Shallow:  isShallowRepo(gitDir, gitCommonDir),

		nearestSound: map[string][]string{},
		inventories:  map[string]*commitInventory{},
	}

	nodes, inScope, err := collectHistoryNodes(gitDir, headCommit, baseCommits)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		rep.Order = append(rep.Order, n.hash)
	}

	batch, err := gitx.NewBatchReader(gitDir, headCommit)
	if err != nil {
		return nil, err
	}
	defer batch.Close()

	ha := &historyAnalyzer{
		gitCommonDir:   gitCommonDir,
		batch:          batch,
		rep:            rep,
		inScope:        inScope,
		gaCache:        map[string]bool{},
		cfgCache:       map[string]*cachedCfg{},
		reqCache:       map[string]*cachedReqDir{},
		snapCache:      map[string]*cachedSnapDir{},
		termCache:      map[string]*cachedTermFile{},
		partnerIDCache: map[string]map[string]bool{},
		hasShall:       map[string]bool{},
	}

	for _, node := range nodes {
		ha.evaluateCommit(node)
	}

	buildHistoryFindings(rep, headCommit)
	return rep, nil
}

func isShallowRepo(gitDir, gitCommonDir string) bool {
	if out, err := gitx.Run(gitDir, nil, "rev-parse", "--is-shallow-repository"); err == nil {
		if strings.TrimSpace(out) == "true" {
			return true
		}
	}
	if _, err := os.Stat(filepath.Join(gitCommonDir, "shallow")); err == nil {
		return true
	}
	return false
}

func collectHistoryNodes(gitDir, headCommit string, baseCommits []string) ([]historyCommitNode, map[string]bool, error) {
	args := []string{"--no-replace-objects", "rev-list", "--topo-order", "--reverse", "--parents", headCommit}
	for _, base := range baseCommits {
		// What leads to a base is left out. A base without parents keeps the whole history.
		if base == "" {
			continue
		}
		if _, err := gitx.Run(gitDir, nil, "--no-replace-objects", "rev-parse", "--verify", base+"^"); err == nil {
			args = append(args, "^"+base+"^")
		}
	}
	out, err := gitx.Run(gitDir, nil, args...)
	if err != nil {
		return nil, nil, err
	}
	var nodes []historyCommitNode
	inScope := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		c := fields[0]
		nodes = append(nodes, historyCommitNode{hash: c, parents: fields[1:]})
		inScope[c] = true
	}
	return nodes, inScope, nil
}

func (ha *historyAnalyzer) evaluateCommit(node historyCommitNode) {
	c := node.hash
	cs := &CommitSoundness{
		Commit:         c,
		MissingEntries: map[string][]string{},
	}
	ha.rep.ByCommit[c] = cs

	rootEntries, err := ha.batch.ReadTree(c + "^{tree}")
	if err != nil {
		cs.HasBlockingErrs = true
		return
	}
	rootMap := make(map[string]gitx.TreeEntry, len(rootEntries))
	for _, e := range rootEntries {
		rootMap[e.Name] = e
	}

	parentHasShall := false
	for _, p := range node.parents {
		if ha.hasShall[p] {
			parentHasShall = true
			break
		}
	}
	shallEntry, hasShallFile := rootMap["shall.toml"]
	if !parentHasShall && (!hasShallFile || shallEntry.IsDir) {
		cs.Ignored = true
		return
	}
	ha.hasShall[c] = true

	nsList := ha.collectNearestSoundAncestors(node.parents)
	ha.rep.nearestSound[c] = nsList

	hasErr := ha.checkCommitGitattributes(rootMap)

	cfg, cfgErr, unknownSpec := ha.checkCommitConfig(shallEntry, hasShallFile)
	if unknownSpec {
		cs.UnknownSpec = true
		cs.HasBlockingErrs = true
		return
	}
	if cfgErr {
		hasErr = true
	}

	inv := &commitInventory{
		reqTrees:           map[string]string{},
		logEntries:         map[string]map[string]bool{},
		unreadableReqs:     map[string]bool{},
		snapshots:          map[string]string{},
		unreadableSnapDirs: map[string]bool{},
		termBlobs:          map[string]string{},
		termNames:          map[string]string{},
		termEntries:        map[string][]core.TermLogEntry{},
		unreadableTerms:    map[string]bool{},
	}

	reqObjs, reqInfo, reqErr := ha.checkCommitRequirements(rootMap, cs, inv)
	if reqErr {
		hasErr = true
	}
	// the requirements that the errors of this commit concern
	concerned := map[string]bool{}
	for _, id := range cs.BadReqs {
		concerned[id] = true
	}
	if ha.checkCommitIndex(rootMap, reqInfo, concerned) {
		hasErr = true
	}
	if cfg != nil {
		for id, cr := range reqInfo {
			if cr.req != nil && !reqMatchesConfig(cr.req, cfg) {
				hasErr = true
				concerned[id] = true
			}
		}
	}
	if ha.checkCommitLinks(cfg, reqObjs, concerned) {
		hasErr = true
	}
	if ha.checkCommitSnapshots(rootMap, reqInfo, inv, concerned) {
		hasErr = true
	}
	cs.BadReqs = sortedKeys(concerned)
	if ha.checkCommitTerms(rootMap, cs, inv) {
		hasErr = true
	}

	cs.HasBlockingErrs = hasErr
	ha.rep.inventories[c] = inv

	ha.rep.checkMonotonicity(cs, nsList, inv)
	if !cs.HasBlockingErrs && len(cs.MissingReqs) == 0 && len(cs.MissingEntries) == 0 && len(cs.MissingSnaps) == 0 && len(cs.MissingTerms) == 0 {
		cs.Sound = true
	}
}

func (ha *historyAnalyzer) collectNearestSoundAncestors(parents []string) []string {
	nsSet := map[string]bool{}
	for _, p := range parents {
		if !ha.inScope[p] {
			continue
		}
		if pcs := ha.rep.ByCommit[p]; pcs != nil && pcs.Sound {
			nsSet[p] = true
		} else {
			for _, anc := range ha.rep.nearestSound[p] {
				nsSet[anc] = true
			}
		}
	}
	var nsList []string
	for a := range nsSet {
		nsList = append(nsList, a)
	}
	sort.Strings(nsList)
	return nsList
}

func (ha *historyAnalyzer) checkCommitGitattributes(rootMap map[string]gitx.TreeEntry) bool {
	gaEntry, ok := rootMap[".gitattributes"]
	if !ok || gaEntry.IsDir {
		return true
	}
	valid, cached := ha.gaCache[gaEntry.OID]
	if !cached {
		_, _, data, rerr := ha.batch.ReadObject(gaEntry.OID)
		valid = rerr == nil && core.CheckGitattributes(data) == nil
		ha.gaCache[gaEntry.OID] = valid
	}
	return !valid
}

func (ha *historyAnalyzer) checkCommitConfig(shallEntry gitx.TreeEntry, hasShallFile bool) (*core.Config, bool, bool) {
	if !hasShallFile || shallEntry.IsDir {
		return nil, true, false
	}
	cc, cached := ha.cfgCache[shallEntry.OID]
	if !cached {
		cc = &cachedCfg{}
		_, _, data, rerr := ha.batch.ReadObject(shallEntry.OID)
		if rerr != nil {
			cc.err = true
		} else {
			parsed, perr := core.ParseConfig(data)
			if perr != nil {
				var unk *core.UnknownSpecVersionError
				if errors.As(perr, &unk) {
					cc.unknownSpec = true
				}
				cc.err = true
			} else {
				cc.cfg = parsed
			}
		}
		ha.cfgCache[shallEntry.OID] = cc
	}
	if cc.unknownSpec {
		return nil, true, true
	}
	return cc.cfg, cc.err, false
}

func (ha *historyAnalyzer) checkCommitRequirements(rootMap map[string]gitx.TreeEntry, cs *CommitSoundness, inv *commitInventory) (map[string]*core.Requirement, map[string]*cachedReqDir, bool) {
	reqObjs := map[string]*core.Requirement{}
	reqInfo := map[string]*cachedReqDir{}
	reqDirEntry, exists := rootMap["requirements"]
	if !exists {
		return reqObjs, reqInfo, false
	}
	if !reqDirEntry.IsDir {
		return reqObjs, reqInfo, true
	}
	rEntries, rerr := ha.batch.ReadTree(reqDirEntry.OID)
	if rerr != nil {
		return reqObjs, reqInfo, true
	}
	hasErr := false
	badReqSet := map[string]bool{}
	for _, re := range rEntries {
		if !re.IsDir || !core.IsValidReqID(re.Name) {
			hasErr = true
			continue
		}
		id := re.Name
		inv.reqTrees[id] = re.OID
		cacheKey := id + ":" + re.OID
		cr, cached := ha.reqCache[cacheKey]
		if !cached {
			cr = validateReqDirBatch(ha.batch, id, re.OID)
			ha.reqCache[cacheKey] = cr
		}
		reqInfo[id] = cr
		if cr.selfErr {
			hasErr = true
			badReqSet[id] = true
		}
		if cr.req != nil {
			reqObjs[id] = cr.req
		}
		if cr.logEntryIDs != nil {
			inv.logEntries[id] = cr.logEntryIDs
		} else {
			inv.unreadableReqs[id] = true
		}
	}
	for id := range badReqSet {
		cs.BadReqs = append(cs.BadReqs, id)
	}
	sort.Strings(cs.BadReqs)
	return reqObjs, reqInfo, hasErr
}

func (ha *historyAnalyzer) checkCommitIndex(rootMap map[string]gitx.TreeEntry, reqInfo map[string]*cachedReqDir, concerned map[string]bool) bool {
	// a missing or unreadable index lacks every requirement
	all := func() bool {
		for id := range reqInfo {
			concerned[id] = true
		}
		return true
	}
	idxEntry, ok := rootMap["shall.index"]
	if !ok || idxEntry.IsDir {
		return all()
	}
	_, _, data, rerr := ha.batch.ReadObject(idxEntry.OID)
	if rerr != nil {
		return all()
	}
	idxEntries, ierr := core.ParseIndex(data)
	if ierr != nil {
		var bad *core.IndexError
		if errors.As(ierr, &bad) {
			for _, id := range bad.IDs {
				concerned[id] = true
			}
		}
		return true
	}
	hasErr := false
	listed := map[string]bool{}
	for _, ie := range idxEntries {
		listed[ie.ID] = true
		cr, exists := reqInfo[ie.ID]
		if !exists || (cr.headID != "" && cr.headID != ie.Head) {
			hasErr = true
			concerned[ie.ID] = true
		}
	}
	for id := range reqInfo {
		if !listed[id] {
			hasErr = true
			concerned[id] = true
		}
	}
	return hasErr
}

func (ha *historyAnalyzer) checkCommitLinks(cfg *core.Config, reqObjs map[string]*core.Requirement, concerned map[string]bool) bool {
	var partnerIDs map[string]bool
	if cfg != nil && len(cfg.Remotes) > 0 && ha.gitCommonDir != "" {
		partnerIDs = loadPartnerIDsCached(cfg.Remotes, ha.gitCommonDir, ha.partnerIDCache)
	}
	hasErr := false
	for id, req := range reqObjs {
		if badLinks(req.Links, reqObjs, partnerIDs) {
			hasErr = true
			concerned[id] = true
		}
	}
	for _, cycle := range findLinkCycles(reqObjs) {
		hasErr = true
		for _, id := range cycle {
			concerned[id] = true
		}
	}
	return hasErr
}

// badLinks reports whether links are not sorted, hold one twice or lead nowhere.
func badLinks(links []core.Link, reqObjs map[string]*core.Requirement, partnerIDs map[string]bool) bool {
	for i, l := range links {
		if i > 0 {
			prev := links[i-1]
			if l == prev || l.Type < prev.Type || (l.Type == prev.Type && l.Target < prev.Target) {
				return true
			}
		}
		if _, local := reqObjs[l.Target]; !local && !partnerIDs[l.Target] {
			return true
		}
	}
	return false
}

func (ha *historyAnalyzer) checkCommitSnapshots(rootMap map[string]gitx.TreeEntry, reqInfo map[string]*cachedReqDir, inv *commitInventory, concerned map[string]bool) bool {
	snapDirEntry, exists := rootMap["snapshots"]
	if !exists {
		return false
	}
	if !snapDirEntry.IsDir {
		return true
	}
	sEntries, serr := ha.batch.ReadTree(snapDirEntry.OID)
	if serr != nil {
		return true
	}
	hasErr := false
	for _, se := range sEntries {
		if !se.IsDir {
			hasErr = true
			continue
		}
		cacheKey := se.Name + ":" + se.OID
		csnap, cached := ha.snapCache[cacheKey]
		if !cached {
			csnap = validateSnapDirBatch(ha.batch, se.Name, se.OID)
			ha.snapCache[cacheKey] = csnap
		}
		if csnap.selfErr {
			hasErr = true
		}
		if csnap.id != "" {
			inv.snapshots[csnap.id] = se.Name
		} else {
			inv.unreadableSnapDirs[se.Name] = true
		}
		for _, ref := range csnap.refs {
			cr, ok := reqInfo[ref.ID]
			if ok && cr.logVerByID != nil {
				if v, ok := cr.logVerByID[ref.Head]; ok && v == ref.Version {
					continue
				}
			}
			hasErr = true
			concerned[ref.ID] = true
		}
	}
	return hasErr
}

func (ha *historyAnalyzer) checkCommitTerms(rootMap map[string]gitx.TreeEntry, cs *CommitSoundness, inv *commitInventory) bool {
	termsDirEntry, exists := rootMap["terms"]
	if !exists {
		return false
	}
	if !termsDirEntry.IsDir {
		return true
	}
	tEntries, terr := ha.batch.ReadTree(termsDirEntry.OID)
	if terr != nil {
		return true
	}
	hasErr := false
	badTermSet := map[string]bool{}
	activeClaimOwners := map[string][]string{}
	for _, te := range tEntries {
		if ha.checkSingleHistoryTerm(te, inv, badTermSet, activeClaimOwners) {
			hasErr = true
		}
	}
	for tn := range badTermSet {
		cs.BadTerms = append(cs.BadTerms, tn)
	}
	sort.Strings(cs.BadTerms)
	return hasErr
}

func (ha *historyAnalyzer) checkSingleHistoryTerm(te gitx.TreeEntry, inv *commitInventory, badTermSet map[string]bool, activeClaimOwners map[string][]string) bool {
	if te.IsDir || !strings.HasSuffix(te.Name, ".toml") {
		return true
	}
	h := strings.TrimSuffix(te.Name, ".toml")
	validHashName := core.IsValidHash(h)
	ct := ha.loadCachedTermFile(h, te.OID, validHashName)

	hasErr := !validHashName
	if ct.selfErr {
		hasErr = true
		if ct.term != nil {
			badTermSet[ct.term.Term] = true
		} else if ct.extractedName != "" {
			badTermSet[ct.extractedName] = true
		}
	}
	if ct.term == nil {
		inv.unreadableTerms[h] = true
		return hasErr
	}

	realHash := core.TermHash(ct.term.Term)
	inv.termBlobs[realHash] = te.OID
	inv.termNames[realHash] = ct.term.Term
	inv.termEntries[realHash] = ct.term.Entries
	if ct.term.Status == core.TermStatusActive {
		if recordHistoryTermClaim(ct.term.Term, core.TermLower(ct.term.Term), activeClaimOwners, badTermSet) {
			hasErr = true
		}
		if ct.term.Abbreviation != "" {
			if recordHistoryTermClaim(ct.term.Term, core.TermLower(ct.term.Abbreviation), activeClaimOwners, badTermSet) {
				hasErr = true
			}
		}
	}
	return hasErr
}

func (ha *historyAnalyzer) loadCachedTermFile(h, oid string, validHashName bool) *cachedTermFile {
	cacheKey := h + ":" + oid
	if ct, cached := ha.termCache[cacheKey]; cached {
		return ct
	}
	ct := &cachedTermFile{}
	_, _, data, rerr := ha.batch.ReadObject(oid)
	if rerr != nil {
		ct.selfErr = true
	} else if parsed, perr := core.ParseTerm(data); perr != nil {
		ct.selfErr = true
		ct.extractedName = core.ExtractTermName(data)
	} else {
		ct.term = parsed
		if !validHashName || core.TermHash(parsed.Term) != h || parsed.LastEntryMatchesState() != nil {
			ct.selfErr = true
		}
	}
	ha.termCache[cacheKey] = ct
	return ct
}

func recordHistoryTermClaim(termName, key string, activeClaimOwners map[string][]string, badTermSet map[string]bool) bool {
	activeClaimOwners[key] = append(activeClaimOwners[key], termName)
	if len(activeClaimOwners[key]) <= 1 {
		return false
	}
	for _, owner := range activeClaimOwners[key] {
		badTermSet[owner] = true
	}
	return true
}

// checkMonotonicity records in cs what inv lacks of the sound commits in nsList.
func (rep *HistoryReport) checkMonotonicity(cs *CommitSoundness, nsList []string, inv *commitInventory) {
	missingReqSet := map[string]bool{}
	missingEntrySet := map[string]map[string]bool{}
	missingSnapSet := map[string]bool{}
	missingTermSet := map[string]bool{}

	for _, anc := range nsList {
		ancInv := rep.inventories[anc]
		if ancInv == nil {
			continue
		}
		checkAncestorReqsMonotonicity(ancInv, inv, missingReqSet, missingEntrySet)
		for sid, ancDir := range ancInv.snapshots {
			if _, ok := inv.snapshots[sid]; !ok && !inv.unreadableSnapDirs[ancDir] {
				missingSnapSet[sid] = true
			}
		}
		checkAncestorTermsMonotonicity(ancInv, inv, missingTermSet)
	}

	cs.MissingReqs = sortedKeys(missingReqSet)
	for id, em := range missingEntrySet {
		cs.MissingEntries[id] = sortedKeys(em)
	}
	cs.MissingSnaps = sortedKeys(missingSnapSet)
	cs.MissingTerms = sortedKeys(missingTermSet)
}

func checkAncestorReqsMonotonicity(ancInv, inv *commitInventory, missingReqSet map[string]bool, missingEntrySet map[string]map[string]bool) {
	for reqID, ancTreeOID := range ancInv.reqTrees {
		if curTreeOID, ok := inv.reqTrees[reqID]; ok && curTreeOID == ancTreeOID {
			continue
		}
		if inv.unreadableReqs[reqID] {
			continue
		}
		curEntries, ok := inv.logEntries[reqID]
		if !ok {
			missingReqSet[reqID] = true
			continue
		}
		for eid := range ancInv.logEntries[reqID] {
			if !curEntries[eid] {
				if missingEntrySet[reqID] == nil {
					missingEntrySet[reqID] = map[string]bool{}
				}
				missingEntrySet[reqID][eid] = true
			}
		}
	}
}

func checkAncestorTermsMonotonicity(ancInv, inv *commitInventory, missingTermSet map[string]bool) {
	for th, ancBlobOID := range ancInv.termBlobs {
		if curBlobOID, ok := inv.termBlobs[th]; ok && curBlobOID == ancBlobOID {
			continue
		}
		if inv.unreadableTerms[th] {
			continue
		}
		curTermEntries, ok := inv.termEntries[th]
		if !ok {
			missingTermSet[ancInv.termNames[th]] = true
			continue
		}
		for _, ancE := range ancInv.termEntries[th] {
			if !termEntriesContain(curTermEntries, ancE) {
				missingTermSet[ancInv.termNames[th]] = true
				break
			}
		}
	}
}

func termEntriesContain(entries []core.TermLogEntry, target core.TermLogEntry) bool {
	for _, curE := range entries {
		if target.Equal(curE) {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func buildHistoryFindings(rep *HistoryReport, headCommit string) {
	if rep.Shallow {
		rep.Notices = append(rep.Notices, Finding{
			Code:    "history-incomplete",
			Message: "repository history is shallow and could only be examined up to the shallow boundary",
			IDs:     []string{},
		})
	}

	headCS := rep.ByCommit[headCommit]
	if headCS == nil || headCS.Ignored {
		return
	}
	if !headCS.Sound {
		if f := buildUnsoundHeadFinding(headCS); f != nil {
			rep.Errors = append(rep.Errors, *f)
		}
		return
	}
	if n := buildRepairedHistoryNotice(rep, headCommit); n != nil {
		rep.Notices = append(rep.Notices, *n)
	}
}

// MissingAfterRestore says what a new commit on top of Head would lack if it brought back the
// Shall files of target, or "" if it would be sound. It is the rule of CheckHistory
// (ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0), target
// has to be a sound commit of the report.
func (rep *HistoryReport) MissingAfterRestore(target string) string {
	before := rep.nearestSound[rep.Head]
	if cs := rep.ByCommit[rep.Head]; cs != nil && cs.Sound {
		before = []string{rep.Head}
	}
	cs := &CommitSoundness{MissingEntries: map[string][]string{}}
	rep.checkMonotonicity(cs, before, rep.inventories[target])
	text, _ := describeMissing(cs)
	return text
}

// describeMissing puts what a commit lacks into words and collects the requirements concerned.
func describeMissing(cs *CommitSoundness) (string, map[string]bool) {
	var parts []string
	idSet := map[string]bool{}
	if len(cs.MissingReqs) > 0 {
		parts = append(parts, fmt.Sprintf("missing requirements: %s", strings.Join(formatReqIDs(cs.MissingReqs), ", ")))
		for _, id := range cs.MissingReqs {
			idSet[id] = true
		}
	}
	if len(cs.MissingEntries) > 0 {
		rids := make([]string, 0, len(cs.MissingEntries))
		for id := range cs.MissingEntries {
			rids = append(rids, id)
			idSet[id] = true
		}
		sort.Strings(rids)
		eParts := make([]string, 0, len(rids))
		for _, id := range rids {
			eParts = append(eParts, fmt.Sprintf("%s (%s)", core.FormatReqID(id), strings.Join(cs.MissingEntries[id], ", ")))
		}
		parts = append(parts, fmt.Sprintf("missing log entries: %s", strings.Join(eParts, "; ")))
	}
	if len(cs.MissingSnaps) > 0 {
		parts = append(parts, fmt.Sprintf("missing snapshots: %s", strings.Join(cs.MissingSnaps, ", ")))
	}
	if len(cs.MissingTerms) > 0 {
		parts = append(parts, fmt.Sprintf("missing terms or term log entries: %s", strings.Join(cs.MissingTerms, ", ")))
	}
	return strings.Join(parts, "; "), idSet
}

func buildUnsoundHeadFinding(headCS *CommitSoundness) *Finding {
	text, idSet := describeMissing(headCS)
	if text == "" {
		return nil
	}
	ids := sortedKeys(idSet)
	if ids == nil {
		ids = []string{}
	}
	return &Finding{
		Code:    "history",
		Message: "current commit is not sound: " + text,
		IDs:     ids,
		Terms:   headCS.MissingTerms,
	}
}

func buildRepairedHistoryNotice(rep *HistoryReport, headCommit string) *Finding {
	earlierUnsound := false
	repairedIDSet := map[string]bool{}
	repairedTermSet := map[string]bool{}
	for _, c := range rep.Order {
		if c == headCommit {
			continue
		}
		cs := rep.ByCommit[c]
		if cs == nil || cs.Ignored || cs.Sound {
			continue
		}
		earlierUnsound = true
		for _, id := range cs.MissingReqs {
			repairedIDSet[id] = true
		}
		for id := range cs.MissingEntries {
			repairedIDSet[id] = true
		}
		for _, id := range cs.BadReqs {
			repairedIDSet[id] = true
		}
		for _, tn := range cs.MissingTerms {
			repairedTermSet[tn] = true
		}
		for _, tn := range cs.BadTerms {
			repairedTermSet[tn] = true
		}
	}
	if !earlierUnsound {
		return nil
	}
	repairedIDs := sortedKeys(repairedIDSet)
	if repairedIDs == nil {
		repairedIDs = []string{}
	}
	return &Finding{
		Code:    "history-repaired",
		Message: "an earlier commit was not sound, but the current commit is sound",
		IDs:     repairedIDs,
		Terms:   sortedKeys(repairedTermSet),
	}
}

func validateReqDirBatch(batch *gitx.BatchReader, id, treeOID string) *cachedReqDir {
	res := &cachedReqDir{}
	entries, err := batch.ReadTree(treeOID)
	if err != nil {
		res.selfErr = true
		return res
	}
	byName := classifyReqDirEntries(entries, res)
	validateReqFileBatch(batch, id, byName, res)

	namedVersions := map[string]bool{}
	referencedAtts := map[string]bool{}
	if res.req != nil {
		for _, a := range res.req.Attachments {
			referencedAtts[a.Hash] = true
		}
		for _, a := range res.req.Content.Attachments {
			referencedAtts[a.Hash] = true
		}
	}

	validateReqLogBatch(batch, byName, res, namedVersions, referencedAtts)
	validateReqVersionsBatch(batch, byName, res, namedVersions, referencedAtts)
	validateReqAttachmentsBatch(batch, byName, res, referencedAtts)
	return res
}

func classifyReqDirEntries(entries []gitx.TreeEntry, res *cachedReqDir) map[string]gitx.TreeEntry {
	byName := make(map[string]gitx.TreeEntry, len(entries))
	for _, e := range entries {
		byName[e.Name] = e
		switch e.Name {
		case "requirement.toml", "log.toml":
			if e.IsDir {
				res.selfErr = true
			}
		case "versions", "attachments":
			if !e.IsDir {
				res.selfErr = true
			}
		default:
			res.selfErr = true
		}
	}
	return byName
}

func validateReqFileBatch(batch *gitx.BatchReader, id string, byName map[string]gitx.TreeEntry, res *cachedReqDir) {
	re, ok := byName["requirement.toml"]
	if !ok || re.IsDir {
		res.selfErr = true
		return
	}
	_, _, data, rerr := batch.ReadObject(re.OID)
	if rerr != nil {
		res.selfErr = true
		return
	}
	req, perr := core.ParseRequirement(data)
	if perr != nil || req.ID != id {
		res.selfErr = true
		return
	}
	res.req = req
	v, verr := req.Content.Version()
	if verr != nil {
		res.selfErr = true
		return
	}
	res.version = v
}

func validateReqLogBatch(batch *gitx.BatchReader, byName map[string]gitx.TreeEntry, res *cachedReqDir, namedVersions, referencedAtts map[string]bool) {
	le, ok := byName["log.toml"]
	if !ok || le.IsDir {
		res.selfErr = true
		return
	}
	_, _, data, rerr := batch.ReadObject(le.OID)
	if rerr != nil {
		res.selfErr = true
		return
	}
	logEntries, lerr := core.ParseLog(data)
	if lerr != nil {
		res.selfErr = true
		return
	}
	res.logEntryIDs = make(map[string]bool, len(logEntries))
	res.logVerByID = make(map[string]string, len(logEntries))
	for _, e := range logEntries {
		res.logEntryIDs[e.ID] = true
		res.logVerByID[e.ID] = e.Version
		namedVersions[e.Version] = true
		if aRaw, ok := e.Set["attachment"]; ok {
			for _, a := range aRaw.([]core.Attachment) {
				referencedAtts[a.Hash] = true
			}
		}
		if cid, cerr := e.ComputeID(); cerr != nil || cid != e.ID {
			res.selfErr = true
		}
	}
	if serr := core.ValidateLogStructure(logEntries); serr != nil {
		res.selfErr = true
		return
	}
	res.headID = logEntries[len(logEntries)-1].ID
	states, rerr := core.ReplayAllEntries(logEntries)
	if rerr != nil {
		res.selfErr = true
		return
	}
	if res.req != nil && res.version != "" {
		if merr := core.StatesMatchRequirement(states[res.headID], res.req, res.version); merr != nil {
			res.selfErr = true
		}
	}
}

func validateReqVersionsBatch(batch *gitx.BatchReader, byName map[string]gitx.TreeEntry, res *cachedReqDir, namedVersions, referencedAtts map[string]bool) {
	existingVers := map[string]bool{}
	if ve, ok := byName["versions"]; ok && ve.IsDir {
		vEntries, verr := batch.ReadTree(ve.OID)
		if verr != nil {
			res.selfErr = true
		} else {
			for _, v := range vEntries {
				validateSingleVerEntryBatch(batch, v, res, namedVersions, existingVers, referencedAtts)
			}
		}
	}
	for v := range namedVersions {
		if v != res.version && !existingVers[v] {
			res.selfErr = true
		}
	}
}

func validateSingleVerEntryBatch(batch *gitx.BatchReader, v gitx.TreeEntry, res *cachedReqDir, namedVersions, existingVers, referencedAtts map[string]bool) {
	if v.IsDir || !strings.HasSuffix(v.Name, ".toml") {
		res.selfErr = true
		return
	}
	h := strings.TrimSuffix(v.Name, ".toml")
	if !core.IsValidHash(h) || !namedVersions[h] {
		res.selfErr = true
		return
	}
	existingVers[h] = true
	_, _, data, rerr := batch.ReadObject(v.OID)
	if rerr != nil {
		res.selfErr = true
		return
	}
	vc, perr := core.ParseVersionFile(data)
	if perr != nil {
		res.selfErr = true
		return
	}
	if cv, cerr := vc.Version(); cerr != nil || cv != h {
		res.selfErr = true
	}
	for _, a := range vc.Attachments {
		referencedAtts[a.Hash] = true
	}
}

func validateReqAttachmentsBatch(batch *gitx.BatchReader, byName map[string]gitx.TreeEntry, res *cachedReqDir, referencedAtts map[string]bool) {
	existingAtts := map[string]bool{}
	if ae, ok := byName["attachments"]; ok && ae.IsDir {
		aEntries, aerr := batch.ReadTree(ae.OID)
		if aerr != nil {
			res.selfErr = true
		} else {
			for _, a := range aEntries {
				if a.IsDir || !core.IsValidHash(a.Name) || !referencedAtts[a.Name] {
					res.selfErr = true
					continue
				}
				existingAtts[a.Name] = true
				_, _, data, rerr := batch.ReadObject(a.OID)
				if rerr != nil || core.SHA256Bytes(data) != a.Name {
					res.selfErr = true
				}
			}
		}
	}
	for h := range referencedAtts {
		if !existingAtts[h] {
			res.selfErr = true
		}
	}
}

func validateSnapDirBatch(batch *gitx.BatchReader, dirName, treeOID string) *cachedSnapDir {
	res := &cachedSnapDir{}
	entries, err := batch.ReadTree(treeOID)
	if err != nil {
		res.selfErr = true
		return res
	}
	byName := make(map[string]gitx.TreeEntry, len(entries))
	for _, e := range entries {
		byName[e.Name] = e
		switch e.Name {
		case "meta.toml", "refs.txt", "shall.toml":
			if e.IsDir {
				res.selfErr = true
			}
		default:
			res.selfErr = true
		}
	}

	me, ok := byName["meta.toml"]
	if !ok || me.IsDir {
		res.selfErr = true
		return res
	}
	_, _, metaData, err := batch.ReadObject(me.OID)
	if err != nil {
		res.selfErr = true
		return res
	}
	meta, err := core.ParseSnapshotMeta(metaData)
	if err != nil {
		res.selfErr = true
		return res
	}
	res.id = meta.ID
	if cid, cerr := meta.ComputeID(); cerr != nil || cid != meta.ID || meta.DirName() != dirName {
		res.selfErr = true
	}

	re, ok := byName["refs.txt"]
	if !ok || re.IsDir {
		res.selfErr = true
	} else if _, _, refsData, rerr := batch.ReadObject(re.OID); rerr != nil || core.SHA256Bytes(refsData) != meta.Refs {
		res.selfErr = true
	} else if refs, perr := core.ParseSnapshotRefs(refsData); perr != nil {
		res.selfErr = true
	} else {
		res.refs = refs
	}

	ce, ok := byName["shall.toml"]
	if !ok || ce.IsDir {
		res.selfErr = true
	} else if _, _, cfgData, cerr := batch.ReadObject(ce.OID); cerr != nil || core.SHA256Bytes(cfgData) != meta.Config {
		res.selfErr = true
	} else if _, perr := core.ParseConfig(cfgData); perr != nil {
		res.selfErr = true
	}

	return res
}

func reqMatchesConfig(req *core.Requirement, cfg *core.Config) bool {
	if len(req.Group) > 0 && !cfg.HasGroup(req.Group) {
		return false
	}
	for _, l := range req.Labels {
		if !cfg.HasLabel(l) {
			return false
		}
	}
	for k, v := range req.Custom {
		decl, ok := cfg.Fields[k]
		if !ok || decl.Content || core.ValidateFieldValue(decl.Type, v) != nil {
			return false
		}
	}
	for k, v := range req.Content.Custom {
		decl, ok := cfg.Fields[k]
		if !ok || !decl.Content || core.ValidateFieldValue(decl.Type, v) != nil {
			return false
		}
	}
	return true
}

func loadPartnerIDsCached(remotes []core.RemoteDecl, gitCommonDir string, cache map[string]map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, rem := range remotes {
		key := rem.URL + "@" + rem.Commit
		ids, ok := cache[key]
		if !ok {
			ids = map[string]bool{}
			resolved := ResolvePartnerURL("", rem.URL)
			cacheDir := PartnerCacheDir(gitCommonDir, resolved)
			if pRepo, err := OpenAtCommit(cacheDir, rem.Commit, gitCommonDir); err == nil {
				for id := range pRepo.Reqs {
					ids[id] = true
				}
				for id := range pRepo.PartnerReqs {
					ids[id] = true
				}
			}
			cache[key] = ids
		}
		for id := range ids {
			out[id] = true
		}
	}
	return out
}
