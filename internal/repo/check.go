package repo

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
)

// CheckResult contains all errors and notices found by Check.
type CheckResult struct {
	Errors  []Finding
	Notices []Finding
}

// HasBlockingErrors returns true if there is any error other than remote-missing.
// Ref: pqnsqsxsxsknpjsh, khsthjxxkmmsnxtm
func (cr *CheckResult) HasBlockingErrors() bool {
	for _, e := range cr.Errors {
		if e.Code != "remote-missing" {
			return true
		}
	}
	return false
}

// ErrorsForRequirement returns findings that concern a specific requirement ID.
func (cr *CheckResult) ErrorsForRequirement(id string) []Finding {
	var out []Finding
	for _, e := range cr.Errors {
		for _, eid := range e.IDs {
			if eid == id {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// Check runs all integrity checks on the repository.
// Ref: integrity:checks (all 27 requirements)
func (r *Repository) Check() *CheckResult {
	res := &CheckResult{}
	addErr := func(code, msg string, ids ...string) {
		if ids == nil {
			ids = []string{}
		}
		res.Errors = append(res.Errors, Finding{Code: code, Message: msg, IDs: ids})
	}
	addNotice := func(code, msg string, ids ...string) {
		if ids == nil {
			ids = []string{}
		}
		res.Notices = append(res.Notices, Finding{Code: code, Message: msg, IDs: ids})
	}

	// 1. Check .gitattributes (ggvsgphnrqjprkxx:55b6a71a7f291d6b3b3c8718fdff1e632a6581f2375382f97f46bf6f411c9d82, rnjmtwkrnwzpvsjt:4cd3ad276405cbd02fd74a6fe6a0caefb458adbe64508dbd8f0c722932e5e729, jmsmhvygypzswysy:6bcd7cd7b6a5d14e8b13be7e295bf7751ee5b90c38611e06dcc28abfb5cb7f15)
	gaBytes, err := r.Store.ReadFile(".gitattributes")
	if err != nil {
		addErr("gitattributes", ".gitattributes is missing")
	} else if err := core.CheckGitattributes(gaBytes); err != nil {
		addErr("gitattributes", err.Error())
	}

	// 2. Check shall.toml (sqhmrtjjszsnzjgs:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69)
	var cfg *core.Config
	cfgBytes, err := r.Store.ReadFile("shall.toml")
	if err != nil {
		addErr("format", "shall.toml is missing")
	} else {
		parsedCfg, perr := core.ParseConfig(cfgBytes)
		if perr != nil {
			addErr("format", perr.Error())
		} else {
			cfg = parsedCfg
		}
	}

	// 3. Check requirements/ directory and every requirement inside it
	reqDirs := map[string]bool{}
	misnamedReqIDs := map[string]bool{}
	reqHeads := map[string]string{}
	reqLogs := map[string][]core.LogEntry{}
	badLogReqs := map[string]bool{}
	reqObjs := map[string]*core.Requirement{}
	reqVersions := map[string]string{}

	if entries, err := r.Store.ListDir("requirements"); err == nil {
		for _, e := range entries {
			if !e.IsDir || !core.IsValidReqID(e.Name) {
				var realID string
				if e.IsDir {
					if b, rerr := r.Store.ReadFile("requirements/" + e.Name + "/requirement.toml"); rerr == nil {
						if parsed, perr := core.ParseRequirement(b); perr == nil && core.IsValidReqID(parsed.ID) {
							realID = parsed.ID
						}
					}
				}
				if realID != "" {
					misnamedReqIDs[realID] = true
					addErr("format", fmt.Sprintf("unexpected entry requirements/%s", e.Name), realID)
				} else {
					addErr("format", fmt.Sprintf("unexpected entry requirements/%s", e.Name))
				}
				continue
			}
			id := e.Name
			reqDirs[id] = true
			r.checkRequirementDir(id, cfg, addErr, reqHeads, reqLogs, badLogReqs, reqObjs, reqVersions)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		addErr("format", fmt.Sprintf("cannot read requirements/: %v", err))
	}

	// 4. Check shall.index (qjqhjyzkxtpnjhrw:44a585590b20a16d2b697af151d06e120e394769f76808d8c3e3886a143783e8, nvjhqkmtmzswrqnp:cd12289e64e77f79443b3beda75c1154a8aaa58060bbeb4af8a7350e959381ed)
	missingReqsReported := map[string]bool{}
	for id := range misnamedReqIDs {
		missingReqsReported[id] = true
	}
	idxBytes, err := r.Store.ReadFile("shall.index")
	if err != nil {
		addErr("index", "shall.index is missing")
	} else {
		idxEntries, ierr := core.ParseIndex(idxBytes)
		if ierr != nil {
			addErr("index", ierr.Error())
		} else {
			seenIdx := map[string]bool{}
			for _, ie := range idxEntries {
				seenIdx[ie.ID] = true
				if !reqDirs[ie.ID] {
					if misnamedReqIDs[ie.ID] {
						// mngysqsh: directory name error already reported as format
						continue
					}
					addErr("index", fmt.Sprintf("shall.index names non-existent requirement %s", ie.ID), ie.ID)
					missingReqsReported[ie.ID] = true
					continue
				}
				if head, ok := reqHeads[ie.ID]; ok && head != ie.Head {
					addErr("index", fmt.Sprintf("shall.index head mismatch for %s: index has %s, log has %s", ie.ID, ie.Head, head), ie.ID)
				}
			}
			var missingFromIdx []string
			for id := range reqDirs {
				if !seenIdx[id] {
					missingFromIdx = append(missingFromIdx, id)
				}
			}
			sort.Strings(missingFromIdx)
			for _, id := range missingFromIdx {
				addErr("index", fmt.Sprintf("requirement %s is missing from shall.index", id), id)
			}
		}
	}

	// 5. Check partners: remote-missing (gtyqngnxkwnxphwt:1c908647ff4de42d8bc34eb79a6c7a245ead2209c633a7672f1cb5737b9cc802) and diverging (twrhnwmjxhpkwghq:154cc84b47096f5554ddc9d4a5838c73edbddf6f36cff838301445dc3c483342)
	for _, p := range r.Partners {
		if p.Missing {
			addErr("remote-missing", fmt.Sprintf("partner %q has not been fetched at commit %s", p.Name, p.Commit))
		}
	}
	var divIDs []string
	for id, list := range r.AllPartnerReqs {
		if len(list) > 1 {
			firstVer := list[0].Version
			for _, other := range list[1:] {
				if other.Version != firstVer {
					divIDs = append(divIDs, id)
					break
				}
			}
		}
	}
	sort.Strings(divIDs)
	if len(divIDs) > 0 {
		addNotice("diverging", fmt.Sprintf("%d requirement(s) reachable through partners with different versions", len(divIDs)), divIDs...)
	}

	// 6. Check links: link-duplicate (nymmzmkrkxjjrtkg:504ee5cfd38fe32a451b450331c1813e66b0f9a351710b2b9d6796ce4c69eaaa), link-target (wxyprzgvmsxszrgw:188d774df68e113d38180698e12f58e466c1c61c8536cf4873abaf0155df10b5), link-cycle (jqstqhjtkthrxxjx:f836d5452f74cb218554f378e5da378c785ad21c97cfc0a2bddf8ef142091517), inactive-target (tkjkqmkhqphvhwms:3b8bba50447b205195235192d37cea247890c7b3ec2d32d93c353728a873892d)
	var sortedReqIDs []string
	for id := range reqObjs {
		sortedReqIDs = append(sortedReqIDs, id)
	}
	sort.Strings(sortedReqIDs)

	for _, id := range sortedReqIDs {
		req := reqObjs[id]
		seenLinks := map[core.Link]bool{}
		for i, l := range req.Links {
			if seenLinks[l] {
				addErr("link-duplicate", fmt.Sprintf("duplicate link %s from %s", l, id), id)
			}
			seenLinks[l] = true
			if i > 0 {
				prev := req.Links[i-1]
				if l.Type < prev.Type || (l.Type == prev.Type && l.Target < prev.Target) {
					addErr("format", fmt.Sprintf("links in requirement %s are not sorted", id), id)
				}
			}
			// Target existence
			targetLR, found := r.FindRequirement(l.Target)
			if !found {
				if misnamedReqIDs[l.Target] {
					// mngysqsh: directory name error already reported as format
					continue
				}
				addErr("link-target", fmt.Sprintf("link %s from %s points to non-existent target", l, id), id)
				continue
			}
			// inactive-target notice (tkjkqmkhqphvhwms:3b8bba50447b205195235192d37cea247890c7b3ec2d32d93c353728a873892d): draft or active refines/depends-on rejected/retired
			if (req.Status == core.StatusDraft || req.Status == core.StatusActive) &&
				(l.Type == core.LinkRefines || l.Type == core.LinkDependsOn) &&
				targetLR.Req != nil &&
				(targetLR.Req.Status == core.StatusRejected || targetLR.Req.Status == core.StatusRetired) {
				addNotice("inactive-target", fmt.Sprintf("requirement %s (%s) %s %s (%s)", id, req.Status, l.Type, l.Target, targetLR.Req.Status), id)
			}
		}
	}

	// Cycle detection across all link types (jqstqhjtkthrxxjx:f836d5452f74cb218554f378e5da378c785ad21c97cfc0a2bddf8ef142091517, hntqntszspykgnpv:f50e185f3b2b13d3522bb1b4ac0dda76e7a29da1b4d83a513160fb105f0fa2a3)
	if cycles := findLinkCycles(reqObjs); len(cycles) > 0 {
		for _, cyc := range cycles {
			addErr("link-cycle", fmt.Sprintf("link cycle involving %s", strings.Join(cyc, ", ")), cyc...)
		}
	}

	// 7. Check snapshots/ (xrxrprkxjvvkwpwm:5a657f686cfee56b080c27187b8620ac7d490dcd9f5fe36b8937da70115662b1, nwjpqvjwssnzkgyv:70414b39ce302e74d065d29df5ac613dda29754c155bc47a03013c166f80d5fe, swjmkqrshjjtkhgp:f81cfb136abb478abb29bc92f820513c225ac9490448ec7afb97259e6356b507, xggnxvtgnwmtntzg:7ad288764b1c151e059fd1db460e6d7e1a36770ab00ed0928f6435ac9546f4be)
	if entries, err := r.Store.ListDir("snapshots"); err == nil {
		nameCounts := map[string][]string{}
		for _, e := range entries {
			if !e.IsDir {
				addErr("format", fmt.Sprintf("unexpected file snapshots/%s", e.Name))
				continue
			}
			snapName := r.checkSnapshotDir(e.Name, addErr, reqLogs, badLogReqs, missingReqsReported)
			if snapName != "" {
				nameCounts[snapName] = append(nameCounts[snapName], e.Name)
			}
		}
		var dupNames []string
		for name, dirs := range nameCounts {
			if len(dirs) > 1 {
				dupNames = append(dupNames, name)
			}
		}
		sort.Strings(dupNames)
		for _, name := range dupNames {
			addNotice("snapshot-name", fmt.Sprintf("multiple snapshots share name %q: %s", name, strings.Join(nameCounts[name], ", ")))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		addErr("format", fmt.Sprintf("cannot read snapshots/: %v", err))
	}

	// 8. Check terms/ (xggnxvtgnwmtntzg:7ad288764b1c151e059fd1db460e6d7e1a36770ab00ed0928f6435ac9546f4be, wyjtypjkpxqpyjrh:189004932390645c7665b7c62f6ca2527c853d3976d622ce9be0639ce0d1acf6, ppywwwzvjvspnngs:e3c41f8e0a81e6b09038d27e8e9636365cd95ed84eaf7bc29b57980f42c06785, nkzzkxmmzywnmzyt:81f20fb66b8991d2e19442078eab891cfd234961555786f6db6db3d7c4437d6f, xhxnnmhwhmhmpthj:7ee35acd437bc42d69e094b13d8f4c1c0db04dbbc0058e1288cde94b7cd501c5)
	r.checkTermsDir(res)

	return res
}

func (r *Repository) checkTermsDir(res *CheckResult) {
	entries, err := r.Store.ListDir("terms")
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			res.Errors = append(res.Errors, Finding{
				Code:    "format",
				Message: fmt.Sprintf("cannot read terms/: %v", err),
				IDs:     []string{},
			})
		}
		return
	}

	// Map lowercase name/abbreviation -> list of active term spellings claiming it
	activeClaims := map[string][]string{}

	for _, e := range entries {
		if e.IsDir || !strings.HasSuffix(e.Name, ".toml") {
			res.Errors = append(res.Errors, Finding{
				Code:    "format",
				Message: fmt.Sprintf("unexpected entry terms/%s", e.Name),
				IDs:     []string{},
			})
			continue
		}
		h := strings.TrimSuffix(e.Name, ".toml")
		if !core.IsValidHash(h) {
			res.Errors = append(res.Errors, Finding{
				Code:    "format",
				Message: fmt.Sprintf("invalid term filename terms/%s", e.Name),
				IDs:     []string{},
			})
			continue
		}
		b, rerr := r.Store.ReadFile("terms/" + e.Name)
		if rerr != nil {
			res.Errors = append(res.Errors, Finding{
				Code:    "format",
				Message: fmt.Sprintf("cannot read terms/%s: %v", e.Name, rerr),
				IDs:     []string{},
			})
			continue
		}
		t, perr := core.ParseTerm(b)
		if perr != nil {
			var terms []string
			if name := core.ExtractTermName(b); name != "" {
				terms = []string{name}
			}
			res.Errors = append(res.Errors, Finding{
				Code:    "format",
				Message: fmt.Sprintf("terms/%s: %v", e.Name, perr),
				IDs:     []string{},
				Terms:   terms,
			})
			continue
		}
		if expected := core.TermHash(t.Term); expected != h {
			res.Errors = append(res.Errors, Finding{
				Code:    "format",
				Message: fmt.Sprintf("terms/%s filename does not match term %q (expected %s.toml)", e.Name, t.Term, expected),
				IDs:     []string{},
				Terms:   []string{t.Term},
			})
		}
		if merr := t.LastEntryMatchesState(); merr != nil {
			res.Errors = append(res.Errors, Finding{
				Code:    "log-replay",
				Message: fmt.Sprintf("term %q: %v", t.Term, merr),
				IDs:     []string{},
				Terms:   []string{t.Term},
			})
		}
		if t.Status == core.TermStatusActive {
			lowTerm := core.TermLower(t.Term)
			activeClaims[lowTerm] = append(activeClaims[lowTerm], t.Term)
			if t.Abbreviation != "" {
				lowAbbr := core.TermLower(t.Abbreviation)
				if lowAbbr == lowTerm {
					res.Errors = append(res.Errors, Finding{
						Code:    "term-duplicate",
						Message: fmt.Sprintf("term %q has abbreviation %q equal to itself", t.Term, t.Abbreviation),
						IDs:     []string{},
						Terms:   []string{t.Term},
					})
				} else {
					activeClaims[lowAbbr] = append(activeClaims[lowAbbr], t.Term)
				}
			}
		}
	}

	var claimKeys []string
	for k := range activeClaims {
		claimKeys = append(claimKeys, k)
	}
	sort.Strings(claimKeys)
	for _, k := range claimKeys {
		claimants := activeClaims[k]
		if len(claimants) > 1 {
			sort.Strings(claimants)
			res.Errors = append(res.Errors, Finding{
				Code:    "term-duplicate",
				Message: fmt.Sprintf("duplicate active term or abbreviation %q used by: %s", k, strings.Join(claimants, ", ")),
				IDs:     []string{},
				Terms:   claimants,
			})
		}
	}
}

func (r *Repository) checkRequirementDir(
	id string,
	cfg *core.Config,
	addErr func(code, msg string, ids ...string),
	reqHeads map[string]string,
	reqLogs map[string][]core.LogEntry,
	badLogReqs map[string]bool,
	reqObjs map[string]*core.Requirement,
	reqVersions map[string]string,
) {
	base := "requirements/" + id
	entries, err := r.Store.ListDir(base)
	if err != nil {
		addErr("format", fmt.Sprintf("cannot read %s: %v", base, err), id)
		return
	}
	for _, e := range entries {
		switch e.Name {
		case "requirement.toml", "log.toml":
			if e.IsDir {
				addErr("format", fmt.Sprintf("%s/%s must be a file", base, e.Name), id)
			}
		case "versions", "attachments":
			if !e.IsDir {
				addErr("format", fmt.Sprintf("%s/%s must be a directory", base, e.Name), id)
			}
		default:
			addErr("format", fmt.Sprintf("unexpected entry %s/%s", base, e.Name), id)
		}
	}

	// Parse requirement.toml
	var req *core.Requirement
	var reqVer string
	reqBytes, err := r.Store.ReadFile(base + "/requirement.toml")
	if err != nil {
		addErr("format", fmt.Sprintf("missing %s/requirement.toml", base), id)
	} else {
		parsed, perr := core.ParseRequirement(reqBytes)
		if perr != nil {
			addErr("format", fmt.Sprintf("%s/requirement.toml: %v", base, perr), id)
		} else {
			if parsed.ID != id {
				addErr("format", fmt.Sprintf("requirement.toml id %s does not match directory %s", parsed.ID, id), id)
			}
			req = parsed
			reqObjs[id] = req
			v, verr := req.Content.Version()
			if verr != nil {
				addErr("format", fmt.Sprintf("cannot compute version for %s: %v", id, verr), id)
			} else {
				reqVer = v
				reqVersions[id] = v
			}
		}
	}

	// Check undeclared group, labels, custom fields (zzwwzztrtrynxshn:7e3dc273811a574495f2becb78433dcab4e0a7b7b172a6f281edcd7d9ce4853a)
	if req != nil && cfg != nil {
		if len(req.Group) > 0 && !cfg.HasGroup(req.Group) {
			addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared group %s", id, core.FormatGroupPath(req.Group)), id)
		}
		for _, l := range req.Labels {
			if !cfg.HasLabel(l) {
				addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared label %s", id, l), id)
			}
		}
		for k, v := range req.Custom {
			decl, ok := cfg.Fields[k]
			if !ok {
				addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared custom field %s", id, k), id)
				continue
			}
			if decl.Content {
				addErr("format", fmt.Sprintf("custom field %s is declared as content but stored outside content in %s", k, id), id)
			}
			if err := core.ValidateFieldValue(decl.Type, v); err != nil {
				addErr("format", fmt.Sprintf("custom field %s in %s: %v", k, id, err), id)
			}
		}
		for k, v := range req.Content.Custom {
			decl, ok := cfg.Fields[k]
			if !ok {
				addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared custom field %s in content", id, k), id)
				continue
			}
			if !decl.Content {
				addErr("format", fmt.Sprintf("custom field %s is not declared as content but stored in content in %s", k, id), id)
			}
			if err := core.ValidateFieldValue(decl.Type, v); err != nil {
				addErr("format", fmt.Sprintf("custom field %s in %s content: %v", k, id, err), id)
			}
		}
	}

	// Parse and check log.toml
	var logEntries []core.LogEntry
	logValidStruct := false
	logHeadVer := ""
	logBytes, err := r.Store.ReadFile(base + "/log.toml")
	if err != nil {
		badLogReqs[id] = true
		addErr("format", fmt.Sprintf("missing %s/log.toml", base), id)
	} else {
		parsedLog, lerr := core.ParseLog(logBytes)
		if lerr != nil {
			badLogReqs[id] = true
			addErr("format", fmt.Sprintf("%s/log.toml: %v", base, lerr), id)
		} else {
			logEntries = parsedLog
			reqLogs[id] = logEntries
			// Check log-hash (ggpgvgnjtsvjjgnj:7b1665cf3f275ca108c3d4a9f6c69101c19c3e0d76f6524152cf6c0bc807fed0)
			for _, e := range logEntries {
				computed, cerr := e.ComputeID()
				if cerr != nil || computed != e.ID {
					addErr("log-hash", fmt.Sprintf("log entry %s in %s has wrong ID (expected %s)", e.ID, id, computed), id)
				}
			}
			// Check log-structure (vxtppkhqjmmjnqkp:c9de8213d7851fb0c9385fc79324f29c42558fd436dbc25b5ec41fe7997d1d62)
			if serr := core.ValidateLogStructure(logEntries); serr != nil {
				badLogReqs[id] = true
				addErr("log-structure", fmt.Sprintf("%s/log.toml: %v", base, serr), id)
			} else {
				logValidStruct = true
				headEntry := logEntries[len(logEntries)-1]
				reqHeads[id] = headEntry.ID
				logHeadVer = headEntry.Version
				// Check log-replay (ghttyggjgmtwwmpx:89b3b47471b44acc83b23f39b71d98111988139e6933d84bb64d3a5304afa6f9)
				states, rerr := core.ReplayAllEntries(logEntries)
				if rerr != nil {
					addErr("log-replay", fmt.Sprintf("%s/log.toml replay failed: %v", base, rerr), id)
				} else if req != nil && reqVer != "" {
					headState := states[headEntry.ID]
					// Deduplicate links before replay comparison so a duplicate link
					// is reported once as link-duplicate, not also as log-replay (mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761).
					cmpReq := req
					if len(req.Links) > 1 {
						seen := make(map[core.Link]bool, len(req.Links))
						var dedup []core.Link
						hasDup := false
						for _, l := range req.Links {
							if seen[l] {
								hasDup = true
								continue
							}
							seen[l] = true
							dedup = append(dedup, l)
						}
						if hasDup {
							cp := *req
							cp.Links = dedup
							cmpReq = &cp
						}
					}
					if merr := core.StatesMatchRequirement(headState, cmpReq, reqVer); merr != nil {
						addErr("log-replay", fmt.Sprintf("%s: %v", id, merr), id)
					}
				}
			}
		}
	}

	// Collect all versions named by log and all attachment hashes referenced anywhere
	namedVersions := map[string]bool{}
	referencedAtts := map[string]bool{}
	if req != nil {
		for _, a := range req.Attachments {
			referencedAtts[a.Hash] = true
		}
		for _, a := range req.Content.Attachments {
			referencedAtts[a.Hash] = true
		}
	}
	for _, e := range logEntries {
		namedVersions[e.Version] = true
		if aRaw, ok := e.Set["attachment"]; ok {
			for _, a := range aRaw.([]core.Attachment) {
				referencedAtts[a.Hash] = true
			}
		}
	}

	// Check versions/ (mxwhsyqxyjsgpxxv:5e546284837d075b8c76431562aa1cd5a1595f9bb233a97222024a17433fab50, zptxsxpnpzjkygtp:8632572b13cf7801d0703bdfe9d83ad57584a120d3e16404a1ea8351feeac876, jmnxkjzjjjgmhxtw:eadfc7366c1f9c476764deb5d0e91861429bc26f560ad85b1cc3cc5d6abb71e4, sqhmrtjjszsnzjgs:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69)
	existingVerFiles := map[string]bool{}
	if vEntries, err := r.Store.ListDir(base + "/versions"); err == nil {
		for _, ve := range vEntries {
			if ve.IsDir || !strings.HasSuffix(ve.Name, ".toml") {
				addErr("format", fmt.Sprintf("unexpected entry %s/versions/%s", base, ve.Name), id)
				continue
			}
			h := strings.TrimSuffix(ve.Name, ".toml")
			if !core.IsValidHash(h) {
				addErr("format", fmt.Sprintf("invalid version filename %s/versions/%s", base, ve.Name), id)
				continue
			}
			existingVerFiles[h] = true
			vb, rerr := r.Store.ReadFile(base + "/versions/" + ve.Name)
			if rerr != nil {
				addErr("format", fmt.Sprintf("cannot read %s/versions/%s: %v", base, ve.Name, rerr), id)
				continue
			}
			vc, perr := core.ParseVersionFile(vb)
			if perr != nil {
				addErr("format", fmt.Sprintf("%s/versions/%s: %v", base, ve.Name, perr), id)
				continue
			}
			computed, cerr := vc.Version()
			if cerr != nil || computed != h {
				addErr("version-hash", fmt.Sprintf("%s/versions/%s has hash %s", base, ve.Name, computed), id)
			}
			for _, a := range vc.Attachments {
				referencedAtts[a.Hash] = true
			}
			if logValidStruct && !namedVersions[h] {
				addErr("format", fmt.Sprintf("unused version file %s/versions/%s", base, ve.Name), id)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		addErr("format", fmt.Sprintf("cannot read %s/versions: %v", base, err), id)
	}
	if logValidStruct && reqVer != "" {
		for v := range namedVersions {
			// Skip reqVer and also skip logHeadVer (which lives in requirement.toml,
			// not versions/; if requirement.toml was edited, log-replay already reported it, mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761).
			if v != reqVer && v != logHeadVer && !existingVerFiles[v] {
				addErr("version-missing", fmt.Sprintf("missing version file %s/versions/%s.toml", base, v), id)
			}
		}
	}

	// Check attachments/ (mrwnytzmsnpwvhwv:e360b4bc5d8ab706b117fd2bff5e8d9c8c71e6ca717d4e71c68a3ccb5ed65b2e, zhnpymhprjsvywyv:aa765a9ec19f2e3b67ccfef780a5dfd41b4543374f457c7eb698ba4fd9f68a8f, pxvmjxzhmskxhpxm:d6a88de2720406ab2af3090ee9b77fc91a824b469185a8375cb5d946367cd5dc, sqhmrtjjszsnzjgs:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69, mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761)
	existingAttFiles := map[string]bool{}
	if aEntries, err := r.Store.ListDir(base + "/attachments"); err == nil {
		for _, ae := range aEntries {
			if ae.IsDir || !core.IsValidHash(ae.Name) {
				addErr("format", fmt.Sprintf("unexpected entry %s/attachments/%s", base, ae.Name), id)
				continue
			}
			existingAttFiles[ae.Name] = true
			ab, rerr := r.Store.ReadFile(base + "/attachments/" + ae.Name)
			if rerr != nil {
				addErr("format", fmt.Sprintf("cannot read %s/attachments/%s: %v", base, ae.Name, rerr), id)
				continue
			}
			if core.SHA256Bytes(ab) != ae.Name {
				addErr("attachment-hash", fmt.Sprintf("attachment %s/attachments/%s does not match its SHA-256", base, ae.Name), id)
				continue
			}
			if req != nil && logValidStruct && !referencedAtts[ae.Name] {
				addErr("format", fmt.Sprintf("unreferenced attachment file %s/attachments/%s", base, ae.Name), id)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		addErr("format", fmt.Sprintf("cannot read %s/attachments: %v", base, err), id)
	}
	var sortedAtts []string
	for h := range referencedAtts {
		sortedAtts = append(sortedAtts, h)
	}
	sort.Strings(sortedAtts)
	for _, h := range sortedAtts {
		if !existingAttFiles[h] {
			addErr("attachment-missing", fmt.Sprintf("missing attachment file %s/attachments/%s", base, h), id)
		}
	}
}

func (r *Repository) checkSnapshotDir(
	dirName string,
	addErr func(code, msg string, ids ...string),
	reqLogs map[string][]core.LogEntry,
	badLogReqs map[string]bool,
	missingReqsReported map[string]bool,
) string {
	base := "snapshots/" + dirName
	entries, err := r.Store.ListDir(base)
	if err != nil {
		addErr("format", fmt.Sprintf("cannot read %s: %v", base, err))
		return ""
	}
	for _, e := range entries {
		switch e.Name {
		case "meta.toml", "refs.txt", "shall.toml":
			if e.IsDir {
				addErr("format", fmt.Sprintf("%s/%s must be a file", base, e.Name))
			}
		default:
			addErr("format", fmt.Sprintf("unexpected entry %s/%s", base, e.Name))
		}
	}

	metaBytes, err := r.Store.ReadFile(base + "/meta.toml")
	if err != nil {
		addErr("format", fmt.Sprintf("missing %s/meta.toml", base))
		return ""
	}
	meta, err := core.ParseSnapshotMeta(metaBytes)
	if err != nil {
		addErr("format", fmt.Sprintf("%s/meta.toml: %v", base, err))
		return ""
	}

	computedID, cerr := meta.ComputeID()
	if cerr != nil || computedID != meta.ID {
		addErr("snapshot-hash", fmt.Sprintf("snapshot %s id mismatch (expected %s)", dirName, computedID))
	}
	if meta.DirName() != dirName {
		addErr("snapshot-hash", fmt.Sprintf("snapshot directory %s does not match expected %s", dirName, meta.DirName()))
	}

	refsBytes, err := r.Store.ReadFile(base + "/refs.txt")
	if err != nil {
		addErr("format", fmt.Sprintf("missing %s/refs.txt", base))
	} else if core.SHA256Bytes(refsBytes) != meta.Refs {
		// mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761: hash is wrong, do not report secondary findings depending on refs.txt content
		addErr("snapshot-hash", fmt.Sprintf("snapshot %s refs.txt hash mismatch", dirName))
	} else {
		refs, rerr := core.ParseSnapshotRefs(refsBytes)
		if rerr != nil {
			addErr("format", fmt.Sprintf("%s/refs.txt: %v", base, rerr))
		} else {
			for _, ref := range refs {
				if badLogReqs[ref.ID] {
					// mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761: log.toml failed to parse/validate, do not report secondary snapshot-ref
					continue
				}
				logs, ok := reqLogs[ref.ID]
				if !ok {
					if !missingReqsReported[ref.ID] {
						missingReqsReported[ref.ID] = true
						addErr("snapshot-ref", fmt.Sprintf("snapshot %s names missing requirement %s", dirName, ref.ID), ref.ID)
					}
					continue
				}
				found := false
				for _, le := range logs {
					if le.ID == ref.Head {
						found = true
						if le.Version != ref.Version {
							addErr("snapshot-ref", fmt.Sprintf("snapshot %s version %s for %s does not match log entry %s", dirName, ref.Version, ref.ID, ref.Head), ref.ID)
						}
						break
					}
				}
				if !found {
					addErr("snapshot-ref", fmt.Sprintf("snapshot %s names missing log entry %s for %s", dirName, ref.Head, ref.ID), ref.ID)
				}
			}
		}
	}

	cfgBytes, err := r.Store.ReadFile(base + "/shall.toml")
	if err != nil {
		addErr("format", fmt.Sprintf("missing %s/shall.toml", base))
	} else if core.SHA256Bytes(cfgBytes) != meta.Config {
		// mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761: hash is wrong, do not report secondary findings depending on shall.toml content
		addErr("snapshot-hash", fmt.Sprintf("snapshot %s shall.toml hash mismatch", dirName))
	} else {
		if _, perr := core.ParseConfig(cfgBytes); perr != nil {
			addErr("format", fmt.Sprintf("%s/shall.toml: %v", base, perr))
		}
	}

	return meta.Name
}

// findLinkCycles detects cycles across all link types using Tarjan's SCC algorithm
// (plus self-loops), returning sorted lists of requirement IDs in each cycle.
func findLinkCycles(reqs map[string]*core.Requirement) [][]string {
	var ids []string
	for id := range reqs {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	index := 0
	indices := map[string]int{}
	lowlink := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var cycles [][]string

	var strongConnect func(v string)
	strongConnect = func(v string) {
		indices[v] = index
		lowlink[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true

		if req := reqs[v]; req != nil {
			for _, l := range req.Links {
				w := l.Target
				if _, exists := reqs[w]; !exists {
					continue
				}
				if _, visited := indices[w]; !visited {
					strongConnect(w)
					if lowlink[w] < lowlink[v] {
						lowlink[v] = lowlink[w]
					}
				} else if onStack[w] {
					if indices[w] < lowlink[v] {
						lowlink[v] = indices[w]
					}
				}
			}
		}

		if lowlink[v] == indices[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			if len(scc) > 1 {
				sort.Strings(scc)
				cycles = append(cycles, scc)
			} else if len(scc) == 1 {
				// Check self-loop
				if req := reqs[scc[0]]; req != nil {
					for _, l := range req.Links {
						if l.Target == scc[0] {
							cycles = append(cycles, scc)
							break
						}
					}
				}
			}
		}
	}

	for _, id := range ids {
		if _, visited := indices[id]; !visited {
			strongConnect(id)
		}
	}
	return cycles
}
