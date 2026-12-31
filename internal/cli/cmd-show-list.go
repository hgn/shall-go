package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdShow implements `shall show <id|anchor> [--full] [--log] [--versions] [--snapshot <snap>] [--attachment <name>] [--json]`.
// Ref: knxwggrvykwthnjy:990dceed41b4a19b873d8e6fd239223d2a09aca44f67d7a15e4bd6d84ce11612, hqtkkkqrwyrpmhrj:ad2b36fdbefd2e4457d932537546f5090ca420cce6bada5cfb3893c0605ec968, xqqzpvtvwxtwyphk:fecb171beca281b7c1b04c4fdc532a65c9e3ed1e4ee55053df6433f57eef09f8, tjhrngnvzjkyjmwv:d7b9c7bc3a734d9629273a1eb5e94b347a1c32034da30652a9f898f00b5e858b, mwjnrvmkrskwvrpw:506bbd7f504a2e5afbfcc552016ab52c87bbe153bdace9f414753f0882c82a77, pxprqxqjzywphnwy:039476b2e82c66c7df764162fcb2b1fee009c24f678cf906b8ec2bfe561a9dd3, rmhvsnywhswvkrhv:fce8b0811f505589d82b145df6206a0761a2ec83847b9d32845cbf5b025f5c2e, wkpythxvvhqwrkng:9455bd2605fc96a19f0a417afcf0f467254347bcd54b424466b5c29c23790ede, grxzpgzmtvsjpxzr:93621ae7f513d879b129c5f412a86199b2a03886d4293fe32ee8d79d6663b52c, gjwvvpgkskvrhzmx:bea75c13a65555806c3e82bf84ba3d81bb167892dc6bbb52b0c4f7e085ae38b7, stpzqjwjrvsqjhhn:45f2c71841a5e68e66f657f9a884697acbac71f30e6ab598d66a9bbc6f60ae75, zrgtxjpnkwqjhtmp:27fe6dc1e9d06f58c803d7243dbf1764f706458c0143b0304d84130da8720e86, gyyyhjxkrzwnjsjp:e77db0d2e59717c2deb442ad72bf77aad2f60c6d49184fa8158ef51465ca0497
func (a *App) cmdShow(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "full", IsBool: true},
		{Name: "log", IsBool: true},
		{Name: "versions", IsBool: true},
		{Name: "snapshot"},
		{Name: "attachment"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall show <id or anchor> [options]")
	}

	viewRepo, extraErrors, err := a.openViewRepoForSnapshot(p)
	if err != nil {
		return 2, err
	}
	lr, fullID, displayContent, displayVer, isCurrent, err := resolveShowTarget(viewRepo, p.Args[0], p.HasFlag("snapshot"), extraErrors)
	if err != nil {
		return 2, err
	}

	if p.HasFlag("attachment") {
		return a.outputShowAttachment(lr, fullID, displayContent, p.Flags["attachment"], p.Bools["json"])
	}

	var reqErrors []repo.Finding
	reqErrors = append(reqErrors, extraErrors...)
	if !p.HasFlag("snapshot") && lr.Partner == "" {
		reqErrors = append(reqErrors, viewRepo.Check().ErrorsForRequirement(fullID)...)
	}
	notices := buildViewAttachmentsNotice(fullID, displayContent.Attachments, lr.Req.Attachments)

	opts := repo.ViewOptions{
		ShowDefault: true,
		Full:        p.Bools["full"],
		IncludeLog:  p.Bools["log"],
		IncludeVers: p.Bools["versions"],
	}
	reqMap := repo.BuildReqMap(viewRepo, viewRepo.Config, lr, displayContent, displayVer, opts)

	if p.Bools["json"] {
		out := map[string]any{"requirement": reqMap, "current": isCurrent}
		if len(notices) > 0 {
			out["notices"] = notices
		}
		if len(reqErrors) > 0 {
			out["errors"] = reqErrors
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	a.printShowText(showView{
		repo:      viewRepo,
		lr:        lr,
		content:   displayContent,
		version:   displayVer,
		isCurrent: isCurrent,
		full:      p.Bools["full"],
		showLog:   p.Bools["log"],
		showVers:  p.Bools["versions"],
		reqMap:    reqMap,
	})
	if len(reqErrors) > 0 || len(notices) > 0 {
		PrintFindingsText(a.Stdout, reqErrors, notices)
	}
	return 0, nil
}

func (a *App) openViewRepoForSnapshot(p *ParsedArgs) (*repo.Repository, []repo.Finding, error) {
	r, err := a.openToRead()
	if err != nil {
		return nil, nil, err
	}
	if !p.HasFlag("snapshot") {
		return r, nil, nil
	}
	snap, err := r.ResolveSnapshot(p.Flags["snapshot"])
	if err != nil {
		return nil, nil, err
	}
	sr, sErrs, err := r.ReconstructAtSnapshot(snap)
	if err != nil {
		return nil, nil, err
	}
	return sr, sErrs, nil
}

func resolveShowTarget(viewRepo *repo.Repository, arg string, hasSnap bool, extraErrors []repo.Finding) (*repo.LoadedReq, string, core.Content, string, bool, error) {
	idPart, verPart := arg, ""
	if idx := strings.IndexByte(arg, ':'); idx >= 0 {
		idPart, verPart = arg[:idx], arg[idx+1:]
		if hasSnap {
			return nil, "", core.Content{}, "", false, errors.New("cannot specify both an anchor version and --snapshot")
		}
	}
	fullID, err := viewRepo.ResolveID(idPart, true)
	if err != nil {
		return nil, "", core.Content{}, "", false, err
	}
	lr, _ := viewRepo.FindRequirement(fullID)
	if lr.Req == nil {
		findings := append(append([]repo.Finding(nil), extraErrors...), viewRepo.Check().ErrorsForRequirement(fullID)...)
		if len(findings) == 0 {
			findings = append(findings, repo.Finding{Code: "format", Message: fmt.Sprintf("requirement %s cannot be parsed", core.FormatReqID(fullID)), IDs: []string{fullID}})
		}
		return nil, "", core.Content{}, "", false, ErrWithFindings(fmt.Sprintf("requirement %s cannot be parsed", core.FormatReqID(fullID)), findings)
	}
	displayVer, displayContent, isCurrent := lr.Version, lr.Req.Content, true
	if verPart != "" {
		resolvedVer, err := repo.ResolveVersion(lr, verPart)
		if err != nil {
			return nil, "", core.Content{}, "", false, err
		}
		displayVer = resolvedVer
		displayContent = lr.Versions[resolvedVer]
		isCurrent = displayVer == lr.Version
	}
	return lr, fullID, displayContent, displayVer, isCurrent, nil
}

func (a *App) outputShowAttachment(lr *repo.LoadedReq, fullID string, displayContent core.Content, attName string, jsonMode bool) (int, error) {
	var found *core.Attachment
	for i := range displayContent.Attachments {
		if displayContent.Attachments[i].Name == attName {
			found = &displayContent.Attachments[i]
			break
		}
	}
	if found == nil {
		for i := range lr.Req.Attachments {
			if lr.Req.Attachments[i].Name == attName {
				found = &lr.Req.Attachments[i]
				break
			}
		}
	}
	if found == nil {
		return 2, fmt.Errorf("attachment %q not found on requirement %s", attName, core.FormatReqID(fullID))
	}
	data, err := lr.Store.ReadFile("requirements/" + fullID + "/attachments/" + found.Hash)
	if err != nil {
		return 2, fmt.Errorf("attachment file missing: %w", err)
	}
	if core.SHA256Bytes(data) != found.Hash {
		return 2, fmt.Errorf("attachment %q hash mismatch", attName)
	}
	if jsonMode {
		return 0, WriteJSON(a.Stdout, map[string]any{
			"attachment": map[string]any{
				"name":        found.Name,
				"type":        found.Type,
				"hash":        found.Hash,
				"description": found.Description,
				"size":        len(data),
				"data":        base64.StdEncoding.EncodeToString(data),
			},
		})
	}
	if IsTerminal(a.Stdout) && core.IsBinaryData(data) {
		return 2, fmt.Errorf("refusing to write binary attachment %q to terminal (redirect output to a file)", attName)
	}
	if _, err := a.Stdout.Write(data); err != nil {
		return 2, err
	}
	return 0, nil
}

func buildViewAttachmentsNotice(fullID string, binding, illus []core.Attachment) []repo.Finding {
	allAtts := append(append([]core.Attachment(nil), binding...), illus...)
	if len(allAtts) == 0 {
		return nil
	}
	cmds := make([]string, 0, len(allAtts))
	for _, att := range allAtts {
		cmds = append(cmds, fmt.Sprintf("shall show %s --attachment %s > %s", core.FormatReqID(fullID), att.Name, att.Name))
	}
	return []repo.Finding{{
		Code:    "view-attachments",
		Message: "Look at the attachments before working with this requirement: " + strings.Join(cmds, "; "),
		IDs:     []string{fullID},
	}}
}

type showView struct {
	repo      *repo.Repository
	lr        *repo.LoadedReq
	content   core.Content
	version   string
	isCurrent bool
	full      bool
	showLog   bool
	showVers  bool
	reqMap    map[string]any
}

func (a *App) printShowText(v showView) {
	idLen := MinUniquePrefixLen(allRepoIDs(v.repo), 8)
	verHashes := make([]string, 0, len(v.lr.Versions))
	for vh := range v.lr.Versions {
		verHashes = append(verHashes, vh)
	}
	verLen := MinUniquePrefixLen(verHashes, 4)

	header := fmt.Sprintf("%s:%s  [%s]", core.FormatShortReqID(v.lr.ID, idLen), Shorten(v.version, verLen), v.lr.Req.Status)
	if !v.isCurrent {
		header += " (not current)"
	}
	if v.lr.Partner != "" {
		header += fmt.Sprintf(" (partner: %s)", v.lr.Partner)
	}
	outln(a.Stdout, header)
	if len(v.lr.Req.Group) > 0 {
		outf(a.Stdout, "group:     %s\n", core.FormatGroupPath(v.lr.Req.Group))
	}
	if len(v.lr.Req.Labels) > 0 {
		outf(a.Stdout, "labels:    %s\n", strings.Join(v.lr.Req.Labels, ", "))
	}
	if modified := v.lr.FormatModified(core.FormatTextDate); modified != "" {
		outf(a.Stdout, "modified:  %s\n", modified)
	}
	outf(a.Stdout, "\n%s\n", v.content.Text)
	if v.content.Formal != "" {
		outf(a.Stdout, "\nformal (%s):\n%s\n", v.content.FormalLanguage, v.content.Formal)
	}
	if v.full && v.lr.Req.Rationale != "" {
		outf(a.Stdout, "\nrationale:\n%s\n", v.lr.Req.Rationale)
	}
	printShowAttachmentsText(a.Stdout, v.lr, "\nbinding attachments:", v.content.Attachments)
	printShowAttachmentsText(a.Stdout, v.lr, "\nillustrations:", v.lr.Req.Attachments)
	printShowLinksAndHistoryText(a.Stdout, v.repo, v.lr, idLen, verLen, v.full, v.showLog, v.showVers)
	if omitted, ok := v.reqMap["omitted"].([]string); ok && len(omitted) > 0 {
		outf(a.Stdout, "\nomitted: %s\n", strings.Join(omitted, ", "))
	}
}

func printShowAttachmentsText(w io.Writer, lr *repo.LoadedReq, heading string, atts []core.Attachment) {
	if len(atts) == 0 {
		return
	}
	outln(w, heading)
	for _, att := range atts {
		sz, _ := lr.AttachmentSize(att.Hash)
		outf(w, "  %s (%s, %d bytes): %s\n", att.Name, att.Type, sz, att.Description)
	}
}

func printShowLinksAndHistoryText(w io.Writer, r *repo.Repository, lr *repo.LoadedReq, idLen, verLen int, full, showLog, showVers bool) {
	if len(lr.Req.Links) > 0 {
		outln(w, "\nlinks:")
		for _, l := range lr.Req.Links {
			outf(w, "  %s %s\n", l.Type, core.FormatShortReqID(l.Target, idLen))
		}
	}
	if full {
		if bl := r.ComputeBacklinks(lr.ID); len(bl) > 0 {
			outln(w, "\nbacklinks:")
			for _, b := range bl {
				outf(w, "  %s <- %s\n", b.Type, core.FormatShortReqID(b.Source, idLen))
			}
		}
	}
	if showLog && len(lr.Log) > 0 {
		eHashes := make([]string, len(lr.Log))
		for i, e := range lr.Log {
			eHashes[i] = e.ID
		}
		eLen := MinUniquePrefixLen(eHashes, 4)
		outln(w, "\nlog:")
		for _, e := range lr.Log {
			ag := ""
			if e.Agent != "" {
				ag = " [" + e.Agent + "]"
			}
			outf(w, "  %s  %s  %s%s  %s\n", Shorten(e.ID, eLen), core.FormatTextDate(e.Date), e.Author, ag, e.Message)
		}
	}
	if showVers && len(lr.Versions) > 0 {
		outln(w, "\nversions:")
		vhs := make([]string, 0, len(lr.Versions))
		for vh := range lr.Versions {
			vhs = append(vhs, vh)
		}
		sort.Strings(vhs)
		for _, vh := range vhs {
			outf(w, "  %s: %s\n", Shorten(vh, verLen), firstLine(lr.Versions[vh].Text))
		}
	}
}

func allRepoIDs(r *repo.Repository) []string {
	ids := make([]string, 0, len(r.Reqs))
	for id := range r.Reqs {
		ids = append(ids, id)
	}
	return ids
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return s[:idx]
	}
	return s
}

