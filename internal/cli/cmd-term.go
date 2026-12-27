package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

// cmdTerm implements `shall term [--all]`, `shall term show <term> [--log]`,
// `shall term add <term> --description <text> [--abbreviation <text>] -m <msg>`,
// `shall term modify <term> [--description <text>] [--abbreviation <text>] -m <msg>`,
// and `shall term remove <term> -m <msg>`.
// Ref: 518f9a45, 53b7a9ae, 4aa6402f, ce967d48, 7f6cd303, 431bcbee, 8783fccd, 8521e003, 5e7fb57c, 765dfd8c, 685e3d6a, 59f1d745, a0bb5304, f796d930
func (a *App) cmdTerm(args []string) (int, error) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "show":
			return a.cmdTermShow(args[1:])
		case "add":
			return a.cmdTermAdd(args[1:])
		case "modify":
			return a.cmdTermModify(args[1:])
		case "remove":
			return a.cmdTermRemove(args[1:])
		default:
			return 2, fmt.Errorf("unknown term action %q (expected show, add, modify, or remove)", args[0])
		}
	}
	return a.cmdTermList(args)
}

func (a *App) cmdTermList(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "all", IsBool: true},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 0 {
		return 2, fmt.Errorf("unexpected argument %q for shall term", p.Args[0])
	}
	showAll := p.Bools["all"]
	jsonMode := p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	// Own terms sorted by lowercase form (518f9a45, 4aa6402f)
	var ownTerms []*repo.LoadedTerm
	for _, lt := range r.Terms {
		if lt.Term != nil {
			ownTerms = append(ownTerms, lt)
		}
	}
	sort.Slice(ownTerms, func(i, j int) bool {
		return core.TermLower(ownTerms[i].Term.Term) < core.TermLower(ownTerms[j].Term.Term)
	})

	var result []*repo.LoadedTerm
	removedCount := 0
	for _, lt := range ownTerms {
		if !showAll && lt.Term.Status == core.TermStatusRemoved {
			removedCount++
			continue
		}
		result = append(result, lt)
	}
	for _, lt := range r.PartnerTerms {
		if lt.Term == nil {
			continue
		}
		if !showAll && lt.Term.Status == core.TermStatusRemoved {
			removedCount++
			continue
		}
		result = append(result, lt)
	}

	// yjvwjkypxzzrnzpq: report errors of damaged/invalid own and partner terms and still succeed
	chk := r.Check()
	var termErrs []repo.Finding
	for _, e := range chk.Errors {
		if len(e.Terms) > 0 || strings.Contains(e.Message, "terms/") {
			termErrs = append(termErrs, e)
		}
	}
	for _, pr := range r.Partners {
		if pr.Repo == nil {
			continue
		}
		pchk := pr.Repo.Check()
		for _, e := range pchk.Errors {
			if len(e.Terms) > 0 || strings.Contains(e.Message, "terms/") {
				termErrs = append(termErrs, e)
			}
		}
	}

	if jsonMode {
		items := make([]map[string]any, 0, len(result))
		for _, lt := range result {
			items = append(items, termToJSON(lt.Term, lt.Partner, false))
		}
		out := map[string]any{
			"terms":   items,
			"removed": removedCount,
		}
		if len(termErrs) > 0 {
			out["errors"] = termErrs
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	printTermsTable(a.Stdout, result, showAll)
	if len(termErrs) > 0 {
		PrintFindingsText(a.Stdout, termErrs, nil)
	}
	return 0, nil
}

func (a *App) cmdTermShow(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "log", IsBool: true},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall term show <term> [--log]")
	}
	query, err := core.NormalizeString(p.Args[0])
	if err != nil || query == "" {
		return 2, errors.New("term name must not be empty")
	}
	includeLog := p.Bools["log"]
	jsonMode := p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	var matches []*repo.LoadedTerm
	// Own term first (4aa6402f, 7f6cd303)
	if m := findTermInMap(r.Terms, query); m != nil {
		matches = append(matches, m)
	}
	// Partner terms in partner search order
	partnerGroups := groupPartnerTermsByPartner(r.PartnerTerms)
	for _, grp := range partnerGroups {
		if m := findTermInSlice(grp, query); m != nil {
			matches = append(matches, m)
		}
	}

	if len(matches) == 0 {
		return 2, fmt.Errorf("term %q not found", query)
	}

	// yjvwjkypxzzrnzpq: report errors concerning matched own and partner terms and still succeed
	chk := r.Check()
	matchedLower := map[string]bool{core.TermLower(query): true}
	for _, lt := range matches {
		if lt.Term != nil {
			matchedLower[core.TermLower(lt.Term.Term)] = true
		}
	}
	var termErrs []repo.Finding
	for _, e := range chk.Errors {
		for _, tn := range e.Terms {
			if matchedLower[core.TermLower(tn)] {
				termErrs = append(termErrs, e)
				break
			}
		}
	}
	for _, pr := range r.Partners {
		if pr.Repo == nil {
			continue
		}
		pchk := pr.Repo.Check()
		for _, e := range pchk.Errors {
			for _, tn := range e.Terms {
				if matchedLower[core.TermLower(tn)] {
					termErrs = append(termErrs, e)
					break
				}
			}
		}
	}

	if jsonMode {
		items := make([]map[string]any, 0, len(matches))
		for _, lt := range matches {
			items = append(items, termToJSON(lt.Term, lt.Partner, includeLog))
		}
		out := map[string]any{
			"terms": items,
		}
		if len(termErrs) > 0 {
			out["errors"] = termErrs
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	for i, lt := range matches {
		if i > 0 {
			fmt.Fprintln(a.Stdout)
		}
		printTermDetail(a.Stdout, lt, includeLog)
	}
	if len(termErrs) > 0 {
		PrintFindingsText(a.Stdout, termErrs, nil)
	}
	return 0, nil
}

func (a *App) cmdTermAdd(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "description"},
		{Name: "abbreviation"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall term add <term> --description <text> [--abbreviation <text>] -m <message>")
	}
	if !p.HasFlag("description") {
		return 2, errors.New("term add requires --description")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("term add requires -m <message>")
	}
	termStr, err := core.NormalizeString(p.Args[0])
	if err != nil {
		return 2, err
	}
	if err := core.ValidateTermName(termStr, 128, "term"); err != nil {
		return 2, err
	}
	descStr, err := core.NormalizeString(p.Flags["description"])
	if err != nil {
		return 2, err
	}
	if err := core.ValidateTermDescription(descStr); err != nil {
		return 2, err
	}
	abbrStr := ""
	if p.HasFlag("abbreviation") {
		abbrStr, err = core.NormalizeString(p.Flags["abbreviation"])
		if err != nil {
			return 2, err
		}
		if err := core.ValidateTermName(abbrStr, 32, "abbreviation"); err != nil {
			return 2, err
		}
		if core.TermLower(abbrStr) == core.TermLower(termStr) {
			return 2, fmt.Errorf("abbreviation %q must differ from term %q", abbrStr, termStr)
		}
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("message must not be empty")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	// Check if term or abbreviation collides with any active term (431bcbee, 685e3d6a, 9a8a674a, d1d5541c)
	if conflict := findActiveTermConflict(tx.Repo.Terms, "", termStr, abbrStr); conflict != nil {
		terms := []string{conflict.Term.Term}
		if termStr != conflict.Term.Term {
			terms = append(terms, termStr)
		}
		return 2, ErrWithFindings(
			fmt.Sprintf("name already used by active term %q", conflict.Term.Term),
			[]repo.Finding{{
				Code:    "term-duplicate",
				Message: fmt.Sprintf("name already used by active term %q", conflict.Term.Term),
				IDs:     []string{},
				Terms:   terms,
			}},
		)
	}

	hash := core.TermHash(termStr)
	var t *core.Term
	if existing, ok := tx.Repo.Terms[hash]; ok && existing.Term != nil {
		// 8783fccd: reactivate removed term with new spelling, description, abbreviation; log continues
		t = existing.Term.Clone()
		t.Term = termStr
		t.Status = core.TermStatusActive
		t.Description = descStr
		t.Abbreviation = abbrStr
	} else {
		t = &core.Term{
			Term:         termStr,
			Status:       core.TermStatusActive,
			Description:  descStr,
			Abbreviation: abbrStr,
		}
	}
	t.Entries = append(t.Entries, core.TermLogEntry{
		Date:         tx.Date,
		Author:       tx.Author,
		Agent:        tx.Agent,
		Message:      msg,
		Term:         t.Term,
		Status:       t.Status,
		Description:  t.Description,
		Abbreviation: t.Abbreviation,
	})

	if err := tx.WriteTermFile(t); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}
	return a.outputTermChange(p.Bools["json"], after.Root, &commit, t)
}

