package repo

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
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
type checkState struct {
	repo                *Repository
	res                 *CheckResult
	cfg                 *core.Config
	reqDirs             map[string]bool
	misnamedReqIDs      map[string]bool
	reqHeads            map[string]string
	reqLogs             map[string][]core.LogEntry
	badLogReqs          map[string]bool
	reqObjs             map[string]*core.Requirement
	reqVersions         map[string]string
	missingReqsReported map[string]bool
	hasMissingPartner   bool
}

func newCheckState(r *Repository) *checkState {
	return &checkState{
		repo:                r,
		res:                 &CheckResult{},
		reqDirs:             map[string]bool{},
		misnamedReqIDs:      map[string]bool{},
		reqHeads:            map[string]string{},
		reqLogs:             map[string][]core.LogEntry{},
		badLogReqs:          map[string]bool{},
		reqObjs:             map[string]*core.Requirement{},
		reqVersions:         map[string]string{},
		missingReqsReported: map[string]bool{},
	}
}

func (c *checkState) addErr(code, msg string, ids ...string) {
	if ids == nil {
		ids = []string{}
	}
	c.res.Errors = append(c.res.Errors, Finding{Code: code, Message: msg, IDs: ids})
}

func (c *checkState) addNotice(code, msg string, ids ...string) {
	if ids == nil {
		ids = []string{}
	}
	c.res.Notices = append(c.res.Notices, Finding{Code: code, Message: msg, IDs: ids})
}

// Ref: integrity:checks (all 27 requirements)
func (r *Repository) Check() *CheckResult {
	c := newCheckState(r)
	c.checkGitattributesAndConfig()
	c.checkRequirementsDir()
	c.checkIndex()
	c.checkPartners()
	c.checkLinksAndCycles()
	c.checkSnapshotsDir()
	r.checkTermsDir(c.res)
	return c.res
}

func (c *checkState) checkGitattributesAndConfig() {
	// 1. Check .gitattributes (ggvsgphnrqjprkxx:55b6a71a7f291d6b3b3c8718fdff1e632a6581f2375382f97f46bf6f411c9d82, rnjmtwkrnwzpvsjt:4cd3ad276405cbd02fd74a6fe6a0caefb458adbe64508dbd8f0c722932e5e729, jmsmhvygypzswysy:6bcd7cd7b6a5d14e8b13be7e295bf7751ee5b90c38611e06dcc28abfb5cb7f15)
	gaBytes, err := c.repo.Store.ReadFile(".gitattributes")
	if err != nil {
		c.addErr("gitattributes", ".gitattributes is missing")
	} else if err := core.CheckGitattributes(gaBytes); err != nil {
		c.addErr("gitattributes", err.Error())
	}

	// 2. Check shall.toml (sqhmrtjjszsnzjgs:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69)
	cfgBytes, err := c.repo.Store.ReadFile("shall.toml")
	if err != nil {
		c.addErr("format", "shall.toml is missing")
		return
	}
	parsedCfg, perr := core.ParseConfig(cfgBytes)
	if perr != nil {
		c.addErr("format", perr.Error())
		return
	}
	c.cfg = parsedCfg
}

func (c *checkState) checkRequirementsDir() {
	entries, err := c.repo.Store.ListDir("requirements")
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			c.addErr("format", fmt.Sprintf("cannot read requirements/: %v", err))
		}
		return
	}
	for _, e := range entries {
		if !e.IsDir || !core.IsValidReqID(e.Name) {
			c.reportUnexpectedReqEntry(e)
			continue
		}
		c.reqDirs[e.Name] = true
		c.checkRequirementDir(e.Name)
	}
}

func (c *checkState) reportUnexpectedReqEntry(e DirEntry) {
	if e.IsDir {
		if b, rerr := c.repo.Store.ReadFile("requirements/" + e.Name + "/requirement.toml"); rerr == nil {
			if parsed, perr := core.ParseRequirement(b); perr == nil && core.IsValidReqID(parsed.ID) {
				c.misnamedReqIDs[parsed.ID] = true
				c.addErr("format", fmt.Sprintf("unexpected entry requirements/%s", e.Name), parsed.ID)
				return
			}
		}
	}
	c.addErr("format", fmt.Sprintf("unexpected entry requirements/%s", e.Name))
}