// cmdList implements `shall list [--all] [--full] [--group <g>] [--labels <l,...>] [--filter <cel>] [--snapshot <snap>] [--json]`.
// Ref: kzrmstwxtwyqygps:27fdff2b35a14dc9f2ff3d54524b1c79655d7b017113f921b65a538c6a5bb909, xvzzhsqjqgwyyrsk:0a9a3901c92a173182dde8d08c441051185d98c19b0b74361efa1d661e44e82f, mqtyzxqktrhvjqmq:4b4953cb772ee2a896c4b65cd4bac44ba29a560535bcd710f64ed870aaa9ff78, jqsnsjknhvhkhhmy:defdb12590787d1d3e87ec75bac40913c04c64338c30c2625a7d17e956330b9a, kthghysgktwxtjzv:45e69264915e8251c4d79f0ae4b7a0647114c2fbdb77d95580b279f6408b8383, xzrhzhgzkxstvptp:b972064f277adc891406ea987051ae3f66fc6c4b5e64a1c076f8f44f215f1fb2, rmjhytjxwsvzsmjn:8410483745f6f9c11104d0802ad44067b1f701affd64be408add369b2c87da02, rnzrzrpsxskwnhpn:724c150fdd01d870e20341620a06e5ea9d13e48eadf2ecb84f7990b36537f937, kgzswphrkphkryjs:d6a2c3e254cc9b85ae1bbfc04b2de4a7b466fca25f899ff081e6f4310e7ab890, mgtmrpspyrnhtgtk:115019c6d2dc4e6a4d7ffc2be426b5788c48559d037b6d78af62a88a3631a118, wxphsxnmkrxwxzkm:c33bb7de656d49130738129d3cabe5de8625ce42751742419d379afdcd166530, xtswmrntrpttjyyh:4a8790a28d45ae4ebe83a7ceb60a26be441241b3f25e71ab3f686f51ea7a63aa, wznkqkrvtppygmwn:ec00c57e8cf20c55d7b2b0485f7a026130ecb7785b4bcf840ca00daa0232900e
func (a *App) cmdList(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "all", IsBool: true},
		{Name: "full", IsBool: true},
		{Name: "group"},
		{Name: "labels"},
		{Name: "filter"},
		{Name: "snapshot"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, errors.New("list takes no positional arguments")
	}

	viewRepo, extraErrors, err := a.openViewRepoForSnapshot(p)
	if err != nil {
		return 2, err
	}
	cfg := viewRepo.Config
	if cfg == nil {
		cfg = core.DefaultConfig()
	}

	matched, endedCount, err := selectFilteredRequirements(viewRepo, cfg, p)
	if err != nil {
		return 2, err
	}
	outErrors := collectListErrors(viewRepo, matched, extraErrors, p.HasFlag("snapshot"))
	listSnapshots := p.Bools["all"] && !p.HasFlag("snapshot") && !p.HasFlag("filter") && !p.HasFlag("group") && !p.HasFlag("labels")

	if p.Bools["json"] {
		return a.outputListJSON(viewRepo, cfg, matched, endedCount, listSnapshots, p.Bools["full"], outErrors)
	}
	a.printListTable(viewRepo, matched)
	if listSnapshots && len(viewRepo.Snapshots) > 0 {
		outln(a.Stdout, "\nSnapshots:")
		for _, s := range viewRepo.Snapshots {
			outf(a.Stdout, "  %s  %s  %s  (%d requirements)\n", s.DirName, s.Meta.Name, core.FormatTextDate(s.Meta.Date), len(s.Refs))
		}
	}
	if len(outErrors) > 0 {
		PrintFindingsText(a.Stdout, outErrors, nil)
	}
	return 0, nil
}

