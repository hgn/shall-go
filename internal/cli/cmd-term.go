package cli

import (
	"errors"
	"fmt"
	"io"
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
// Ref: nhrzstmngzwqnvyq:9281a40748c0f38c41603817a3bb682eea5ab08d09f8f746654233b93749ef59, nkvqtstywwkngyjx:bf9b3b3208cca005b5982eb5b9a1d29eb471826d93fdf07306be77d04a2365a1, mttpmgjzrrgryqyn:a0472b147040cdb4d197e6794495e16b9d00ec3da5a67b55eb24a164766c7353, wyspqxmrqqkkntqx:d2ada4d1a86b4845d618d03ad2d8cc5b13b3b910bd7fe419d391340bd24df864, qzpwxkgkgmwhkqjt:90b318e6283c6892bc71729f68647257a3dbc0432db2c9b41c9a326ab9789376, mkhvwvyymyzqpntw:b2547c431c3cf4d7b9609df185249b25f617e6a66cd4571ccf3fd7fc82f0acf2, rqrkzwwxxjyqgmpr:ee0eaf204db2613d397602f87cab7aca4e336a57e5dcb49d306eef64bdb61d86, rnjhyggkrkhkswnj:5421bd108ccd4033ac2d4ff900e4dba7506aa07018de2f23a19741bfef0fe318, nyqzvnqwrhpntptv:ee5cbcacdc3d1f9cdfc014ec3d6553e18771790f7d8ddaae8bb6801dfa44d387, qpnxzxrwyhtwhzrh:c04dcce30bb261220142eed56b74d9baff08dff0dc1397b1f8713b6af3d69011, prnykxptsypzvnhp:55d9027b9b4b0f01ac8f4fa919b9bd0f11057f930764cc052f462bcca9963cb2, nszhxqmnqhgghnhj:dd7bd2f62de63eb56d91cc88612a95471e7b5539adee77dad305653015c97f92, tgvvnkgmmzwhwvph:6fe03d37fb9d9863cabff27c316dc22a5537aeb849dfa32a3cda2f08c582347b, zqspxskgtqyzzvwm:5a208856b2a2259e691955edb6b3989763ba36d24c55883051d2a975b423cf1c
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
	showAll, jsonMode := p.Bools["all"], p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	result, removedCount := collectVisibleTerms(r, showAll)
	termErrs := collectAllTermErrors(r)

	if jsonMode {
		items := make([]map[string]any, 0, len(result))
		for _, lt := range result {
			items = append(items, termToJSON(lt.Term, lt.Partner, false))
		}
		out := map[string]any{"terms": items, "removed": removedCount}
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

func collectVisibleTerms(r *repo.Repository, showAll bool) ([]*repo.LoadedTerm, int) {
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
	appendTerms := func(list []*repo.LoadedTerm) {
		for _, lt := range list {
			if lt.Term == nil {
				continue
			}
			if !showAll && lt.Term.Status == core.TermStatusRemoved {
				removedCount++
				continue
			}
			result = append(result, lt)
		}
	}
	appendTerms(ownTerms)
	appendTerms(r.PartnerTerms)
	return result, removedCount
}

func collectAllTermErrors(r *repo.Repository) []repo.Finding {
	var termErrs []repo.Finding
	addFrom := func(chk *repo.CheckResult) {
		for _, e := range chk.Errors {
			if len(e.Terms) > 0 || strings.Contains(e.Message, "terms/") {
				termErrs = append(termErrs, e)
			}
		}
	}
	addFrom(r.Check())
	for _, pr := range r.Partners {
		if pr.Repo != nil {
			addFrom(pr.Repo.Check())
		}
	}
	return termErrs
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
	includeLog, jsonMode := p.Bools["log"], p.Bools["json"]

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		return 2, err
	}

	var matches []*repo.LoadedTerm
	if m := findTermInMap(r.Terms, query); m != nil {
		matches = append(matches, m)
	}
	for _, grp := range groupPartnerTermsByPartner(r.PartnerTerms) {
		if m := findTermInSlice(grp, query); m != nil {
			matches = append(matches, m)
		}
	}
	if len(matches) == 0 {
		return 2, fmt.Errorf("term %q not found", query)
	}

	termErrs := collectMatchedTermErrors(r, query, matches)
	if jsonMode {
		items := make([]map[string]any, 0, len(matches))
		for _, lt := range matches {
			items = append(items, termToJSON(lt.Term, lt.Partner, includeLog))
		}
		out := map[string]any{"terms": items}
		if len(termErrs) > 0 {
			out["errors"] = termErrs
		}
		return 0, WriteJSON(a.Stdout, out)
	}

	for i, lt := range matches {
		if i > 0 {
			outln(a.Stdout)
		}
		printTermDetail(a.Stdout, lt, includeLog)
	}
	if len(termErrs) > 0 {
		PrintFindingsText(a.Stdout, termErrs, nil)
	}
	return 0, nil
}

func collectMatchedTermErrors(r *repo.Repository, query string, matches []*repo.LoadedTerm) []repo.Finding {
	matchedLower := map[string]bool{core.TermLower(query): true}
	for _, lt := range matches {
		if lt.Term != nil {
			matchedLower[core.TermLower(lt.Term.Term)] = true
		}
	}
	var termErrs []repo.Finding
	addMatching := func(chk *repo.CheckResult) {
		for _, e := range chk.Errors {
			for _, tn := range e.Terms {
				if matchedLower[core.TermLower(tn)] {
					termErrs = append(termErrs, e)
					break
				}
			}
		}
	}
	addMatching(r.Check())
	for _, pr := range r.Partners {
		if pr.Repo != nil {
			addMatching(pr.Repo.Check())
		}
	}
	return termErrs
}

func (a *App) cmdTermAdd(args []string) (int, error) {
	p, termStr, descStr, abbrStr, msg, err := parseTermAddArgs(args, a.Stdin)
	if err != nil {
		return 2, err
	}

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	if conflict := findActiveTermConflict(tx.Repo.Terms, "", termStr, abbrStr); conflict != nil {
		return 2, termDuplicateErr(fmt.Sprintf("name already used by active term %q", conflict.Term.Term), conflict.Term.Term, termStr)
	}

	hash := core.TermHash(termStr)
	var t *core.Term
	if existing, ok := tx.Repo.Terms[hash]; ok && existing.Term != nil {
		t = existing.Term.Clone()
		t.Term, t.Status, t.Description, t.Abbreviation = termStr, core.TermStatusActive, descStr, abbrStr
	} else {
		t = &core.Term{Term: termStr, Status: core.TermStatusActive, Description: descStr, Abbreviation: abbrStr}
	}
	return a.appendAndCommitTerm(tx, t, msg, p.Bools["json"])
}

func parseTermAddArgs(args []string, stdin io.Reader) (p *ParsedArgs, termStr, descStr, abbrStr, msg string, err error) {
	p, err = ParseFlags(args, []FlagSpec{
		{Name: "description"},
		{Name: "abbreviation"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, stdin, false)
	if err != nil {
		return nil, "", "", "", "", err
	}
	if len(p.Args) != 1 {
		return nil, "", "", "", "", errors.New("usage: shall term add <term> --description <text> [--abbreviation <text>] -m <message>")
	}
	if !p.HasFlag("description") {
		return nil, "", "", "", "", errors.New("term add requires --description")
	}
	if !p.HasFlag("m") {
		return nil, "", "", "", "", errors.New("term add requires -m <message>")
	}
	termStr, err = core.NormalizeString(p.Args[0])
	if err != nil {
		return nil, "", "", "", "", err
	}
	if err = core.ValidateTermName(termStr, 128, "term"); err != nil {
		return nil, "", "", "", "", err
	}
	descStr, err = core.NormalizeString(p.Flags["description"])
	if err != nil {
		return nil, "", "", "", "", err
	}
	if err = core.ValidateTermDescription(descStr); err != nil {
		return nil, "", "", "", "", err
	}
	if p.HasFlag("abbreviation") {
		abbrStr, err = core.NormalizeString(p.Flags["abbreviation"])
		if err != nil {
			return nil, "", "", "", "", err
		}
		if err = core.ValidateTermName(abbrStr, 32, "abbreviation"); err != nil {
			return nil, "", "", "", "", err
		}
		if core.TermLower(abbrStr) == core.TermLower(termStr) {
			return nil, "", "", "", "", fmt.Errorf("abbreviation %q must differ from term %q", abbrStr, termStr)
		}
	}
	msg, err = core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return nil, "", "", "", "", errors.New("message must not be empty")
	}
	return p, termStr, descStr, abbrStr, msg, nil
}

func (a *App) cmdTermModify(args []string) (int, error) {
	p, query, newDesc, newAbbr, msg, err := parseTermModifyArgs(args, a.Stdin)
	if err != nil {
		return 2, err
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
		if err := validateTermModifyAbbr(tx.Repo.Terms, lt.Hash, t.Term, newAbbr); err != nil {
			return 2, err
		}
		t.Abbreviation = newAbbr
		changed = true
	}
	if !changed {
		return a.outputTermChange(p.Bools["json"], tx.Repo.Root, nil, t)
	}
	return a.appendAndCommitTerm(tx, t, msg, p.Bools["json"])
}

func parseTermModifyArgs(args []string, stdin io.Reader) (p *ParsedArgs, query, newDesc, newAbbr, msg string, err error) {
	p, err = ParseFlags(args, []FlagSpec{
		{Name: "description"},
		{Name: "abbreviation"},
		{Name: "m"},
		{Name: "json", IsBool: true},
	}, false, stdin, false)
	if err != nil {
		return nil, "", "", "", "", err
	}
	if len(p.Args) != 1 {
		return nil, "", "", "", "", errors.New("usage: shall term modify <term> [--description <text>] [--abbreviation <text>] -m <message>")
	}
	if !p.HasFlag("description") && !p.HasFlag("abbreviation") {
		return nil, "", "", "", "", errors.New("term modify requires --description and/or --abbreviation")
	}
	if !p.HasFlag("m") {
		return nil, "", "", "", "", errors.New("term modify requires -m <message>")
	}
	query, err = core.NormalizeString(p.Args[0])
	if err != nil || query == "" {
		return nil, "", "", "", "", errors.New("term name must not be empty")
	}
	msg, err = core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return nil, "", "", "", "", errors.New("message must not be empty")
	}
	if p.HasFlag("description") {
		newDesc, err = core.NormalizeString(p.Flags["description"])
		if err != nil {
			return nil, "", "", "", "", err
		}
		if err = core.ValidateTermDescription(newDesc); err != nil {
			return nil, "", "", "", "", err
		}
	}
	if p.HasFlag("abbreviation") {
		newAbbr, err = core.NormalizeString(p.Flags["abbreviation"])
		if err != nil {
			return nil, "", "", "", "", err
		}
		if newAbbr != "" {
			if err = core.ValidateTermName(newAbbr, 32, "abbreviation"); err != nil {
				return nil, "", "", "", "", err
			}
		}
	}
	return p, query, newDesc, newAbbr, msg, nil
}

func validateTermModifyAbbr(terms map[string]*repo.LoadedTerm, selfHash, selfTerm, newAbbr string) error {
	if newAbbr == "" {
		return nil
	}
	if core.TermLower(newAbbr) == core.TermLower(selfTerm) {
		return fmt.Errorf("abbreviation %q must differ from term %q", newAbbr, selfTerm)
	}
	if conflict := findActiveTermConflict(terms, selfHash, "", newAbbr); conflict != nil {
		return termDuplicateErr(fmt.Sprintf("abbreviation %q already used by active term %q", newAbbr, conflict.Term.Term), conflict.Term.Term, selfTerm)
	}
	return nil
}

func termDuplicateErr(msg, conflictTerm, selfTerm string) error {
	terms := []string{conflictTerm}
	if selfTerm != conflictTerm {
		terms = append(terms, selfTerm)
	}
	return ErrWithFindings(msg, []repo.Finding{{
		Code:    "term-duplicate",
		Message: msg,
		IDs:     []string{},
		Terms:   terms,
	}})
}

func (a *App) appendAndCommitTerm(tx *repo.WriteTx, t *core.Term, msg string, jsonMode bool) (int, error) {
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
	return a.outputTermChange(jsonMode, after.Root, &commit, t)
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
		outf(a.Stdout, "%s (%s) [%s]: %s\n", t.Term, t.Abbreviation, t.Status, t.Description)
	} else {
		outf(a.Stdout, "%s [%s]: %s\n", t.Term, t.Status, t.Description)
	}
	PrintSyncNeededText(a.Stdout, sn)
	return 0, nil
}