func (c *checkState) checkIndex() {
	// 4. Check shall.index (qjqhjyzkxtpnjhrw:44a585590b20a16d2b697af151d06e120e394769f76808d8c3e3886a143783e8, nvjhqkmtmzswrqnp:cd12289e64e77f79443b3beda75c1154a8aaa58060bbeb4af8a7350e959381ed)
	for id := range c.misnamedReqIDs {
		c.missingReqsReported[id] = true
	}
	idxBytes, err := c.repo.Store.ReadFile("shall.index")
	if err != nil {
		// it lacks every requirement
		c.addErr("index", "shall.index is missing", slices.Sorted(maps.Keys(c.reqDirs))...)
		return
	}
	idxEntries, ierr := core.ParseIndex(idxBytes)
	if ierr != nil {
		var bad *core.IndexError
		var ids []string
		if errors.As(ierr, &bad) {
			ids = bad.IDs
		}
		c.addErr("index", ierr.Error(), ids...)
		return
	}
	seenIdx := map[string]bool{}
	for _, ie := range idxEntries {
		seenIdx[ie.ID] = true
		if !c.reqDirs[ie.ID] {
			if c.misnamedReqIDs[ie.ID] {
				// mngysqsh: directory name error already reported as format
				continue
			}
			c.addErr("index", fmt.Sprintf("shall.index names non-existent requirement %s", core.FormatReqID(ie.ID)), ie.ID)
			c.missingReqsReported[ie.ID] = true
			continue
		}
		if head, ok := c.reqHeads[ie.ID]; ok && head != ie.Head {
			c.addErr("index", fmt.Sprintf("shall.index head mismatch for %s: index has %s, log has %s", core.FormatReqID(ie.ID), ie.Head, head), ie.ID)
		}
	}
	var missingFromIdx []string
	for id := range c.reqDirs {
		if !seenIdx[id] {
			missingFromIdx = append(missingFromIdx, id)
		}
	}
	sort.Strings(missingFromIdx)
	for _, id := range missingFromIdx {
		c.addErr("index", fmt.Sprintf("requirement %s is missing from shall.index", core.FormatReqID(id)), id)
	}
}

func (c *checkState) checkPartners() {
	// 5. Check partners: remote-missing (gtyqngnxkwnxphwt:1c908647ff4de42d8bc34eb79a6c7a245ead2209c633a7672f1cb5737b9cc802) and diverging (twrhnwmjxhpkwghq:154cc84b47096f5554ddc9d4a5838c73edbddf6f36cff838301445dc3c483342)
	for _, p := range c.repo.Partners {
		if p.Missing {
			c.hasMissingPartner = true
			c.addErr("remote-missing", fmt.Sprintf("partner %q has not been fetched at commit %s", p.Name, p.Commit))
		}
	}
	var divIDs []string
	for id, list := range c.repo.AllPartnerReqs {
		if len(list) <= 1 {
			continue
		}
		firstVer := list[0].Version
		for _, other := range list[1:] {
			if other.Version != firstVer {
				divIDs = append(divIDs, id)
				break
			}
		}
	}
	sort.Strings(divIDs)
	if len(divIDs) > 0 {
		c.addNotice("diverging", fmt.Sprintf("%d requirement(s) reachable through partners with different versions", len(divIDs)), divIDs...)
	}
}

func (c *checkState) checkLinksAndCycles() {
	// 6. Check links: link-duplicate, link-target, link-cycle, inactive-target
	sortedReqIDs := make([]string, 0, len(c.reqObjs))
	for id := range c.reqObjs {
		sortedReqIDs = append(sortedReqIDs, id)
	}
	sort.Strings(sortedReqIDs)

	for _, id := range sortedReqIDs {
		c.checkRequirementLinks(id, c.reqObjs[id])
	}
	for _, cyc := range findLinkCycles(c.reqObjs) {
		c.addErr("link-cycle", "link cycle involving "+strings.Join(formatReqIDs(cyc), ", "), cyc...)
	}
}