func (a *App) cmdTermModify(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "description"},
		{Name: "abbreviation"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall term modify <term> [--description <text>] [--abbreviation <text>] -m <message>")
	}
	if !p.HasFlag("description") && !p.HasFlag("abbreviation") {
		return 2, errors.New("term modify requires --description and/or --abbreviation")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("term modify requires -m <message>")
	}
	query, err := core.NormalizeString(p.Args[0])
	if err != nil || query == "" {
		return 2, errors.New("term name must not be empty")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("message must not be empty")
	}

	var newDesc string
	if p.HasFlag("description") {
		newDesc, err = core.NormalizeString(p.Flags["description"])
		if err != nil {
			return 2, err
		}
		if err := core.ValidateTermDescription(newDesc); err != nil {
			return 2, err
		}
	}
	var newAbbr string
	if p.HasFlag("abbreviation") {
		newAbbr, err = core.NormalizeString(p.Flags["abbreviation"])
		if err != nil {
			return 2, err
		}
		if newAbbr != "" {
			if err := core.ValidateTermName(newAbbr, 32, "abbreviation"); err != nil {
				return 2, err
			}
		}
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	lt := findActiveOwnTerm(tx.Repo.Terms, query)
	if lt == nil {
		return 2, fmt.Errorf("active term %q not found", query)
	}

	t := lt.Term.Clone()
	changed := false
	if p.HasFlag("description") && t.Description != newDesc {
		t.Description = newDesc
		changed = true
	}
	if p.HasFlag("abbreviation") && t.Abbreviation != newAbbr {
		if newAbbr != "" {
			if core.TermLower(newAbbr) == core.TermLower(t.Term) {
				return 2, fmt.Errorf("abbreviation %q must differ from term %q", newAbbr, t.Term)
			}
			if conflict := findActiveTermConflict(tx.Repo.Terms, lt.Hash, "", newAbbr); conflict != nil {
				terms := []string{conflict.Term.Term}
				if t.Term != conflict.Term.Term {
					terms = append(terms, t.Term)
				}
				return 2, ErrWithFindings(
					fmt.Sprintf("abbreviation %q already used by active term %q", newAbbr, conflict.Term.Term),
					[]repo.Finding{{
						Code:    "term-duplicate",
						Message: fmt.Sprintf("abbreviation %q already used by active term %q", newAbbr, conflict.Term.Term),
						IDs:     []string{},
						Terms:   terms,
					}},
				)
			}
		}
		t.Abbreviation = newAbbr
		changed = true
	}

	// d3ef72d9: a command that changes nothing adds no log entry
	if !changed {
		return a.outputTermChange(p.Bools["json"], tx.Repo.Root, nil, t)
	}

	t.Entries = append(t.Entries, core.TermLogEntry{
		Date:         tx.Date,
		Author:       tx.Author,
		Agent:        tx.Agent,
		Message:      msg,
		Term:         t.Term,
		Status:       t.Status,
		Description:  t.Description,
		Abbreviation: t.Abbreviation,
	})

	if err := tx.WriteTermFile(t); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}
	return a.outputTermChange(p.Bools["json"], after.Root, &commit, t)
}