// findTermInMap looks up a term by case-insensitive term name or active abbreviation (qzpwxkgkgmwhkqjt:90b318e6283c6892bc71729f68647257a3dbc0432db2c9b41c9a326ab9789376).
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
	outln(tw, strings.Join(cols, "\t"))
	for _, lt := range list {
		row := []string{lt.Term.Term, lt.Term.Abbreviation, lt.Term.Description}
		if showAll {
			row = append(row, lt.Term.Status)
		}
		if hasPartner {
			row = append(row, lt.Partner)
		}
		outln(tw, strings.Join(row, "\t"))
	}
	if err := tw.Flush(); err != nil {
		return
	}
}

func printTermDetail(w io.Writer, lt *repo.LoadedTerm, includeLog bool) {
	t := lt.Term
	outf(w, "Term:         %s\n", t.Term)
	if t.Abbreviation != "" {
		outf(w, "Abbreviation: %s\n", t.Abbreviation)
	}
	outf(w, "Status:       %s\n", t.Status)
	if lt.Partner != "" {
		outf(w, "Partner:      %s\n", lt.Partner)
	}
	outf(w, "Description:  %s\n", t.Description)
	outf(w, "Modified:     %s\n", core.FormatUTCDate(t.Modified()))
	if includeLog {
		outln(w, "Log:")
		for _, e := range t.Entries {
			agent := ""
			if e.Agent != "" {
				agent = " [" + e.Agent + "]"
			}
			outf(w, "  %s  %s%s  %s\n", core.FormatUTCDate(e.Date), e.Author, agent, e.Message)
		}
	}
}