func (c *checkState) checkRequirementLinks(id string, req *core.Requirement) {
	seenLinks := map[core.Link]bool{}
	for i, l := range req.Links {
		if seenLinks[l] {
			c.addErr("link-duplicate", fmt.Sprintf("duplicate link %s from %s", core.FormatLinkText(l.Type, l.Target), core.FormatReqID(id)), id)
		}
		seenLinks[l] = true
		if i > 0 {
			prev := req.Links[i-1]
			if l.Type < prev.Type || (l.Type == prev.Type && l.Target < prev.Target) {
				c.addErr("format", fmt.Sprintf("links in requirement %s are not sorted", core.FormatReqID(id)), id)
			}
		}
		targetLR, found := c.repo.FindRequirement(l.Target)
		if !found {
			// When a partner is missing, a missing link target may live in that partner;
			// report only remote-missing instead of a spurious link-target (pqnsqsxsxsknpjsh, mngysqshypmtzvpg).
			if !c.misnamedReqIDs[l.Target] && !c.hasMissingPartner {
				c.addErr("link-target", fmt.Sprintf("link %s from %s points to non-existent target",
					core.FormatLinkText(l.Type, l.Target), core.FormatReqID(id)), id)
			}
			continue
		}
		if (req.Status == core.StatusDraft || req.Status == core.StatusActive) &&
			(l.Type == core.LinkRefines || l.Type == core.LinkDependsOn) &&
			targetLR.Req != nil &&
			(targetLR.Req.Status == core.StatusRejected || targetLR.Req.Status == core.StatusRetired) {
			c.addNotice("inactive-target", fmt.Sprintf("requirement %s (%s) %s %s (%s)", core.FormatReqID(id), req.Status, l.Type, core.FormatReqID(l.Target), targetLR.Req.Status), id)
		}
	}
}

func (c *checkState) checkSnapshotsDir() {
	entries, err := c.repo.Store.ListDir("snapshots")
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			c.addErr("format", fmt.Sprintf("cannot read snapshots/: %v", err))
		}
		return
	}
	nameCounts := map[string][]string{}
	for _, e := range entries {
		if !e.IsDir {
			c.addErr("format", fmt.Sprintf("unexpected file snapshots/%s", e.Name))
			continue
		}
		if snapName := c.checkSnapshotDir(e.Name); snapName != "" {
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
		c.addNotice("snapshot-name", fmt.Sprintf("multiple snapshots share name %q: %s", name, strings.Join(nameCounts[name], ", ")))
	}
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

	activeClaims := map[string][]string{}
	for _, e := range entries {
		r.checkTermEntry(e, res, activeClaims)
	}
	reportDuplicateTermClaims(activeClaims, res)
}

func (r *Repository) checkTermEntry(e DirEntry, res *CheckResult, activeClaims map[string][]string) {
	if e.IsDir || !strings.HasSuffix(e.Name, ".toml") {
		res.Errors = append(res.Errors, Finding{Code: "format", Message: fmt.Sprintf("unexpected entry terms/%s", e.Name), IDs: []string{}})
		return
	}
	h := strings.TrimSuffix(e.Name, ".toml")
	if !core.IsValidHash(h) {
		res.Errors = append(res.Errors, Finding{Code: "format", Message: fmt.Sprintf("invalid term filename terms/%s", e.Name), IDs: []string{}})
		return
	}
	b, rerr := r.Store.ReadFile("terms/" + e.Name)
	if rerr != nil {
		res.Errors = append(res.Errors, Finding{Code: "format", Message: fmt.Sprintf("cannot read terms/%s: %v", e.Name, rerr), IDs: []string{}})
		return
	}
	t, perr := core.ParseTerm(b)
	if perr != nil {
		var terms []string
		if name := core.ExtractTermName(b); name != "" {
			terms = []string{name}
		}
		res.Errors = append(res.Errors, Finding{Code: "format", Message: fmt.Sprintf("terms/%s: %v", e.Name, perr), IDs: []string{}, Terms: terms})
		return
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
		res.Errors = append(res.Errors, Finding{Code: "log-replay", Message: fmt.Sprintf("term %q: %v", t.Term, merr), IDs: []string{}, Terms: []string{t.Term}})
	}
	if t.Status == core.TermStatusActive {
		recordActiveTermClaims(t, res, activeClaims)
	}
}

