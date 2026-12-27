package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdShow implements `shall show <id|anchor> [--full] [--log] [--versions] [--snapshot <snap>] [--attachment <name>] [--json]`.
// Ref: 35dc008b, 17a33378, d77f6bab, a218505b, 4c258b43, 6d687d72, 841b95ec, c36ea1db, 08df60f4, 02cbb603, 9a6f72c2, f80ad265, 0eee12d3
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
	jsonMode := p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	viewRepo := r
	var extraErrors []repo.Finding
	if p.HasFlag("snapshot") {
		snap, err := r.ResolveSnapshot(p.Flags["snapshot"])
		if err != nil {
			return 2, err
		}
		sr, sErrs, err := r.ReconstructAtSnapshot(snap)
		if err != nil {
			return 2, err
		}
		viewRepo = sr
		extraErrors = append(extraErrors, sErrs...)
	}

	// Parse <id> or <id>:<version>
	arg := p.Args[0]
	idPart := arg
	verPart := ""
	if idx := strings.IndexByte(arg, ':'); idx >= 0 {
		idPart = arg[:idx]
		verPart = arg[idx+1:]
		if p.HasFlag("snapshot") {
			return 2, errors.New("cannot specify both an anchor version and --snapshot")
		}
	}

	fullID, err := viewRepo.ResolveID(idPart, true)
	if err != nil {
		return 2, err
	}
	lr, _ := viewRepo.FindRequirement(fullID)
	if lr.Req == nil {
		chk := viewRepo.Check()
		findings := append(extraErrors, chk.ErrorsForRequirement(fullID)...)
		if len(findings) == 0 {
			findings = append(findings, repo.Finding{
				Code:    "format",
				Message: fmt.Sprintf("requirement %s cannot be parsed", fullID),
				IDs:     []string{fullID},
			})
		}
		return 2, ErrWithFindings(fmt.Sprintf("requirement %s cannot be parsed", fullID), findings)
	}

	displayVer := lr.Version
	displayContent := lr.Req.Content
	isCurrent := true
	if verPart != "" {
		resolvedVer, err := repo.ResolveVersion(lr, verPart)
		if err != nil {
			return 2, err
		}
		displayVer = resolvedVer
		displayContent = lr.Versions[resolvedVer]
		isCurrent = (displayVer == lr.Version)
	}

	// Handle --attachment <name>
	if p.HasFlag("attachment") {
		attName := p.Flags["attachment"]
		// Content attachments first, then current illustrations (6d687d72)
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
			return 2, fmt.Errorf("attachment %q not found on requirement %s", attName, fullID)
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
		_, err = a.Stdout.Write(data)
		if err != nil {
			return 2, err
		}
		return 0, nil
	}

	// Collect requirement-specific errors (0eee12d3)
	var reqErrors []repo.Finding
	reqErrors = append(reqErrors, extraErrors...)
	if !p.HasFlag("snapshot") && lr.Partner == "" {
		chk := viewRepo.Check()
		reqErrors = append(reqErrors, chk.ErrorsForRequirement(fullID)...)
	}

	// view-attachments notice (f80ad265)
	var notices []repo.Finding
	allAtts := append(append([]core.Attachment(nil), displayContent.Attachments...), lr.Req.Attachments...)
	if len(allAtts) > 0 {
		var cmds []string
		for _, att := range allAtts {
			cmds = append(cmds, fmt.Sprintf("shall show %s --attachment %s > %s", fullID, att.Name, att.Name))
		}
		notices = append(notices, repo.Finding{
			Code:    "view-attachments",
			Message: "Look at the attachments before working with this requirement: " + strings.Join(cmds, "; "),
			IDs:     []string{fullID},
		})
	}

	opts := repo.ViewOptions{
		ShowDefault: true,
		Full:        p.Bools["full"],
		IncludeLog:  p.Bools["log"],
		IncludeVers: p.Bools["versions"],
	}
	reqMap := repo.BuildReqMap(viewRepo, viewRepo.Config, lr, displayContent, displayVer, opts)

	if jsonMode {
		out := map[string]any{
			"requirement": reqMap,
			"current":     isCurrent,
		}
		if len(notices) > 0 {
			out["notices"] = notices
		}
		if len(reqErrors) > 0 {
			out["errors"] = reqErrors
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	// Text output
	a.printShowText(viewRepo, lr, displayContent, displayVer, isCurrent, p.Bools["full"], p.Bools["log"], p.Bools["versions"], reqMap)
	if len(reqErrors) > 0 || len(notices) > 0 {
		PrintFindingsText(a.Stdout, reqErrors, notices)
	}
	return 0, nil
}

func (a *App) printShowText(r *repo.Repository, lr *repo.LoadedReq, c core.Content, ver string, isCurrent, full, showLog, showVers bool, reqMap map[string]any) {
	idLen := MinUniquePrefixLen(allRepoIDs(r), 8)
	var verHashes []string
	for v := range lr.Versions {
		verHashes = append(verHashes, v)
	}
	verLen := MinUniquePrefixLen(verHashes, 4)

	header := fmt.Sprintf("%s:%s  [%s]", Shorten(lr.ID, idLen), Shorten(ver, verLen), lr.Req.Status)
	if !isCurrent {
		header += " (not current)"
	}
	if lr.Partner != "" {
		header += fmt.Sprintf(" (partner: %s)", lr.Partner)
	}
	fmt.Fprintln(a.Stdout, header)
	if len(lr.Req.Group) > 0 {
		fmt.Fprintf(a.Stdout, "group:     %s\n", core.FormatGroupPath(lr.Req.Group))
	}
	if len(lr.Req.Labels) > 0 {
		fmt.Fprintf(a.Stdout, "labels:    %s\n", strings.Join(lr.Req.Labels, ", "))
	}
	fmt.Fprintf(a.Stdout, "modified:  %s\n", core.FormatTextDate(lr.Modified))
	fmt.Fprintf(a.Stdout, "\n%s\n", c.Text)
	if c.Formal != "" {
		fmt.Fprintf(a.Stdout, "\nformal (%s):\n%s\n", c.FormalLanguage, c.Formal)
	}
	if full && lr.Req.Rationale != "" {
		fmt.Fprintf(a.Stdout, "\nrationale:\n%s\n", lr.Req.Rationale)
	}
	if len(c.Attachments) > 0 {
		fmt.Fprintln(a.Stdout, "\nbinding attachments:")
		for _, att := range c.Attachments {
			sz, _ := lr.AttachmentSize(att.Hash)
			fmt.Fprintf(a.Stdout, "  %s (%s, %d bytes): %s\n", att.Name, att.Type, sz, att.Description)
		}
	}
	if len(lr.Req.Attachments) > 0 {
		fmt.Fprintln(a.Stdout, "\nillustrations:")
		for _, att := range lr.Req.Attachments {
			sz, _ := lr.AttachmentSize(att.Hash)
			fmt.Fprintf(a.Stdout, "  %s (%s, %d bytes): %s\n", att.Name, att.Type, sz, att.Description)
		}
	}
	if len(lr.Req.Links) > 0 {
		fmt.Fprintln(a.Stdout, "\nlinks:")
		for _, l := range lr.Req.Links {
			fmt.Fprintf(a.Stdout, "  %s %s\n", l.Type, Shorten(l.Target, idLen))
		}
	}
	if full {
		bl := r.ComputeBacklinks(lr.ID)
		if len(bl) > 0 {
			fmt.Fprintln(a.Stdout, "\nbacklinks:")
			for _, b := range bl {
				fmt.Fprintf(a.Stdout, "  %s <- %s\n", b.Type, Shorten(b.Source, idLen))
			}
		}
	}
	if showLog && len(lr.Log) > 0 {
		var eHashes []string
		for _, e := range lr.Log {
			eHashes = append(eHashes, e.ID)
		}
		eLen := MinUniquePrefixLen(eHashes, 4)
		fmt.Fprintln(a.Stdout, "\nlog:")
		for _, e := range lr.Log {
			ag := ""
			if e.Agent != "" {
				ag = " [" + e.Agent + "]"
			}
			fmt.Fprintf(a.Stdout, "  %s  %s  %s%s  %s\n", Shorten(e.ID, eLen), core.FormatTextDate(e.Date), e.Author, ag, e.Message)
		}
	}
	if showVers && len(lr.Versions) > 0 {
		fmt.Fprintln(a.Stdout, "\nversions:")
		var vhs []string
		for vh := range lr.Versions {
			vhs = append(vhs, vh)
		}
		sort.Strings(vhs)
		for _, vh := range vhs {
			fmt.Fprintf(a.Stdout, "  %s: %s\n", Shorten(vh, verLen), firstLine(lr.Versions[vh].Text))
		}
	}
	// Mention omitted parts (95081a76)
	if omitted, ok := reqMap["omitted"].([]string); ok && len(omitted) > 0 {
		fmt.Fprintf(a.Stdout, "\nomitted: %s\n", strings.Join(omitted, ", "))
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
// Ref: 3f849acd, dbff1972, 47aefd73, 27959235, 3a101e90, df81f10f, 8421ea2d, 85f8f869, 30f9c618, 40a48696, cd619d54, da9c485a, cf53738b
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
	jsonMode := p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	viewRepo := r
	var extraErrors []repo.Finding
	if p.HasFlag("snapshot") {
		snap, err := r.ResolveSnapshot(p.Flags["snapshot"])
		if err != nil {
			return 2, err
		}
		sr, sErrs, err := r.ReconstructAtSnapshot(snap)
		if err != nil {
			return 2, err
		}
		viewRepo = sr
		extraErrors = append(extraErrors, sErrs...)
	}

	cfg := viewRepo.Config
	if cfg == nil {
		cfg = core.DefaultConfig()
	}

	// Validate --group and --labels against configuration (df81f10f)
	var filterGroup []string
	if p.HasFlag("group") {
		gp, err := core.ParseGroupPath(p.Flags["group"])
		if err != nil || len(gp) == 0 {
			return 2, fmt.Errorf("invalid group %q", p.Flags["group"])
		}
		if !cfg.HasGroup(gp) {
			return 2, fmt.Errorf("group %q is not declared", p.Flags["group"])
		}
		filterGroup = gp
	}

	var filterLabels []string
	if p.HasFlag("labels") {
		raw := strings.TrimSpace(p.Flags["labels"])
		if raw == "" {
			return 2, errors.New("--labels must not be empty")
		}
		seenL := map[string]bool{}
		for _, l := range strings.Split(raw, ",") {
			l = strings.TrimSpace(l)
			if !core.IsValidName(l) || !cfg.HasLabel(l) {
				return 2, fmt.Errorf("label %q is not declared", l)
			}
			if seenL[l] {
				return 2, fmt.Errorf("label %q given more than once", l)
			}
			seenL[l] = true
			filterLabels = append(filterLabels, l)
		}
	}

	// Compile CEL filter if provided
	var celEval func(map[string]any) (bool, error)
	if p.HasFlag("filter") {
		fn, err := compileCELFilter(p.Flags["filter"])
		if err != nil {
			return 2, err
		}
		celEval = fn
	}

	// Collect all parseable requirements sorted by group then ID (30f9c618)
	var allReqs []*repo.LoadedReq
	for _, lr := range viewRepo.Reqs {
		if lr.Req == nil {
			continue
		}
		allReqs = append(allReqs, lr)
	}
	sort.Slice(allReqs, func(i, j int) bool {
		gi, gj := allReqs[i].Req.Group, allReqs[j].Req.Group
		// Requirements without a group come last (30f9c618)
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

	// Filter by --group, --labels, and --filter (a15ebde4: filter evaluated including rejected/retired)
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
			ok, err := celEval(celReq)
			if err != nil {
				return 2, err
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

	// Collect errors for output requirements and any unparseable requirements (gyyyhjxk, yjvwjkyp)
	var outErrors []repo.Finding
	outErrors = append(outErrors, extraErrors...)
	if !p.HasFlag("snapshot") {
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
	}

	listSnapshots := p.Bools["all"] && !p.HasFlag("snapshot") && !p.HasFlag("filter") && !p.HasFlag("group") && !p.HasFlag("labels")

	if jsonMode {
		reqObjs := make([]map[string]any, 0, len(matched))
		opts := repo.ViewOptions{
			ShowDefault: false,
			Full:        p.Bools["full"],
		}
		for _, lr := range matched {
			reqObjs = append(reqObjs, repo.BuildReqMap(viewRepo, cfg, lr, lr.Req.Content, lr.Version, opts))
		}
		out := map[string]any{
			"requirements": reqObjs,
			"ended":        endedCount,
		}
		if listSnapshots {
			snaps := make([]map[string]any, 0, len(r.Snapshots))
			for _, s := range r.Snapshots {
				snaps = append(snaps, snapshotToJSON(s))
			}
			out["snapshots"] = snaps
		}
		if len(outErrors) > 0 {
			out["errors"] = outErrors
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	// Text table output (da9c485a, cf53738b)
	a.printListTable(viewRepo, matched)
	if listSnapshots && len(r.Snapshots) > 0 {
		fmt.Fprintln(a.Stdout, "\nSnapshots:")
		for _, s := range r.Snapshots {
			fmt.Fprintf(a.Stdout, "  %s  %s  %s  (%d requirements)\n", s.DirName, s.Meta.Name, core.FormatTextDate(s.Meta.Date), len(s.Refs))
		}
	}
	if len(outErrors) > 0 {
		PrintFindingsText(a.Stdout, outErrors, nil)
	}
	return 0, nil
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
			anchor: Shorten(lr.ID, idLen) + ":" + Shorten(lr.Version, verLen),
			status: lr.Req.Status,
			group:  core.FormatGroupPath(lr.Req.Group),
			labels: strings.Join(lr.Req.Labels, ","),
			mod:    core.FormatTextDate(lr.Modified),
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

	fmt.Fprintf(a.Stdout, "%-*s  %-*s  %-*s  %-*s  %-*s  %s\n",
		wAnchor, "ID", wStatus, "STATUS", wGroup, "GROUP", wLabels, "LABELS", wMod, "MODIFIED", "TEXT")
	for _, r := range rows {
		txt := truncateRunes(r.text, availText)
		fmt.Fprintf(a.Stdout, "%-*s  %-*s  %-*s  %-*s  %-*s  %s\n",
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