func selectFilteredRequirements(viewRepo *repo.Repository, cfg *core.Config, p *ParsedArgs) ([]*repo.LoadedReq, int, error) {
	filterGroup, filterLabels, celEval, err := parseListFilters(cfg, p)
	if err != nil {
		return nil, 0, err
	}
	allReqs := sortedLoadedReqs(viewRepo)

	var matched []*repo.LoadedReq
	endedCount := 0
	for _, lr := range allReqs {
		if len(filterGroup) > 0 && !core.GroupHasPrefix(lr.Req.Group, filterGroup) {
			continue
		}
		if len(filterLabels) > 0 && !hasAllLabels(lr.Req.Labels, filterLabels) {
			continue
		}
		if celEval != nil {
			celReq := repo.BuildReqMap(viewRepo, cfg, lr, lr.Req.Content, lr.Version, repo.ViewOptions{ForCEL: true})
			ok, ferr := celEval(celReq)
			if ferr != nil {
				return nil, 0, ferr
			}
			if !ok {
				continue
			}
		}
		if !p.Bools["all"] && (lr.Req.Status == core.StatusRejected || lr.Req.Status == core.StatusRetired) {
			endedCount++
			continue
		}
		matched = append(matched, lr)
	}
	return matched, endedCount, nil
}

func parseListFilters(cfg *core.Config, p *ParsedArgs) ([]string, []string, func(map[string]any) (bool, error), error) {
	var filterGroup []string
	if p.HasFlag("group") {
		gp, err := core.ParseGroupPath(p.Flags["group"])
		if err != nil || len(gp) == 0 {
			return nil, nil, nil, fmt.Errorf("invalid group %q", p.Flags["group"])
		}
		if !cfg.HasGroup(gp) {
			return nil, nil, nil, fmt.Errorf("group %q is not declared", p.Flags["group"])
		}
		filterGroup = gp
	}

	var filterLabels []string
	if p.HasFlag("labels") {
		raw := strings.TrimSpace(p.Flags["labels"])
		if raw == "" {
			return nil, nil, nil, errors.New("--labels must not be empty")
		}
		seenL := map[string]bool{}
		for _, l := range strings.Split(raw, ",") {
			l = strings.TrimSpace(l)
			if !core.IsValidName(l) || !cfg.HasLabel(l) {
				return nil, nil, nil, fmt.Errorf("label %q is not declared", l)
			}
			if seenL[l] {
				return nil, nil, nil, fmt.Errorf("label %q given more than once", l)
			}
			seenL[l] = true
			filterLabels = append(filterLabels, l)
		}
	}

	var celEval func(map[string]any) (bool, error)
	if p.HasFlag("filter") {
		fn, err := compileCELFilter(p.Flags["filter"])
		if err != nil {
			return nil, nil, nil, err
		}
		celEval = fn
	}
	return filterGroup, filterLabels, celEval, nil
}