func recordActiveTermClaims(t *core.Term, res *CheckResult, activeClaims map[string][]string) {
	lowTerm := core.TermLower(t.Term)
	activeClaims[lowTerm] = append(activeClaims[lowTerm], t.Term)
	if t.Abbreviation == "" {
		return
	}
	lowAbbr := core.TermLower(t.Abbreviation)
	if lowAbbr == lowTerm {
		res.Errors = append(res.Errors, Finding{
			Code:    "term-duplicate",
			Message: fmt.Sprintf("term %q has abbreviation %q equal to itself", t.Term, t.Abbreviation),
			IDs:     []string{},
			Terms:   []string{t.Term},
		})
		return
	}
	activeClaims[lowAbbr] = append(activeClaims[lowAbbr], t.Term)
}

func reportDuplicateTermClaims(activeClaims map[string][]string, res *CheckResult) {
	claimKeys := make([]string, 0, len(activeClaims))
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

func (c *checkState) checkRequirementDir(id string) {
	base := "requirements/" + id
	entries, err := c.repo.Store.ListDir(base)
	if err != nil {
		c.addErr("format", fmt.Sprintf("cannot read %s: %v", base, err), id)
		return
	}
	c.checkReqDirEntries(id, base, entries)

	req, reqVer := c.checkReqFile(id, base)
	if req != nil && c.cfg != nil {
		c.checkReqDeclarations(id, req)
	}
	logEntries, logValidStruct, logHeadVer := c.checkReqLog(id, base, req, reqVer)

	namedVersions, referencedAtts := collectReqRefs(req, logEntries)
	c.checkReqVersions(id, base, reqVer, logHeadVer, logValidStruct, namedVersions, referencedAtts)
	c.checkReqAttachments(id, base, req != nil && logValidStruct, referencedAtts)
}

func (c *checkState) checkReqDirEntries(id, base string, entries []DirEntry) {
	for _, e := range entries {
		switch e.Name {
		case "requirement.toml", "log.toml":
			if e.IsDir {
				c.addErr("format", fmt.Sprintf("%s/%s must be a file", base, e.Name), id)
			}
		case "versions", "attachments":
			if !e.IsDir {
				c.addErr("format", fmt.Sprintf("%s/%s must be a directory", base, e.Name), id)
			}
		default:
			c.addErr("format", fmt.Sprintf("unexpected entry %s/%s", base, e.Name), id)
		}
	}
}

func (c *checkState) checkReqFile(id, base string) (*core.Requirement, string) {
	reqBytes, err := c.repo.Store.ReadFile(base + "/requirement.toml")
	if err != nil {
		c.addErr("format", fmt.Sprintf("missing %s/requirement.toml", base), id)
		return nil, ""
	}
	parsed, perr := core.ParseRequirement(reqBytes)
	if perr != nil {
		c.addErr("format", fmt.Sprintf("%s/requirement.toml: %v", base, perr), id)
		return nil, ""
	}
	if parsed.ID != id {
		c.addErr("format", fmt.Sprintf("requirement.toml id %s does not match directory %s", core.FormatReqID(parsed.ID), core.FormatReqID(id)), id)
	}
	c.reqObjs[id] = parsed
	v, verr := parsed.Content.Version()
	if verr != nil {
		c.addErr("format", fmt.Sprintf("cannot compute version for %s: %v", core.FormatReqID(id), verr), id)
		return parsed, ""
	}
	c.reqVersions[id] = v
	return parsed, v
}

func (c *checkState) checkReqDeclarations(id string, req *core.Requirement) {
	// Check undeclared group, labels, custom fields (zzwwzztrtrynxshn:7e3dc273811a574495f2becb78433dcab4e0a7b7b172a6f281edcd7d9ce4853a)
	if len(req.Group) > 0 && !c.cfg.HasGroup(req.Group) {
		c.addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared group %s", core.FormatReqID(id), core.FormatGroupPath(req.Group)), id)
	}
	for _, l := range req.Labels {
		if !c.cfg.HasLabel(l) {
			c.addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared label %s", core.FormatReqID(id), l), id)
		}
	}
	c.checkCustomFieldsAgainstConfig(id, req.Custom, false)
	c.checkCustomFieldsAgainstConfig(id, req.Content.Custom, true)
}

func (c *checkState) checkCustomFieldsAgainstConfig(id string, fields map[string]any, inContent bool) {
	loc := ""
	if inContent {
		loc = " in content"
	}
	for k, v := range fields {
		decl, ok := c.cfg.Fields[k]
		if !ok {
			c.addErr("undeclared", fmt.Sprintf("requirement %s uses undeclared custom field %s%s", core.FormatReqID(id), k, loc), id)
			continue
		}
		if decl.Content != inContent {
			if decl.Content {
				c.addErr("format", fmt.Sprintf("custom field %s is declared as content but stored outside content in %s", k, core.FormatReqID(id)), id)
			} else {
				c.addErr("format", fmt.Sprintf("custom field %s is not declared as content but stored in content in %s", k, core.FormatReqID(id)), id)
			}
		}
		if err := core.ValidateFieldValue(decl.Type, v); err != nil {
			c.addErr("format", fmt.Sprintf("custom field %s in %s%s: %v", k, core.FormatReqID(id), loc, err), id)
		}
	}
}

func (c *checkState) checkReqLog(id, base string, req *core.Requirement, reqVer string) ([]core.LogEntry, bool, string) {
	logBytes, err := c.repo.Store.ReadFile(base + "/log.toml")
	if err != nil {
		c.badLogReqs[id] = true
		c.addErr("format", fmt.Sprintf("missing %s/log.toml", base), id)
		return nil, false, ""
	}
	logEntries, lerr := core.ParseLog(logBytes)
	if lerr != nil {
		c.badLogReqs[id] = true
		c.addErr("format", fmt.Sprintf("%s/log.toml: %v", base, lerr), id)
		return nil, false, ""
	}
	c.reqLogs[id] = logEntries
	for _, e := range logEntries {
		computed, cerr := e.ComputeID()
		if cerr != nil || computed != e.ID {
			c.addErr("log-hash", fmt.Sprintf("log entry %s in %s has wrong ID (expected %s)", e.ID, core.FormatReqID(id), computed), id)
		}
	}
	if serr := core.ValidateLogStructure(logEntries); serr != nil {
		c.badLogReqs[id] = true
		c.addErr("log-structure", fmt.Sprintf("%s/log.toml: %v", base, serr), id)
		return logEntries, false, ""
	}
	headEntry := logEntries[len(logEntries)-1]
	c.reqHeads[id] = headEntry.ID
	states, rerr := core.ReplayAllEntries(logEntries)
	if rerr != nil {
		c.addErr("log-replay", fmt.Sprintf("%s/log.toml replay failed: %v", base, rerr), id)
	} else if req != nil && reqVer != "" {
		cmpReq := dedupLinksForReplay(req)
		if merr := core.StatesMatchRequirement(states[headEntry.ID], cmpReq, reqVer); merr != nil {
			c.addErr("log-replay", fmt.Sprintf("%s: %v", core.FormatReqID(id), merr), id)
		}
	}
	return logEntries, true, headEntry.Version
}

// dedupLinksForReplay deduplicates links before replay comparison so a duplicate link
// is reported once as link-duplicate, not also as log-replay (mngysqshypmtzvpg:afb256d8806d5321c4dec8d69393e169402fbb7841810c6d33047a2764677761).
func dedupLinksForReplay(req *core.Requirement) *core.Requirement {
	if len(req.Links) <= 1 {
		return req
	}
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
	if !hasDup {
		return req
	}
	cp := *req
	cp.Links = dedup
	return &cp
}

func collectReqRefs(req *core.Requirement, logEntries []core.LogEntry) (map[string]bool, map[string]bool) {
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
	return namedVersions, referencedAtts
}

func (c *checkState) checkReqVersions(id, base, reqVer, logHeadVer string, logValidStruct bool, namedVersions, referencedAtts map[string]bool) {
	existingVerFiles := map[string]bool{}
	vEntries, err := c.repo.Store.ListDir(base + "/versions")
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			c.addErr("format", fmt.Sprintf("cannot read %s/versions: %v", base, err), id)
		}
	} else {
		for _, ve := range vEntries {
			c.checkSingleVersionFile(id, base, ve, logValidStruct, namedVersions, existingVerFiles, referencedAtts)
		}
	}
	if logValidStruct && reqVer != "" {
		for v := range namedVersions {
			// Skip reqVer and logHeadVer (which lives in requirement.toml, not versions/; mngysqshypmtzvpg)
			if v != reqVer && v != logHeadVer && !existingVerFiles[v] {
				c.addErr("version-missing", fmt.Sprintf("missing version file %s/versions/%s.toml", base, v), id)
			}
		}
	}
}