func (a *App) cmdTermRemove(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) != 1 {
		return 2, errors.New("usage: shall term remove <term> -m <message>")
	}
	if !p.HasFlag("m") {
		return 2, errors.New("term remove requires -m <message>")
	}
	query, err := core.NormalizeString(p.Args[0])
	if err != nil || query == "" {
		return 2, errors.New("term name must not be empty")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, errors.New("message must not be empty")
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	lt := findActiveOwnTerm(tx.Repo.Terms, query)
	if lt == nil {
		return 2, fmt.Errorf("active term %q not found", query)
	}

	t := lt.Term.Clone()
	t.Status = core.TermStatusRemoved
	t.Entries = append(t.Entries, core.TermLogEntry{
		Date:         tx.Date,
		Author:       tx.Author,
		Agent:        tx.Agent,
		Message:      msg,
		Term:         t.Term,
		Status:       t.Status,
		Description:  t.Description,
		Abbreviation: t.Abbreviation,
	})

	if err := tx.WriteTermFile(t); err != nil {
		return 2, tx.RollbackWithErr(err)
	}
	commit, after, chk, err := tx.Commit(msg)
	if err != nil {
		if chk != nil {
			return 2, ErrWithFindings(err.Error(), chk.Errors)
		}
		return 2, err
	}
	return a.outputTermChange(p.Bools["json"], after.Root, &commit, t)
}