func sortedLoadedReqs(viewRepo *repo.Repository) []*repo.LoadedReq {
	var allReqs []*repo.LoadedReq
	for _, lr := range viewRepo.Reqs {
		if lr.Req != nil {
			allReqs = append(allReqs, lr)
		}
	}
	sort.Slice(allReqs, func(i, j int) bool {
		gi, gj := allReqs[i].Req.Group, allReqs[j].Req.Group
		if len(gi) == 0 && len(gj) > 0 {
			return false
		}
		if len(gi) > 0 && len(gj) == 0 {
			return true
		}
		if cmp := core.CompareGroupPaths(gi, gj); cmp != 0 {
			return cmp < 0
		}
		return allReqs[i].ID < allReqs[j].ID
	})
	return allReqs
}

func collectListErrors(viewRepo *repo.Repository, matched []*repo.LoadedReq, extraErrors []repo.Finding, hasSnap bool) []repo.Finding {
	outErrors := append([]repo.Finding(nil), extraErrors...)
	if hasSnap {
		return outErrors
	}
	chk := viewRepo.Check()
	matchedSet := map[string]bool{}
	for _, lr := range matched {
		matchedSet[lr.ID] = true
	}
	for id, lr := range viewRepo.Reqs {
		if lr.Req == nil {
			matchedSet[id] = true
		}
	}
	for _, e := range chk.Errors {
		for _, id := range e.IDs {
			if matchedSet[id] {
				outErrors = append(outErrors, e)
				break
			}
		}
	}
	return outErrors
}