func (c *checkState) checkSingleVersionFile(id, base string, ve DirEntry, logValidStruct bool, namedVersions, existingVerFiles, referencedAtts map[string]bool) {
	if ve.IsDir || !strings.HasSuffix(ve.Name, ".toml") {
		c.addErr("format", fmt.Sprintf("unexpected entry %s/versions/%s", base, ve.Name), id)
		return
	}
	h := strings.TrimSuffix(ve.Name, ".toml")
	if !core.IsValidHash(h) {
		c.addErr("format", fmt.Sprintf("invalid version filename %s/versions/%s", base, ve.Name), id)
		return
	}
	existingVerFiles[h] = true
	vb, rerr := c.repo.Store.ReadFile(base + "/versions/" + ve.Name)
	if rerr != nil {
		c.addErr("format", fmt.Sprintf("cannot read %s/versions/%s: %v", base, ve.Name, rerr), id)
		return
	}
	vc, perr := core.ParseVersionFile(vb)
	if perr != nil {
		c.addErr("format", fmt.Sprintf("%s/versions/%s: %v", base, ve.Name, perr), id)
		return
	}
	computed, cerr := vc.Version()
	if cerr != nil || computed != h {
		c.addErr("version-hash", fmt.Sprintf("%s/versions/%s has hash %s", base, ve.Name, computed), id)
	}
	for _, a := range vc.Attachments {
		referencedAtts[a.Hash] = true
	}
	if logValidStruct && !namedVersions[h] {
		c.addErr("format", fmt.Sprintf("unused version file %s/versions/%s", base, ve.Name), id)
	}
}