func (a *App) outputTermChange(jsonMode bool, root string, commit *string, t *core.Term) (int, error) {
	sn := gitx.SyncNeeded(root)
	if jsonMode {
		out := map[string]any{
			"commit": commit,
			"term":   termToJSON(t, "", false),
		}
		if sn != nil {
			out["sync-needed"] = sn
		}
		return 0, WriteJSON(a.Stdout, out)
	}
	if t.Abbreviation != "" {
		fmt.Fprintf(a.Stdout, "%s (%s) [%s]: %s\n", t.Term, t.Abbreviation, t.Status, t.Description)
	} else {
		fmt.Fprintf(a.Stdout, "%s [%s]: %s\n", t.Term, t.Status, t.Description)
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// findTermInMap looks up a term by case-insensitive term name or active abbreviation (7f6cd303).
// If both an active and a removed term match, the active one wins.
func findTermInMap(terms map[string]*repo.LoadedTerm, query string) *repo.LoadedTerm {
	qLow := core.TermLower(query)
	var removedMatch *repo.LoadedTerm
	for _, lt := range terms {
		if lt.Term == nil {
			continue
		}
		if lt.Term.Status == core.TermStatusActive {
			if core.TermLower(lt.Term.Term) == qLow || (lt.Term.Abbreviation != "" && core.TermLower(lt.Term.Abbreviation) == qLow) {
				return lt
			}
		} else {
			if core.TermLower(lt.Term.Term) == qLow {
				removedMatch = lt
			}
		}
	}
	return removedMatch
}

func findTermInSlice(terms []*repo.LoadedTerm, query string) *repo.LoadedTerm {
	qLow := core.TermLower(query)
	var removedMatch *repo.LoadedTerm
	for _, lt := range terms {
		if lt.Term == nil {
			continue
		}
		if lt.Term.Status == core.TermStatusActive {
			if core.TermLower(lt.Term.Term) == qLow || (lt.Term.Abbreviation != "" && core.TermLower(lt.Term.Abbreviation) == qLow) {
				return lt
			}
		} else {
			if core.TermLower(lt.Term.Term) == qLow {
				removedMatch = lt
			}
		}
	}
	return removedMatch
}

func findActiveOwnTerm(terms map[string]*repo.LoadedTerm, query string) *repo.LoadedTerm {
	m := findTermInMap(terms, query)
	if m != nil && m.Term != nil && m.Term.Status == core.TermStatusActive {
		return m
	}
	return nil
}

func findActiveTermConflict(terms map[string]*repo.LoadedTerm, excludeHash, termName, abbr string) *repo.LoadedTerm {
	checkNames := []string{}
	if termName != "" {
		checkNames = append(checkNames, core.TermLower(termName))
	}
	if abbr != "" {
		checkNames = append(checkNames, core.TermLower(abbr))
	}
	for h, lt := range terms {
		if h == excludeHash || lt.Term == nil || lt.Term.Status != core.TermStatusActive {
			continue
		}
		ltTerm := core.TermLower(lt.Term.Term)
		ltAbbr := ""
		if lt.Term.Abbreviation != "" {
			ltAbbr = core.TermLower(lt.Term.Abbreviation)
		}
		for _, cn := range checkNames {
			if cn == ltTerm || (ltAbbr != "" && cn == ltAbbr) {
				return lt
			}
		}
	}
	return nil
}

func groupPartnerTermsByPartner(all []*repo.LoadedTerm) [][]*repo.LoadedTerm {
	var groups [][]*repo.LoadedTerm
	idxByPartner := map[string]int{}
	for _, lt := range all {
		idx, ok := idxByPartner[lt.Partner]
		if !ok {
			idx = len(groups)
			idxByPartner[lt.Partner] = idx
			groups = append(groups, nil)
		}
		groups[idx] = append(groups[idx], lt)
	}
	return groups
}

func termToJSON(t *core.Term, partner string, includeLog bool) map[string]any {
	m := map[string]any{
		"term":        t.Term,
		"status":      t.Status,
		"description": t.Description,
		"modified":    core.FormatUTCDate(t.Modified()),
	}
	if t.Abbreviation != "" {
		m["abbreviation"] = t.Abbreviation
	}
	if partner != "" {
		m["partner"] = partner
	}
	if includeLog {
		logItems := make([]map[string]any, 0, len(t.Entries))
		for _, e := range t.Entries {
			em := map[string]any{
				"date":        core.FormatUTCDate(e.Date),
				"author":      e.Author,
				"message":     e.Message,
				"term":        e.Term,
				"status":      e.Status,
				"description": e.Description,
			}
			if e.Agent != "" {
				em["agent"] = e.Agent
			}
			if e.Abbreviation != "" {
				em["abbreviation"] = e.Abbreviation
			}
			logItems = append(logItems, em)
		}
		m["log"] = logItems
	}
	return m
}

func printTermsTable(w interface{ Write([]byte) (int, error) }, list []*repo.LoadedTerm, showAll bool) {
	hasPartner := false
	for _, lt := range list {
		if lt.Partner != "" {
			hasPartner = true
			break
		}
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	cols := []string{"TERM", "ABBREVIATION", "DESCRIPTION"}
	if showAll {
		cols = append(cols, "STATUS")
	}
	if hasPartner {
		cols = append(cols, "PARTNER")
	}
	fmt.Fprintln(tw, strings.Join(cols, "\t"))
	for _, lt := range list {
		row := []string{lt.Term.Term, lt.Term.Abbreviation, lt.Term.Description}
		if showAll {
			row = append(row, lt.Term.Status)
		}
		if hasPartner {
			row = append(row, lt.Partner)
		}
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	_ = tw.Flush()
}

func printTermDetail(w interface{ Write([]byte) (int, error) }, lt *repo.LoadedTerm, includeLog bool) {
	t := lt.Term
	fmt.Fprintf(w, "Term:         %s\n", t.Term)
	if t.Abbreviation != "" {
		fmt.Fprintf(w, "Abbreviation: %s\n", t.Abbreviation)
	}
	fmt.Fprintf(w, "Status:       %s\n", t.Status)
	if lt.Partner != "" {
		fmt.Fprintf(w, "Partner:      %s\n", lt.Partner)
	}
	fmt.Fprintf(w, "Description:  %s\n", t.Description)
	fmt.Fprintf(w, "Modified:     %s\n", core.FormatUTCDate(t.Modified()))
	if includeLog {
		fmt.Fprintln(w, "Log:")
		for _, e := range t.Entries {
			agent := ""
			if e.Agent != "" {
				agent = " [" + e.Agent + "]"
			}
			fmt.Fprintf(w, "  %s  %s%s  %s\n", core.FormatUTCDate(e.Date), e.Author, agent, e.Message)
		}
	}
}
