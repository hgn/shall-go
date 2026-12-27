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
}

// CheckHistory examines the history leading to HEAD.
// Ref: ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0, gsknkjsjnxvrjvzm:c8d071339e00c3201dcf4884bd1e48ebf5274644e39b727b8b943226f9b5c9cb, gyxtyqzktgjyhqkn:14ed949984147bf38e5b8382c6cb6db64918d111f6986b12acc109728b73b7f4, mtxmnwqpnpjjnsmv:8697b62f77ebc53636ec96c6c074dba7accb31b88bcec620f08db3bf2e8e84a1, mypsknppsytrrmkn:151c2810adaa5cd7b96d088b7e1d6ed095ee71e5195c937669bc2773d2bd97b4, nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b, qptswzsmjnrmyvtr:a908c56830732e487f3e8dd9eafac6b254e162a134daf043e240fc968cf7fe7e, wrgjvpmpjmmjthtw:b7ad2c99d7a9ebc4cb59e625dce1dc92d727ce88e4411264eddc5073c9c56903
func (r *Repository) CheckHistory() (*CheckResult, error) {
	head, err := gitx.HeadCommit(r.Root)
	if err != nil {
		return nil, err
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
// (or from baseCommit..headCommit if baseCommit != "", including baseCommit itself).
// Uses a single persistent `git --no-replace-objects cat-file --batch` reader and
// caches per-requirement and per-snapshot validation by Git tree OID so unchanged
// subtrees are parsed and verified only once across the entire history.
func AnalyzeHistory(gitDir, gitCommonDir, headCommit, baseCommit string) (*HistoryReport, error) {
	rep := &HistoryReport{
		Head:     headCommit,
		ByCommit: make(map[string]*CommitSoundness),
	}

	// Check if shallow repository (mypsknppsytrrmkn:151c2810adaa5cd7b96d088b7e1d6ed095ee71e5195c937669bc2773d2bd97b4)
	if out, err := gitx.Run(gitDir, nil, "rev-parse", "--is-shallow-repository"); err == nil {
		if strings.TrimSpace(out) == "true" {
			rep.Shallow = true
		}
	}
	if _, err := os.Stat(filepath.Join(gitCommonDir, "shallow")); err == nil {
		rep.Shallow = true
	}

	revRange := headCommit
	if baseCommit != "" {
		revRange = baseCommit + "^.." + headCommit
		if _, err := gitx.Run(gitDir, nil, "--no-replace-objects", "rev-parse", "--verify", baseCommit+"^"); err != nil {
			revRange = headCommit
		}
	}

	out, err := gitx.Run(gitDir, nil, "--no-replace-objects", "rev-list", "--topo-order", "--reverse", "--parents", revRange)
	if err != nil {
		return nil, err
	}

	type commitNode struct {
		hash    string
		parents []string
	}
	var nodes []commitNode
	inScope := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		c := fields[0]
		nodes = append(nodes, commitNode{hash: c, parents: fields[1:]})
		inScope[c] = true
		rep.Order = append(rep.Order, c)
	}

	batch, err := gitx.NewBatchReader(gitDir, headCommit)
	if err != nil {
		return nil, err
	}
	defer batch.Close()

	// Cross-commit caches keyed by Git object OID
	gaCache := map[string]bool{}                   // blobOID -> valid
	cfgCache := map[string]*cachedCfg{}            // blobOID -> parsed config
	reqCache := map[string]*cachedReqDir{}         // id + ":" + treeOID -> parsed & self-checked req
	snapCache := map[string]*cachedSnapDir{}       // dirName + ":" + treeOID -> parsed & self-checked snap
	termCache := map[string]*cachedTermFile{}      // filename + ":" + blobOID -> parsed & self-checked term
	partnerIDCache := map[string]map[string]bool{} // partnerKey -> set of req IDs

	type commitInventory struct {
		reqTrees           map[string]string              // reqID -> treeOID (fast equality skip!)
		logEntries         map[string]map[string]bool     // reqID -> set of log entry IDs
		unreadableReqs     map[string]bool                // reqID exists in commit but log failed to parse (mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761)
		snapshots          map[string]string              // snapshot ID -> dirName
		unreadableSnapDirs map[string]bool                // snapshot dir exists in commit but meta failed to parse (mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761)
		termBlobs          map[string]string              // termHash -> blobOID (fast equality skip!)
		termNames          map[string]string              // termHash -> term spelling
		termEntries        map[string][]core.TermLogEntry // termHash -> log entries
		unreadableTerms    map[string]bool                // termHash file exists in commit but failed to parse (mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761)
	}

	hasShall := map[string]bool{}
	nearestSound := map[string][]string{}
	inventories := map[string]*commitInventory{}

	for _, node := range nodes {
		c := node.hash
		cs := &CommitSoundness{
			Commit:         c,
			MissingEntries: map[string][]string{},
		}
		rep.ByCommit[c] = cs

		rootEntries, err := batch.ReadTree(c + "^{tree}")
		if err != nil {
			cs.HasBlockingErrs = true
			continue
		}
		rootMap := make(map[string]gitx.TreeEntry, len(rootEntries))
		for _, e := range rootEntries {
			rootMap[e.Name] = e
		}

		// Determine if c or any ancestor has shall.toml (gyxtyqzktgjyhqkn:14ed949984147bf38e5b8382c6cb6db64918d111f6986b12acc109728b73b7f4)
		parentHasShall := false
		for _, p := range node.parents {
			if hasShall[p] {
				parentHasShall = true
				break
			}
		}
		shallEntry, hasShallFile := rootMap["shall.toml"]
		if !parentHasShall && (!hasShallFile || shallEntry.IsDir) {
			cs.Ignored = true
			continue
		}
		hasShall[c] = true

		// Gather nearest sound ancestors (gsknkjsjnxvrjvzm:c8d071339e00c3201dcf4884bd1e48ebf5274644e39b727b8b943226f9b5c9cb)
		nsSet := map[string]bool{}
		for _, p := range node.parents {
			if !inScope[p] {
				continue
			}
			if pcs := rep.ByCommit[p]; pcs != nil && pcs.Sound {
				nsSet[p] = true
			} else {
				for _, anc := range nearestSound[p] {
					nsSet[anc] = true
				}
			}
		}
		var nsList []string
		for a := range nsSet {
			nsList = append(nsList, a)
		}
		sort.Strings(nsList)
		nearestSound[c] = nsList

		hasErr := false

		// 1. Check .gitattributes (cached by blob OID)
		gaEntry, ok := rootMap[".gitattributes"]
		if !ok || gaEntry.IsDir {
			hasErr = true
		} else {
			valid, cached := gaCache[gaEntry.OID]
			if !cached {
				_, _, data, rerr := batch.ReadObject(gaEntry.OID)
				valid = rerr == nil && core.CheckGitattributes(data) == nil
				gaCache[gaEntry.OID] = valid
			}
			if !valid {
				hasErr = true
			}
		}

		// 2. Check shall.toml (cached by blob OID)
		var cfg *core.Config
		if !hasShallFile || shallEntry.IsDir {
			hasErr = true
		} else {
			cc, cached := cfgCache[shallEntry.OID]
			if !cached {
				cc = &cachedCfg{}
				_, _, data, rerr := batch.ReadObject(shallEntry.OID)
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
				cfgCache[shallEntry.OID] = cc
			}
			if cc.unknownSpec {
				cs.UnknownSpec = true
				cs.HasBlockingErrs = true
				continue
			}
			if cc.err {
				hasErr = true
			} else {
				cfg = cc.cfg
			}
		}

		// 3. Read requirements/ tree
		reqObjs := map[string]*core.Requirement{}
		reqInfo := map[string]*cachedReqDir{}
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

		if reqDirEntry, exists := rootMap["requirements"]; exists {
			if !reqDirEntry.IsDir {
				hasErr = true
			} else if rEntries, rerr := batch.ReadTree(reqDirEntry.OID); rerr != nil {
				hasErr = true
			} else {
				badReqSet := map[string]bool{}
				for _, re := range rEntries {
					if !re.IsDir || !core.IsValidReqID(re.Name) {
						hasErr = true
						continue
					}
					id := re.Name
					inv.reqTrees[id] = re.OID
					cacheKey := id + ":" + re.OID
					cr, cached := reqCache[cacheKey]
					if !cached {
						cr = validateReqDirBatch(batch, id, re.OID)
						reqCache[cacheKey] = cr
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
			}
		}

		// 4. Check shall.index
		idxEntry, ok := rootMap["shall.index"]
		if !ok || idxEntry.IsDir {
			hasErr = true
		} else {
			_, _, data, rerr := batch.ReadObject(idxEntry.OID)
			if rerr != nil {
				hasErr = true
			} else if idxEntries, ierr := core.ParseIndex(data); ierr != nil {
				hasErr = true
			} else if len(idxEntries) != len(reqInfo) {
				hasErr = true
			} else {
				for _, ie := range idxEntries {
					cr, exists := reqInfo[ie.ID]
					if !exists || (cr.headID != "" && cr.headID != ie.Head) {
						hasErr = true
						break
					}
				}
			}
		}

		// 5. Check undeclared groups/labels/custom fields against cfg
		if !hasErr && cfg != nil {
			for _, cr := range reqInfo {
				if cr.req == nil {
					continue
				}
				if !reqMatchesConfig(cr.req, cfg) {
					hasErr = true
					break
				}
			}
		}

		// 6. Check links (duplicates, sorting, targets, cycles)
		if !hasErr {
			var partnerIDs map[string]bool
			if cfg != nil && len(cfg.Remotes) > 0 && gitCommonDir != "" {
				partnerIDs = loadPartnerIDsCached(cfg.Remotes, gitCommonDir, partnerIDCache)
			}
			for _, req := range reqObjs {
				seenL := map[core.Link]bool{}
				for i, l := range req.Links {
					if seenL[l] {
						hasErr = true
						break
					}
					seenL[l] = true
					if i > 0 {
						prev := req.Links[i-1]
						if l.Type < prev.Type || (l.Type == prev.Type && l.Target < prev.Target) {
							hasErr = true
							break
						}
					}
					if _, localOK := reqObjs[l.Target]; !localOK {
						if partnerIDs == nil || !partnerIDs[l.Target] {
							hasErr = true
							break
						}
					}
				}
				if hasErr {
					break
				}
			}
			if !hasErr && len(findLinkCycles(reqObjs)) > 0 {
				hasErr = true
			}
		}

		// 7. Check snapshots/
		if snapDirEntry, exists := rootMap["snapshots"]; exists {
			if !snapDirEntry.IsDir {
				hasErr = true
			} else if sEntries, serr := batch.ReadTree(snapDirEntry.OID); serr != nil {
				hasErr = true
			} else {
				for _, se := range sEntries {
					if !se.IsDir {
						hasErr = true
						continue
					}
					cacheKey := se.Name + ":" + se.OID
					csnap, cached := snapCache[cacheKey]
					if !cached {
						csnap = validateSnapDirBatch(batch, se.Name, se.OID)
						snapCache[cacheKey] = csnap
					}
					if csnap.selfErr {
						hasErr = true
					}
					if csnap.id != "" {
						inv.snapshots[csnap.id] = se.Name
					} else {
						inv.unreadableSnapDirs[se.Name] = true
					}
					// Check snapshot refs against this commit's req logs
					for _, ref := range csnap.refs {
						cr, ok := reqInfo[ref.ID]
						if !ok || cr.logVerByID == nil {
							hasErr = true
							break
						}
						if v, ok := cr.logVerByID[ref.Head]; !ok || v != ref.Version {
							hasErr = true
							break
						}
					}
				}
			}
		}

		// 7b. Check terms/ (cached by blob OID, ghqmxxmvvmjwxgxq:9ca41b91703a79c91c88209c0acde78422d7995251ca80d3a28ddc47b86f74c0)
		badTermSet := map[string]bool{}
		if termsDirEntry, exists := rootMap["terms"]; exists {
			if !termsDirEntry.IsDir {
				hasErr = true
			} else if tEntries, terr := batch.ReadTree(termsDirEntry.OID); terr != nil {
				hasErr = true
			} else {
				activeClaimOwners := map[string][]string{}
				for _, te := range tEntries {
					if te.IsDir || !strings.HasSuffix(te.Name, ".toml") {
						hasErr = true
						continue
					}
					h := strings.TrimSuffix(te.Name, ".toml")
					validHashName := core.IsValidHash(h)
					if !validHashName {
						hasErr = true
					}
					cacheKey := h + ":" + te.OID
					ct, cached := termCache[cacheKey]
					if !cached {
						ct = &cachedTermFile{}
						_, _, data, rerr := batch.ReadObject(te.OID)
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
						termCache[cacheKey] = ct
					}
					if ct.selfErr {
						hasErr = true
						if ct.term != nil {
							badTermSet[ct.term.Term] = true
						} else if ct.extractedName != "" {
							badTermSet[ct.extractedName] = true
						}
					}
					if ct.term != nil {
						// Key by real term hash (not filename hash) so a wrongly named term file
						// reports only format and not a duplicate history error (mngysqsh).
						realHash := core.TermHash(ct.term.Term)
						inv.termBlobs[realHash] = te.OID
						inv.termNames[realHash] = ct.term.Term
						inv.termEntries[realHash] = ct.term.Entries
						if ct.term.Status == core.TermStatusActive {
							lowT := core.TermLower(ct.term.Term)
							activeClaimOwners[lowT] = append(activeClaimOwners[lowT], ct.term.Term)
							if len(activeClaimOwners[lowT]) > 1 {
								hasErr = true
								for _, owner := range activeClaimOwners[lowT] {
									badTermSet[owner] = true
								}
							}
							if ct.term.Abbreviation != "" {
								lowA := core.TermLower(ct.term.Abbreviation)
								activeClaimOwners[lowA] = append(activeClaimOwners[lowA], ct.term.Term)
								if len(activeClaimOwners[lowA]) > 1 {
									hasErr = true
									for _, owner := range activeClaimOwners[lowA] {
										badTermSet[owner] = true
									}
								}
							}
						}
					} else {
						inv.unreadableTerms[h] = true
					}
				}
			}
		}
		for tn := range badTermSet {
			cs.BadTerms = append(cs.BadTerms, tn)
		}
		sort.Strings(cs.BadTerms)

		cs.HasBlockingErrs = hasErr
		inventories[c] = inv

		// 8. Check monotonicity against every nearest sound ancestor
		missingReqSet := map[string]bool{}
		missingEntrySet := map[string]map[string]bool{}
		missingSnapSet := map[string]bool{}
		missingTermSet := map[string]bool{}

		for _, anc := range nsList {
			ancInv := inventories[anc]
			if ancInv == nil {
				continue
			}
			for reqID, ancTreeOID := range ancInv.reqTrees {
				// Fast path: if the requirement's Git tree OID is identical, all log entries are identical!
				if curTreeOID, ok := inv.reqTrees[reqID]; ok && curTreeOID == ancTreeOID {
					continue
				}
				if inv.unreadableReqs[reqID] {
					// mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761: file exists in commit but failed to parse (format already reported)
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
			for sid, ancDir := range ancInv.snapshots {
				if _, ok := inv.snapshots[sid]; !ok && !inv.unreadableSnapDirs[ancDir] {
					missingSnapSet[sid] = true
				}
			}
			for th, ancBlobOID := range ancInv.termBlobs {
				// Fast path: identical blob OID means identical term and log entries
				if curBlobOID, ok := inv.termBlobs[th]; ok && curBlobOID == ancBlobOID {
					continue
				}
				if inv.unreadableTerms[th] {
					// mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761: term file exists in commit but failed to parse (format already reported)
					continue
				}
				curTermEntries, ok := inv.termEntries[th]
				if !ok {
					missingTermSet[ancInv.termNames[th]] = true
					continue
				}
				for _, ancE := range ancInv.termEntries[th] {
					found := false
					for _, curE := range curTermEntries {
						if ancE.Equal(curE) {
							found = true
							break
						}
					}
					if !found {
						missingTermSet[ancInv.termNames[th]] = true
						break
					}
				}
			}
		}

		for id := range missingReqSet {
			cs.MissingReqs = append(cs.MissingReqs, id)
		}
		sort.Strings(cs.MissingReqs)
		for id, em := range missingEntrySet {
			var list []string
			for eid := range em {
				list = append(list, eid)
			}
			sort.Strings(list)
			cs.MissingEntries[id] = list
		}
		for sid := range missingSnapSet {
			cs.MissingSnaps = append(cs.MissingSnaps, sid)
		}
		sort.Strings(cs.MissingSnaps)
		for tn := range missingTermSet {
			cs.MissingTerms = append(cs.MissingTerms, tn)
		}
		sort.Strings(cs.MissingTerms)

		if !cs.HasBlockingErrs && len(cs.MissingReqs) == 0 && len(cs.MissingEntries) == 0 && len(cs.MissingSnaps) == 0 && len(cs.MissingTerms) == 0 {
			cs.Sound = true
		}
	}

	if rep.Shallow {
		rep.Notices = append(rep.Notices, Finding{
			Code:    "history-incomplete",
			Message: "repository history is shallow and could only be examined up to the shallow boundary",
			IDs:     []string{},
		})
	}

	headCS := rep.ByCommit[headCommit]
	if headCS != nil && !headCS.Ignored {
		if !headCS.Sound {
			var parts []string
			var ids []string
			idSet := map[string]bool{}
			if len(headCS.MissingReqs) > 0 {
				parts = append(parts, fmt.Sprintf("missing requirements: %s", strings.Join(headCS.MissingReqs, ", ")))
				for _, id := range headCS.MissingReqs {
					if !idSet[id] {
						idSet[id] = true
						ids = append(ids, id)
					}
				}
			}
			if len(headCS.MissingEntries) > 0 {
				var rids []string
				for id := range headCS.MissingEntries {
					rids = append(rids, id)
					if !idSet[id] {
						idSet[id] = true
						ids = append(ids, id)
					}
				}
				sort.Strings(rids)
				var eParts []string
				for _, id := range rids {
					eParts = append(eParts, fmt.Sprintf("%s (%s)", id, strings.Join(headCS.MissingEntries[id], ", ")))
				}
				parts = append(parts, fmt.Sprintf("missing log entries: %s", strings.Join(eParts, "; ")))
			}
			if len(headCS.MissingSnaps) > 0 {
				parts = append(parts, fmt.Sprintf("missing snapshots: %s", strings.Join(headCS.MissingSnaps, ", ")))
			}
			if len(headCS.MissingTerms) > 0 {
				parts = append(parts, fmt.Sprintf("missing terms or term log entries: %s", strings.Join(headCS.MissingTerms, ", ")))
			}
			// nyvjwhxxthrrrvhg:7c6251d7db4ef55b2f1e2009c7ecf80baccc8f9ba8344dd82dd561ad0ae2837b: only report history error if requirements, log entries, terms, or snapshots are missing;
			// if HEAD is unsound only due to its own integrity errors, check already reports those.
			if len(parts) > 0 {
				sort.Strings(ids)
				if ids == nil {
					ids = []string{}
				}
				rep.Errors = append(rep.Errors, Finding{
					Code:    "history",
					Message: fmt.Sprintf("current commit is not sound: %s", strings.Join(parts, "; ")),
					IDs:     ids,
					Terms:   headCS.MissingTerms,
				})
			}
		} else {
			earlierUnsound := false
			repairedIDSet := map[string]bool{}
			repairedTermSet := map[string]bool{}
			for _, c := range rep.Order {
				if c == headCommit {
					continue
				}
				cs := rep.ByCommit[c]
				if cs != nil && !cs.Ignored && !cs.Sound {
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
			}
			if earlierUnsound {
				repairedIDs := []string{}
				for id := range repairedIDSet {
					repairedIDs = append(repairedIDs, id)
				}
				sort.Strings(repairedIDs)
				var repairedTerms []string
				for tn := range repairedTermSet {
					repairedTerms = append(repairedTerms, tn)
				}
				sort.Strings(repairedTerms)
				rep.Notices = append(rep.Notices, Finding{
					Code:    "history-repaired",
					Message: "an earlier commit was not sound, but the current commit is sound",
					IDs:     repairedIDs,
					Terms:   repairedTerms,
				})
			}
		}
	}

	return rep, nil
}

func validateReqDirBatch(batch *gitx.BatchReader, id, treeOID string) *cachedReqDir {
	res := &cachedReqDir{}
	entries, err := batch.ReadTree(treeOID)
	if err != nil {
		res.selfErr = true
		return res
	}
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

	// Parse requirement.toml
	if re, ok := byName["requirement.toml"]; !ok || re.IsDir {
		res.selfErr = true
	} else if _, _, data, rerr := batch.ReadObject(re.OID); rerr != nil {
		res.selfErr = true
	} else if req, perr := core.ParseRequirement(data); perr != nil || req.ID != id {
		res.selfErr = true
	} else {
		res.req = req
		if v, verr := req.Content.Version(); verr != nil {
			res.selfErr = true
		} else {
			res.version = v
		}
	}

	// Parse log.toml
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

	if le, ok := byName["log.toml"]; !ok || le.IsDir {
		res.selfErr = true
	} else if _, _, data, rerr := batch.ReadObject(le.OID); rerr != nil {
		res.selfErr = true
	} else if logEntries, lerr := core.ParseLog(data); lerr != nil {
		res.selfErr = true
	} else {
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
		} else {
			res.headID = logEntries[len(logEntries)-1].ID
			if states, rerr := core.ReplayAllEntries(logEntries); rerr != nil {
				res.selfErr = true
			} else if res.req != nil && res.version != "" {
				if merr := core.StatesMatchRequirement(states[res.headID], res.req, res.version); merr != nil {
					res.selfErr = true
				}
			}
		}
	}

	// Check versions/
	existingVers := map[string]bool{}
	if ve, ok := byName["versions"]; ok && ve.IsDir {
		if vEntries, verr := batch.ReadTree(ve.OID); verr != nil {
			res.selfErr = true
		} else {
			for _, v := range vEntries {
				if v.IsDir || !strings.HasSuffix(v.Name, ".toml") {
					res.selfErr = true
					continue
				}
				h := strings.TrimSuffix(v.Name, ".toml")
				if !core.IsValidHash(h) || !namedVersions[h] {
					res.selfErr = true
					continue
				}
				existingVers[h] = true
				_, _, data, rerr := batch.ReadObject(v.OID)
				if rerr != nil {
					res.selfErr = true
					continue
				}
				vc, perr := core.ParseVersionFile(data)
				if perr != nil {
					res.selfErr = true
					continue
				}
				if cv, cerr := vc.Version(); cerr != nil || cv != h {
					res.selfErr = true
				}
				for _, a := range vc.Attachments {
					referencedAtts[a.Hash] = true
				}
			}
		}
	}
	for v := range namedVersions {
		if v != res.version && !existingVers[v] {
			res.selfErr = true
		}
	}

	// Check attachments/
	existingAtts := map[string]bool{}
	if ae, ok := byName["attachments"]; ok && ae.IsDir {
		if aEntries, aerr := batch.ReadTree(ae.OID); aerr != nil {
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

	return res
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