func (c *checkState) checkReqAttachments(id, base string, canCheckUnref bool, referencedAtts map[string]bool) {
	existingAttFiles := map[string]bool{}
	aEntries, err := c.repo.Store.ListDir(base + "/attachments")
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			c.addErr("format", fmt.Sprintf("cannot read %s/attachments: %v", base, err), id)
		}
	} else {
		for _, ae := range aEntries {
			c.checkSingleAttachmentFile(id, base, ae, canCheckUnref, existingAttFiles, referencedAtts)
		}
	}
	sortedAtts := make([]string, 0, len(referencedAtts))
	for h := range referencedAtts {
		sortedAtts = append(sortedAtts, h)
	}
	sort.Strings(sortedAtts)
	for _, h := range sortedAtts {
		if !existingAttFiles[h] {
			c.addErr("attachment-missing", fmt.Sprintf("missing attachment file %s/attachments/%s", base, h), id)
		}
	}
}

func (c *checkState) checkSingleAttachmentFile(id, base string, ae DirEntry, canCheckUnref bool, existingAttFiles, referencedAtts map[string]bool) {
	if ae.IsDir || !core.IsValidHash(ae.Name) {
		c.addErr("format", fmt.Sprintf("unexpected entry %s/attachments/%s", base, ae.Name), id)
		return
	}
	existingAttFiles[ae.Name] = true
	ab, rerr := c.repo.Store.ReadFile(base + "/attachments/" + ae.Name)
	if rerr != nil {
		c.addErr("format", fmt.Sprintf("cannot read %s/attachments/%s: %v", base, ae.Name, rerr), id)
		return
	}
	if core.SHA256Bytes(ab) != ae.Name {
		c.addErr("attachment-hash", fmt.Sprintf("attachment %s/attachments/%s does not match its SHA-256", base, ae.Name), id)
		return
	}
	if canCheckUnref && !referencedAtts[ae.Name] {
		c.addErr("format", fmt.Sprintf("unreferenced attachment file %s/attachments/%s", base, ae.Name), id)
	}
}