func (a *App) outputListJSON(viewRepo *repo.Repository, cfg *core.Config, matched []*repo.LoadedReq, endedCount int, listSnapshots, full bool, outErrors []repo.Finding) (int, error) {
	reqObjs := make([]map[string]any, 0, len(matched))
	opts := repo.ViewOptions{ShowDefault: false, Full: full}
	for _, lr := range matched {
		reqObjs = append(reqObjs, repo.BuildReqMap(viewRepo, cfg, lr, lr.Req.Content, lr.Version, opts))
	}
	out := map[string]any{
		"requirements": reqObjs,
		"ended":        endedCount,
	}
	if listSnapshots {
		snaps := make([]map[string]any, 0, len(viewRepo.Snapshots))
		for _, s := range viewRepo.Snapshots {
			snaps = append(snaps, snapshotToJSON(s))
		}
		out["snapshots"] = snaps
	}
	if len(outErrors) > 0 {
		out["errors"] = outErrors
	}
	return 0, WriteJSON(a.Stdout, out)
}

func hasAllLabels(have, want []string) bool {
	set := make(map[string]bool, len(have))
	for _, l := range have {
		set[l] = true
	}
	for _, l := range want {
		if !set[l] {
			return false
		}
	}
	return true
}

func (a *App) printListTable(r *repo.Repository, items []*repo.LoadedReq) {
	idLen := MinUniquePrefixLen(allRepoIDs(r), 8)
	var allVers []string
	for _, lr := range items {
		for v := range lr.Versions {
			allVers = append(allVers, v)
		}
	}
	verLen := MinUniquePrefixLen(allVers, 4)

	type row struct {
		anchor string
		status string
		group  string
		labels string
		mod    string
		text   string
	}
	rows := make([]row, len(items))
	wAnchor, wStatus, wGroup, wLabels, wMod := len("ID"), len("STATUS"), len("GROUP"), len("LABELS"), len("MODIFIED")
	for i, lr := range items {
		r := row{
			anchor: core.FormatShortReqID(lr.ID, idLen) + ":" + Shorten(lr.Version, verLen),
			status: lr.Req.Status,
			group:  core.FormatGroupPath(lr.Req.Group),
			labels: strings.Join(lr.Req.Labels, ","),
			mod:    lr.FormatModified(core.FormatTextDate),
			text:   strings.ReplaceAll(lr.Req.Content.Text, "\n", " "),
		}
		if len(r.anchor) > wAnchor {
			wAnchor = len(r.anchor)
		}
		if len(r.status) > wStatus {
			wStatus = len(r.status)
		}
		if len(r.group) > wGroup {
			wGroup = len(r.group)
		}
		if len(r.labels) > wLabels {
			wLabels = len(r.labels)
		}
		if len(r.mod) > wMod {
			wMod = len(r.mod)
		}
		rows[i] = r
	}

	termWidth := TerminalWidth(a.Stdout)
	prefixWidth := wAnchor + 2 + wStatus + 2 + wGroup + 2 + wLabels + 2 + wMod + 2
	availText := termWidth - prefixWidth
	if availText < 10 {
		availText = 10
	}

	outf(a.Stdout, "%-*s  %-*s  %-*s  %-*s  %-*s  %s\n",
		wAnchor, "ID", wStatus, "STATUS", wGroup, "GROUP", wLabels, "LABELS", wMod, "MODIFIED", "TEXT")
	for _, r := range rows {
		txt := truncateRunes(r.text, availText)
		outf(a.Stdout, "%-*s  %-*s  %-*s  %-*s  %-*s  %s\n",
			wAnchor, r.anchor, wStatus, r.status, wGroup, r.group, wLabels, r.labels, wMod, r.mod, txt)
	}
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

func snapshotToJSON(s *repo.LoadedSnapshot) map[string]any {
	m := map[string]any{
		"id":           s.Meta.ID,
		"name":         s.Meta.Name,
		"date":         core.FormatUTCDate(s.Meta.Date),
		"author":       s.Meta.Author,
		"requirements": len(s.Refs),
	}
	if s.Meta.Description != "" {
		m["description"] = s.Meta.Description
	}
	if s.Meta.Agent != "" {
		m["agent"] = s.Meta.Agent
	}
	return m
}