func (c *checkState) checkSnapshotDir(dirName string) string {
	base := "snapshots/" + dirName
	entries, err := c.repo.Store.ListDir(base)
	if err != nil {
		c.addErr("format", fmt.Sprintf("cannot read %s: %v", base, err))
		return ""
	}
	for _, e := range entries {
		switch e.Name {
		case "meta.toml", "refs.txt", "shall.toml":
			if e.IsDir {
				c.addErr("format", fmt.Sprintf("%s/%s must be a file", base, e.Name))
			}
		default:
			c.addErr("format", fmt.Sprintf("unexpected entry %s/%s", base, e.Name))
		}
	}

	metaBytes, err := c.repo.Store.ReadFile(base + "/meta.toml")
	if err != nil {
		c.addErr("format", fmt.Sprintf("missing %s/meta.toml", base))
		return ""
	}
	meta, err := core.ParseSnapshotMeta(metaBytes)
	if err != nil {
		c.addErr("format", fmt.Sprintf("%s/meta.toml: %v", base, err))
		return ""
	}

	computedID, cerr := meta.ComputeID()
	if cerr != nil || computedID != meta.ID {
		c.addErr("snapshot-hash", fmt.Sprintf("snapshot %s id mismatch (expected %s)", dirName, computedID))
	}
	if meta.DirName() != dirName {
		c.addErr("snapshot-hash", fmt.Sprintf("snapshot directory %s does not match expected %s", dirName, meta.DirName()))
	}

	c.checkSnapshotRefs(dirName, base, meta)
	c.checkSnapshotConfig(dirName, base, meta)
	return meta.Name
}

func (c *checkState) checkSnapshotRefs(dirName, base string, meta *core.SnapshotMeta) {
	refsBytes, err := c.repo.Store.ReadFile(base + "/refs.txt")
	if err != nil {
		c.addErr("format", fmt.Sprintf("missing %s/refs.txt", base))
		return
	}
	if core.SHA256Bytes(refsBytes) != meta.Refs {
		c.addErr("snapshot-hash", fmt.Sprintf("snapshot %s refs.txt hash mismatch", dirName))
		return
	}
	refs, rerr := core.ParseSnapshotRefs(refsBytes)
	if rerr != nil {
		c.addErr("format", fmt.Sprintf("%s/refs.txt: %v", base, rerr))
		return
	}
	for _, ref := range refs {
		c.checkSingleSnapshotRef(dirName, ref)
	}
}

func (c *checkState) checkSingleSnapshotRef(dirName string, ref core.SnapshotRef) {
	if c.badLogReqs[ref.ID] {
		return
	}
	logs, ok := c.reqLogs[ref.ID]
	if !ok {
		if !c.missingReqsReported[ref.ID] {
			c.missingReqsReported[ref.ID] = true
			c.addErr("snapshot-ref", fmt.Sprintf("snapshot %s names missing requirement %s", dirName, core.FormatReqID(ref.ID)), ref.ID)
		}
		return
	}
	for _, le := range logs {
		if le.ID == ref.Head {
			if le.Version != ref.Version {
				c.addErr("snapshot-ref", fmt.Sprintf("snapshot %s version %s for %s does not match log entry %s", dirName, ref.Version, core.FormatReqID(ref.ID), ref.Head), ref.ID)
			}
			return
		}
	}
	c.addErr("snapshot-ref", fmt.Sprintf("snapshot %s names missing log entry %s for %s", dirName, ref.Head, core.FormatReqID(ref.ID)), ref.ID)
}

func (c *checkState) checkSnapshotConfig(dirName, base string, meta *core.SnapshotMeta) {
	cfgBytes, err := c.repo.Store.ReadFile(base + "/shall.toml")
	if err != nil {
		c.addErr("format", fmt.Sprintf("missing %s/shall.toml", base))
		return
	}
	if core.SHA256Bytes(cfgBytes) != meta.Config {
		c.addErr("snapshot-hash", fmt.Sprintf("snapshot %s shall.toml hash mismatch", dirName))
		return
	}
	if _, perr := core.ParseConfig(cfgBytes); perr != nil {
		c.addErr("format", fmt.Sprintf("%s/shall.toml: %v", base, perr))
	}
}

type tarjanState struct {
	reqs    map[string]*core.Requirement
	index   int
	indices map[string]int
	lowlink map[string]int
	onStack map[string]bool
	stack   []string
	cycles  [][]string
}

// findLinkCycles detects cycles across all link types using Tarjan's SCC algorithm
// (plus self-loops), returning sorted lists of requirement IDs in each cycle.
func findLinkCycles(reqs map[string]*core.Requirement) [][]string {
	ids := make([]string, 0, len(reqs))
	for id := range reqs {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	t := &tarjanState{
		reqs:    reqs,
		indices: map[string]int{},
		lowlink: map[string]int{},
		onStack: map[string]bool{},
	}
	for _, id := range ids {
		if _, visited := t.indices[id]; !visited {
			t.strongConnect(id)
		}
	}
	return t.cycles
}

func (t *tarjanState) strongConnect(v string) {
	t.indices[v] = t.index
	t.lowlink[v] = t.index
	t.index++
	t.stack = append(t.stack, v)
	t.onStack[v] = true

	t.visitNeighbors(v)

	if t.lowlink[v] == t.indices[v] {
		t.popSCC(v)
	}
}

func (t *tarjanState) visitNeighbors(v string) {
	req := t.reqs[v]
	if req == nil {
		return
	}
	for _, l := range req.Links {
		w := l.Target
		if _, exists := t.reqs[w]; !exists {
			continue
		}
		if _, visited := t.indices[w]; !visited {
			t.strongConnect(w)
			if t.lowlink[w] < t.lowlink[v] {
				t.lowlink[v] = t.lowlink[w]
			}
		} else if t.onStack[w] && t.indices[w] < t.lowlink[v] {
			t.lowlink[v] = t.indices[w]
		}
	}
}

func (t *tarjanState) popSCC(root string) {
	var scc []string
	for {
		w := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.onStack[w] = false
		scc = append(scc, w)
		if w == root {
			break
		}
	}
	if len(scc) > 1 {
		sort.Strings(scc)
		t.cycles = append(t.cycles, scc)
		return
	}
	if len(scc) == 1 && hasSelfLoop(t.reqs[scc[0]], scc[0]) {
		t.cycles = append(t.cycles, scc)
	}
}

func hasSelfLoop(req *core.Requirement, id string) bool {
	if req == nil {
		return false
	}
	for _, l := range req.Links {
		if l.Target == id {
			return true
		}
	}
	return false
}

// formatReqIDs returns the IDs as they appear in messages, with req- in front
// (gnykrqqtksgxgvxy:7183e00256dba98b67f4a7656e1acdca3e5a941267d74f19c6c120fbdf76d301).
func formatReqIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = core.FormatReqID(id)
	}
	return out
}
