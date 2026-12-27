package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

var mergeFlagSpecs = []FlagSpec{
	{Name: "mine"},
	{Name: "theirs"},
	{Name: "mine-term", Repeatable: true},
	{Name: "theirs-term", Repeatable: true},
	{Name: "text"},
	{Name: "formal"},
	{Name: "formal-language"},
	{Name: "status"},
	{Name: "group"},
	{Name: "labels"},
	{Name: "rationale"},
	{Name: "description"},
	{Name: "abbreviation"},
	{Name: "m"},
	{Name: "json", IsBool: true},
}

// cmdSync implements `shall sync [<url>] [--mine <ids>] [--theirs <ids>] [<field option>...] [-m <message>] [--json]`.
// Ref: kvhhmtngxnrqhvgn:34eb95f5fbed6edebea89b721760e56a35da7ceb26011ccb4aefedd85cc9c8d2, mjwgpvrxjwnjgsjg:d3f5f38d1e7b5c5e7f0e675f2a8f1fe7c742551272d5e36119e64e9b0a960a32, gktszmytmyzwvrvq:08809a42d45d7fa104f1903627af95c8f3df3618783ca271ea1b23f539fce7fe, gxyrwkhyxgpghgpz:ef18fc4bbf87690d33dc87260a5c256081a044aeab6b58476bd0b68140adce07, thqykppyzqvmvhkv:b11a6be76a31e5b701b52c390f5b5d032226e07c8274250df911862d1cb6b616, nhhnpqkyvttmpsjz:308b9a13d2f4439dfe55bdf25082d5fadd647a582be372dffd6ad583a05401d3, zgpqhmwnhwpktyzj:b1975699faf889ca1b0d78acaa7b85dcbbfdb028d55c1e3f8896b3c07bf13fdb, hwmttsnhmwzpspqw:4ed3a889b433a2bf5a1ee3784b7257e55f1da1bc061720f33020a4db3380a830, kxghnyxtnytgrwyn:f23f23f8273bc56b17bc7c13266f679c0bbc25c53e9afd87d701d42a645f7a0b, pqstrnpryqytnsrp:d9dad8f703d8a2df32a98fd8fa4120eec4178746796c48fd314877a48221190c, txsyzvtkxhyqpzqs:3742471d6f73f693d5c75f4a53ef6b4c38b9e1fa71287ffc96522edbea43a32c, hjqmsktynsymtpwm:27ba0978dbe5d6e297f6914cb68b10f1ee4d4d2f2d8160a011298b305d79189c, kjjxmgpqyjrkhjms:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b, wjkkygxynzvppttj:75a08438d8bc199e09720c238aaaa72b566120eeb1b262a081f2c521d87b86b7, pswqwyyhyyntthys:68c400f1e639f59eaa0a2d5d629692fbdf2a45a17e018137630c74ab5e2d0f60, snrqmxpkknyhgrtw:a4cc1504f5a7f1c124082ab6f34ea3360f55980b6ce08889168a713e0140fb42, jjphwjpggrkzmkyk:c9e907c70bd2e93294eb35342a8dc4f1cc10f43055831ea3ecd7f05542e62f9d, xjpqgxnzhwspqvsr:1f3e774a4db4082fb7ac185bc573eedc2667b1a22626133d422729f89a85d089, whnrwmyqnsgtpjyh:18426e7c64d8fbbcb8c69cfeaa1b516f3c360717c58745255a75d52e74f8afdb, zqwxgzrtppnpgwjt:cbac508009d1c5180910edf6cb2927c71b5887dcfa771d9a1d48502fa9f3d142, jyymzvhkktvxhmts:9af0e9eb214d1562f73eeb8036da9eaa487c186b4f55a54b5631a64cb7b58891, gqjszpqzsszpswxq:deebc8e2a51a317106fd402106095047e5206cb7803fbe2e6c91831376e1984e, vyqqmppjzpmgjpxp:5e4cf6a7068c42e51733041e8438d37c042e48602b22ca884506e8be5ea7a868, jwwygsqjtskntpzs:82d2aca46a9707b43a366bd7f60e91be3786dc60adf83831e06bfc8f3cb13a83, pvwnwpxngpvksqnr:f6a5a212879dd28d25c8da17d33f176f5f8903956c097f6586e27f1bdb1b4a51
func (a *App) cmdSync(args []string) (int, error) {
	p, err := ParseFlags(args, mergeFlagSpecs, true, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) > 1 {
		return 2, errors.New("usage: shall sync [<url>] [--mine <ids>] [--theirs <ids>] [<field option>...] [-m <message>]")
	}
	jsonMode := p.Bools["json"]

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	top := tx.Repo.Root
	common := tx.Repo.GitCommonDir

	// thqykppyzqvmvhkv:b11a6be76a31e5b701b52c390f5b5d032226e07c8274250df911862d1cb6b616: fail if no branch is checked out
	branch, err := gitx.CurrentBranch(top)
	if err != nil || branch == "" {
		return 2, errors.New("sync requires a checked-out branch (HEAD is detached)")
	}

	// Determine origin URL (mjwgpvrxjwnjgsjg:d3f5f38d1e7b5c5e7f0e675f2a8f1fe7c742551272d5e36119e64e9b0a960a32, gktszmytmyzwvrvq:08809a42d45d7fa104f1903627af95c8f3df3618783ca271ea1b23f539fce7fe, gxyrwkhyxgpghgpz:ef18fc4bbf87690d33dc87260a5c256081a044aeab6b58476bd0b68140adce07)
	existingOrigin, origErr := gitx.Run(top, nil, "remote", "get-url", "origin")
	hasOrigin := origErr == nil
	existingOrigin = strings.TrimSpace(existingOrigin)

	givenURL := ""
	if len(p.Args) == 1 {
		givenURL = repo.ResolvePartnerURL(a.WorkDir, p.Args[0])
	}
	if !hasOrigin && givenURL == "" {
		return 2, errors.New("no origin configured; pass a URL to shall sync <url>")
	}
	fetchTarget := "origin"
	if givenURL != "" {
		fetchTarget = givenURL
	}

	// Record previously fetched origin/<branch> and requirement heads for jyymzvhkktvxhmts:9af0e9eb214d1562f73eeb8036da9eaa487c186b4f55a54b5631a64cb7b58891 & zgpqhmwnhwpktyzj:b1975699faf889ca1b0d78acaa7b85dcbbfdb028d55c1e3f8896b3c07bf13fdb
	remoteRef := "refs/remotes/origin/" + branch
	prevRemoteCommit := ""
	if out, err := gitx.Run(top, nil, "rev-parse", "--verify", remoteRef); err == nil {
		prevRemoteCommit = strings.TrimSpace(out)
	}
	var prevRemoteRepo *repo.Repository
	if prevRemoteCommit != "" {
		prevRemoteRepo, _ = repo.OpenAtCommit(top, prevRemoteCommit, common)
	}

	// Fetch all partners first (notices only, never moves recorded commit, wjkkygxynzvppttj:75a08438d8bc199e09720c238aaaa72b566120eeb1b262a081f2c521d87b86b7, kjjxmgpqyjrkhjms:df847c7a02a14f2309762eb0f701edb04668a6b6b19b79e19b1b1ea88574b53b)
	allNotices := repo.FetchAllPartners(tx.Repo)

	// Retry loop in case origin changes before push (kxghnyxtnytgrwyn:f23f23f8273bc56b17bc7c13266f679c0bbc25c53e9afd87d701d42a645f7a0b)
	const maxSyncRetries = 3
	for attempt := 0; attempt < maxSyncRetries; attempt++ {
		// Fetch origin
		if givenURL != "" {
			if _, err := gitx.Run(top, nil, "fetch", givenURL, "+refs/heads/*:refs/remotes/origin/*"); err != nil {
				return 2, fmt.Errorf("fetch %s: %w", givenURL, err)
			}
		} else {
			if _, err := gitx.Run(top, nil, "fetch", "origin"); err != nil {
				return 2, fmt.Errorf("fetch origin: %w", err)
			}
		}

		oursCommit, err := gitx.HeadCommit(top)
		if err != nil {
			return 2, err
		}

		// Check if origin has this branch
		theirsCommit := ""
		if out, err := gitx.Run(top, nil, "rev-parse", "--verify", remoteRef); err == nil {
			theirsCommit = strings.TrimSpace(out)
		}

		// zgpqhmwnhwpktyzj:b1975699faf889ca1b0d78acaa7b85dcbbfdb028d55c1e3f8896b3c07bf13fdb: if newest commit at origin does not descend from previously fetched one, keep earlier state and fail
		if prevRemoteCommit != "" && theirsCommit != "" && !gitx.IsAncestor(top, prevRemoteCommit, theirsCommit) {
			_, _ = gitx.Run(top, nil, "update-ref", remoteRef, prevRemoteCommit)
			return 2, fmt.Errorf("origin history was rewritten (newest commit %s does not descend from %s)", Shorten(theirsCommit, 8), Shorten(prevRemoteCommit, 8))
		}

		received := 0
		var commitPtr *string

		if theirsCommit != "" && theirsCommit != oursCommit {
			// Count received commits (theirs not in ours)
			if cntOut, err := gitx.Run(top, nil, "rev-list", "--count", oursCommit+".."+theirsCommit); err == nil {
				received, _ = strconv.Atoi(strings.TrimSpace(cntOut))
			}

			plan, err := repo.PlanMerge(top, common, oursCommit, theirsCommit)
			if err != nil {
				return 2, err
			}

			hasDecisionFlags := p.HasFlag("mine") || p.HasFlag("theirs") || len(p.MultiFlags["mine-term"]) > 0 || len(p.MultiFlags["theirs-term"]) > 0
			if plan.UpToDate {
				if hasDecisionFlags {
					return 2, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
				}
			}
			if !plan.UpToDate {
				// jyymzvhkktvxhmts:9af0e9eb214d1562f73eeb8036da9eaa487c186b4f55a54b5631a64cb7b58891: if decision flags were given and origin fetched a further change to a named req or term, decide nothing
				if hasDecisionFlags && prevRemoteRepo != nil && plan.HasConflicts() {
					namedIDs, nerr := parseConflictIDs(tx.Repo, p)
					if nerr == nil {
						for id := range namedIDs {
							prevHead := ""
							if pr := prevRemoteRepo.Reqs[id]; pr != nil {
								prevHead = pr.HeadID
							}
							newHead := ""
							if nr := plan.TheirsRepo.Reqs[id]; nr != nil {
								newHead = nr.HeadID
							}
							if prevHead != newHead {
								return a.outputSyncConflicts(jsonMode, plan, allNotices, nil)
							}
						}
					}
					namedTerms, terr := parseTermConflictChoices(p)
					if terr == nil {
						for h := range namedTerms {
							prevLT := prevRemoteRepo.Terms[h]
							newLT := plan.TheirsRepo.Terms[h]
							if !sameLoadedTerm(prevLT, newLT) {
								return a.outputSyncConflicts(jsonMode, plan, allNotices, nil)
							}
						}
					}
				}

				if plan.HasConflicts() {
					code, decisions, termDecisions, msg, tempFiles, derr := a.resolveConflicts(tx, plan, p, true)
					if derr != nil {
						if len(tempFiles) > 0 {
							return 2, fmt.Errorf("%v (edited file kept at: %s)", derr, strings.Join(tempFiles, ", "))
						}
						return 2, derr
					}
					if code == 1 {
						return a.outputSyncConflicts(jsonMode, plan, allNotices, tempFiles)
					}
					if code == 0 && decisions == nil && termDecisions == nil {
						// User quit interactively -> nothing changed
						return a.outputSyncConflicts(jsonMode, plan, allNotices, tempFiles)
					}

					// If interactive, lock was released and re-acquired; check if ours changed (gqjszpqzsszpswxq:deebc8e2a51a317106fd402106095047e5206cb7803fbe2e6c91831376e1984e)
					curHead, _ := gitx.HeadCommit(top)
					if curHead != oursCommit {
						if len(tempFiles) > 0 {
							return 2, fmt.Errorf("repository changed while waiting for input (edited file kept at: %s)", strings.Join(tempFiles, ", "))
						}
						return 2, errors.New("repository changed while waiting for input; decisions discarded")
					}

					authorDate, derr := gitx.AuthorDate()
					if derr != nil {
						return 2, derr
					}
					mergedCommit, after, mNotices, merr := repo.ExecuteMerge(top, common, plan, decisions, termDecisions, msg, tx.Author, tx.Agent, authorDate)
					if merr != nil {
						if len(tempFiles) > 0 {
							return 2, fmt.Errorf("%v (edited file kept at: %s)", merr, strings.Join(tempFiles, ", "))
						}
						return 2, merr
					}
					// Clean up temp files on success
					for _, tf := range tempFiles {
						_ = os.Remove(tf)
					}
					commitPtr = &mergedCommit
					allNotices = append(allNotices, mNotices...)
					allNotices = append(allNotices, computeIncomingAffected(tx.Repo, after)...)
				} else {
					// No conflicts: fast-forward or clean merge
					if hasDecisionFlags {
						return 2, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
					}
					msg := p.Flags["m"]
					if msg == "" {
						msg = "sync"
					} else {
						msg, err = core.NormalizeString(msg)
						if err != nil || msg == "" {
							return 2, errors.New("-m message must not be empty")
						}
					}
					authorDate, derr := gitx.AuthorDate()
					if derr != nil {
						return 2, derr
					}
					mergedCommit, after, mNotices, merr := repo.ExecuteMerge(top, common, plan, nil, nil, msg, tx.Author, tx.Agent, authorDate)
					if merr != nil {
						return 2, merr
					}
					if !plan.FastForward && mergedCommit != "" {
						commitPtr = &mergedCommit
					}
					allNotices = append(allNotices, mNotices...)
					allNotices = append(allNotices, computeIncomingAffected(tx.Repo, after)...)
				}
			}
		} else if p.HasFlag("mine") || p.HasFlag("theirs") || len(p.MultiFlags["mine-term"]) > 0 || len(p.MultiFlags["theirs-term"]) > 0 {
			return 2, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
		}

		// Count commits to send to origin
		newHead, err := gitx.HeadCommit(top)
		if err != nil {
			return 2, err
		}
		sent := 0
		if theirsCommit == "" {
			if cntOut, err := gitx.Run(top, nil, "rev-list", "--count", newHead); err == nil {
				sent, _ = strconv.Atoi(strings.TrimSpace(cntOut))
			}
		} else if newHead != theirsCommit {
			if cntOut, err := gitx.Run(top, nil, "rev-list", "--count", theirsCommit+".."+newHead); err == nil {
				sent, _ = strconv.Atoi(strings.TrimSpace(cntOut))
			}
		}

		// Push to origin if needed (pzprgqgzxnqjmnvm:e1de0837e4152e29006e986be2a06d774e0ce4c4c95f312f7d70517be0906a19: never force-push)
		if sent > 0 {
			// hnqqpnyhykgtqrnq:ba2bb9c8a197d1934e93e24deddc0a3c8ba9e7a160d88b3114f1545212c897d3, pthysqtwkvmzgktm:914c90774886d75662a19706e009f484d4d4c03600136a06a0a1d8040ed3af57: verify history soundness from last common commit before sending
			hRep, herr := repo.AnalyzeHistory(top, common, newHead, theirsCommit)
			if herr != nil {
				return 2, herr
			}
			if len(hRep.Errors) > 0 {
				return 2, ErrWithFindings(fmt.Sprintf("history is not sound: %s", hRep.Errors[0].Message), hRep.Errors)
			}
			pushTarget := fetchTarget
			if _, pushErr := gitx.Run(top, nil, "push", pushTarget, branch+":"+branch); pushErr != nil {
				// If non-fast-forward because origin changed in the meantime, retry (kxghnyxtnytgrwyn:f23f23f8273bc56b17bc7c13266f679c0bbc25c53e9afd87d701d42a645f7a0b)
				if strings.Contains(pushErr.Error(), "non-fast-forward") || strings.Contains(pushErr.Error(), "fetch first") {
					prevRemoteCommit = theirsCommit
					continue
				}
				// pqstrnpryqytnsrp:d9dad8f703d8a2df32a98fd8fa4120eec4178746796c48fd314877a48221190c: keep finished merge, fail with error
				return 2, fmt.Errorf("push failed (merge kept locally; run shall sync again): %w", pushErr)
			}
			// Update local remote-tracking ref
			_, _ = gitx.Run(top, nil, "update-ref", remoteRef, newHead)
		}

		// gktszmytmyzwvrvq:08809a42d45d7fa104f1903627af95c8f3df3618783ca271ea1b23f539fce7fe, mjwgpvrxjwnjgsjg:d3f5f38d1e7b5c5e7f0e675f2a8f1fe7c742551272d5e36119e64e9b0a960a32: set or replace origin URL once exchange succeeded
		if givenURL != "" {
			if hasOrigin {
				_, _ = gitx.Run(top, nil, "remote", "set-url", "origin", givenURL)
			} else {
				_, _ = gitx.Run(top, nil, "remote", "add", "origin", givenURL)
			}
		}

		sn := gitx.SyncNeeded(top)
		if jsonMode {
			out := map[string]any{
				"commit":         commitPtr,
				"received":       received,
				"sent":           sent,
				"conflicts":      []any{},
				"term-conflicts": []any{},
			}
			if len(allNotices) > 0 {
				out["notices"] = allNotices
			}
			if sn != nil {
				out["sync-needed"] = sn
			}
			return 0, WriteJSON(a.Stdout, out)
		}
		fmt.Fprintf(a.Stdout, "Synced: %d received, %d sent.\n", received, sent)
		PrintFindingsText(a.Stdout, nil, allNotices)
		PrintSyncNeededText(a.Stdout, sn)
		return 0, nil
	}

	return 2, errors.New("origin kept changing during sync; try again")
}

func (a *App) outputSyncConflicts(jsonMode bool, plan *repo.MergePlan, notices []repo.Finding, tempFiles []string) (int, error) {
	conflictsJSON := buildConflictsJSON(plan)
	termConflictsJSON := buildTermConflictsJSON(plan)
	if jsonMode {
		out := map[string]any{
			"commit":         nil,
			"received":       0,
			"sent":           0,
			"conflicts":      conflictsJSON,
			"term-conflicts": termConflictsJSON,
		}
		if len(notices) > 0 {
			out["notices"] = notices
		}
		return 1, WriteJSON(a.Stdout, out)
	}
	total := len(plan.Conflicts) + len(plan.TermConflicts)
	fmt.Fprintf(a.Stdout, "%d conflict(s) found:\n", total)
	var ids []string
	for _, c := range plan.Conflicts {
		ids = append(ids, Shorten(c.ID, 8))
		fmt.Fprintf(a.Stdout, "\nConflict on %s:\n", Shorten(c.ID, 8))
		printConflictDiff(a.Stdout, plan.MergedConfig, c)
	}
	for _, tc := range plan.TermConflicts {
		fmt.Fprintf(a.Stdout, "\nTerm conflict on %q:\n", tc.Mine.Term.Term)
		printTermConflictDiff(a.Stdout, tc)
	}
	var hints []string
	if len(ids) > 0 {
		hints = append(hints, fmt.Sprintf("--mine %s (or --theirs)", strings.Join(ids, ",")))
	}
	for _, tc := range plan.TermConflicts {
		hints = append(hints, fmt.Sprintf("--mine-term %q (or --theirs-term)", tc.Mine.Term.Term))
	}
	fmt.Fprintf(a.Stdout, "\nResolve with: shall sync %s -m \"...\"\n", strings.Join(hints, " "))
	if len(tempFiles) > 0 {
		fmt.Fprintf(a.Stdout, "Temporary editor file(s) kept: %s\n", strings.Join(tempFiles, ", "))
	}
	PrintFindingsText(a.Stdout, nil, notices)
	return 1, nil
}

func buildTermConflictsJSON(plan *repo.MergePlan) []map[string]any {
	out := make([]map[string]any, 0, len(plan.TermConflicts))
	for _, tc := range plan.TermConflicts {
		out = append(out, map[string]any{
			"mine":   termToJSON(tc.Mine.Term, "", false),
			"theirs": termToJSON(tc.Theirs.Term, "", false),
		})
	}
	return out
}

func printTermConflictDiff(w interface{ Write([]byte) (int, error) }, tc repo.TermConflict) {
	m, t := tc.Mine.Term, tc.Theirs.Term
	if m.Term != t.Term {
		fmt.Fprintf(w, "  term:         mine=%q  theirs=%q\n", m.Term, t.Term)
	}
	if m.Status != t.Status {
		fmt.Fprintf(w, "  status:       mine=%s  theirs=%s\n", m.Status, t.Status)
	}
	if m.Description != t.Description {
		fmt.Fprintf(w, "  description:\n    mine:   %s\n    theirs: %s\n", m.Description, t.Description)
	}
	if m.Abbreviation != t.Abbreviation {
		fmt.Fprintf(w, "  abbreviation: mine=%q  theirs=%q\n", m.Abbreviation, t.Abbreviation)
	}
}

func sameLoadedTerm(a, b *repo.LoadedTerm) bool {
	if a == nil || a.Term == nil {
		return b == nil || b.Term == nil
	}
	if b == nil || b.Term == nil {
		return false
	}
	if !a.Term.SameState(b.Term) || len(a.Term.Entries) != len(b.Term.Entries) {
		return false
	}
	for i := range a.Term.Entries {
		if !a.Term.Entries[i].Equal(b.Term.Entries[i]) {
			return false
		}
	}
	return true
}

func parseTermConflictChoices(p *ParsedArgs) (map[string]string, error) {
	choices := map[string]string{}
	add := func(list []string, side string) error {
		for _, raw := range list {
			norm, err := core.NormalizeString(raw)
			if err != nil || norm == "" {
				return fmt.Errorf("invalid term name %q", raw)
			}
			h := core.TermHash(norm)
			if _, dup := choices[h]; dup {
				return fmt.Errorf("term %q named more than once in --mine-term/--theirs-term", norm)
			}
			choices[h] = side
		}
		return nil
	}
	if err := add(p.MultiFlags["mine-term"], "mine"); err != nil {
		return nil, err
	}
	if err := add(p.MultiFlags["theirs-term"], "theirs"); err != nil {
		return nil, err
	}
	return choices, nil
}

func buildConflictsJSON(plan *repo.MergePlan) []map[string]any {
	out := make([]map[string]any, 0, len(plan.Conflicts))
	opts := repo.ViewOptions{Full: true, OmitBacklinks: true}
	for _, c := range plan.Conflicts {
		mineMap := repo.BuildReqMap(plan.OursRepo, plan.OursRepo.Config, c.Mine, c.Mine.Req.Content, c.Mine.Version, opts)
		theirsMap := repo.BuildReqMap(plan.TheirsRepo, plan.TheirsRepo.Config, c.Theirs, c.Theirs.Req.Content, c.Theirs.Version, opts)
		out = append(out, map[string]any{
			"id":     c.ID,
			"mine":   mineMap,
			"theirs": theirsMap,
		})
	}
	return out
}

func printConflictDiff(w interface{ Write([]byte) (int, error) }, cfg *core.Config, c repo.Conflict) {
	m, t := c.Mine.Req, c.Theirs.Req
	if m.Content.Text != t.Content.Text {
		fmt.Fprintf(w, "  text:\n    mine:   %s\n    theirs: %s\n", m.Content.Text, t.Content.Text)
	}
	if m.Content.Formal != t.Content.Formal {
		fmt.Fprintf(w, "  formal:\n    mine:   %s\n    theirs: %s\n", m.Content.Formal, t.Content.Formal)
	}
	if m.Content.FormalLanguage != t.Content.FormalLanguage {
		fmt.Fprintf(w, "  formal-language: mine=%s  theirs=%s\n", m.Content.FormalLanguage, t.Content.FormalLanguage)
	}
	if m.Status != t.Status {
		fmt.Fprintf(w, "  status:   mine=%s  theirs=%s\n", m.Status, t.Status)
	}
	if !core.EqualStringSlice(m.Group, t.Group) {
		fmt.Fprintf(w, "  group:    mine=%s  theirs=%s\n", core.FormatGroupPath(m.Group), core.FormatGroupPath(t.Group))
	}
	if !core.EqualStringSlice(m.Labels, t.Labels) {
		fmt.Fprintf(w, "  labels:   mine=%s  theirs=%s\n", strings.Join(m.Labels, ","), strings.Join(t.Labels, ","))
	}
	if m.Rationale != t.Rationale {
		fmt.Fprintf(w, "  rationale:\n    mine:   %s\n    theirs: %s\n", m.Rationale, t.Rationale)
	}
	if !reflect.DeepEqual(m.Links, t.Links) {
		fmt.Fprintf(w, "  links:\n    mine:   %s\n    theirs: %s\n", strings.ReplaceAll(formatLinksForEditor(m.Links), "\n", "; "), strings.ReplaceAll(formatLinksForEditor(t.Links), "\n", "; "))
	}
	if !reflect.DeepEqual(m.Attachments, t.Attachments) {
		fmt.Fprintf(w, "  attachment:\n    mine:   %s\n    theirs: %s\n", strings.ReplaceAll(formatAttsForEditor(m.Attachments), "\n", "; "), strings.ReplaceAll(formatAttsForEditor(t.Attachments), "\n", "; "))
	}
	if !reflect.DeepEqual(m.Content.Attachments, t.Content.Attachments) {
		fmt.Fprintf(w, "  content.attachment:\n    mine:   %s\n    theirs: %s\n", strings.ReplaceAll(formatAttsForEditor(m.Content.Attachments), "\n", "; "), strings.ReplaceAll(formatAttsForEditor(t.Content.Attachments), "\n", "; "))
	}
	customKeys := map[string]bool{}
	for k := range m.Custom {
		customKeys[k] = true
	}
	for k := range t.Custom {
		customKeys[k] = true
	}
	for k := range m.Content.Custom {
		customKeys[k] = true
	}
	for k := range t.Content.Custom {
		customKeys[k] = true
	}
	var sortedCustom []string
	for k := range customKeys {
		sortedCustom = append(sortedCustom, k)
	}
	sort.Strings(sortedCustom)
	for _, k := range sortedCustom {
		mv := formatCustomValForEditor(cfg, m, k)
		tv := formatCustomValForEditor(cfg, t, k)
		if mv != tv {
			fmt.Fprintf(w, "  %s: mine=%s  theirs=%s\n", k, mv, tv)
		}
	}
}

func parseConflictIDs(r *repo.Repository, p *ParsedArgs) (map[string]string, error) {
	choices := map[string]string{}
	addList := func(raw, side string) error {
		if raw == "" {
			return nil
		}
		for _, tok := range strings.Split(raw, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			fullID, err := r.ResolveID(tok, false)
			if err != nil {
				return err
			}
			if _, dup := choices[fullID]; dup {
				return fmt.Errorf("requirement %s named more than once in --mine/--theirs", fullID)
			}
			choices[fullID] = side
		}
		return nil
	}
	if err := addList(p.Flags["mine"], "mine"); err != nil {
		return nil, err
	}
	if err := addList(p.Flags["theirs"], "theirs"); err != nil {
		return nil, err
	}
	return choices, nil
}

// resolveConflicts resolves all requirement and term conflicts via flags or interactively (if allowInteractive).
// Returns exitCode (0 = resolved, 1 = undecided), reqDecisions, termDecisions, commit message, tempFiles, err.
func (a *App) resolveConflicts(tx *repo.WriteTx, plan *repo.MergePlan, p *ParsedArgs, allowInteractive bool) (int, map[string]repo.ConflictDecision, map[string]repo.TermConflictDecision, string, []string, error) {
	conflictByID := map[string]repo.Conflict{}
	for _, c := range plan.Conflicts {
		conflictByID[c.ID] = c
	}
	termConflictByHash := map[string]repo.TermConflict{}
	for _, tc := range plan.TermConflicts {
		termConflictByHash[tc.Hash] = tc
	}

	hasReqFieldOverrides := p.HasFlag("text") || p.HasFlag("formal") || p.HasFlag("formal-language") ||
		p.HasFlag("status") || p.HasFlag("group") || p.HasFlag("labels") || p.HasFlag("rationale") ||
		len(p.CustomFlags) > 0
	hasTermFieldOverrides := p.HasFlag("description") || p.HasFlag("abbreviation")
	hasReqDecisionFlags := p.HasFlag("mine") || p.HasFlag("theirs")
	hasTermDecisionFlags := len(p.MultiFlags["mine-term"]) > 0 || len(p.MultiFlags["theirs-term"]) > 0

	if hasReqDecisionFlags || hasTermDecisionFlags {
		if !p.HasFlag("m") {
			return 2, nil, nil, "", nil, errors.New("--mine/--theirs/--mine-term/--theirs-term require -m")
		}
		msg, err := core.NormalizeString(p.Flags["m"])
		if err != nil || msg == "" {
			return 2, nil, nil, "", nil, errors.New("-m message must not be empty")
		}
		choices, err := parseConflictIDs(plan.OursRepo, p)
		if err != nil {
			return 2, nil, nil, "", nil, err
		}
		for id := range choices {
			if _, ok := conflictByID[id]; !ok {
				return 2, nil, nil, "", nil, fmt.Errorf("requirement %s is not in conflict", id)
			}
		}
		termChoices, err := parseTermConflictChoices(p)
		if err != nil {
			return 2, nil, nil, "", nil, err
		}
		for h := range termChoices {
			if _, ok := termConflictByHash[h]; !ok {
				return 2, nil, nil, "", nil, fmt.Errorf("named term is not in conflict")
			}
		}
		// hyjtsmnkhwzrgntn:75ae3e994b9c392ef464189d2eade769aafe0a56f32ec49858d5a3bed1e03412, pjhyhrknwmmvgsvg:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d: all conflicts of both kinds must be decided in one call
		if len(choices) != len(plan.Conflicts) || len(termChoices) != len(plan.TermConflicts) {
			return 1, nil, nil, "", nil, nil
		}
		if hasReqFieldOverrides && (len(plan.Conflicts) != 1 || len(plan.TermConflicts) != 0) {
			return 2, nil, nil, "", nil, errors.New("requirement field options can only be used when a single requirement is the only conflict")
		}
		if hasTermFieldOverrides && (len(plan.TermConflicts) != 1 || len(plan.Conflicts) != 0) {
			return 2, nil, nil, "", nil, errors.New("--description and --abbreviation can only be used when a single term is the only conflict")
		}

		decisions := map[string]repo.ConflictDecision{}
		for _, c := range plan.Conflicts {
			var chosen *core.Requirement
			if choices[c.ID] == "mine" {
				chosen = c.Mine.Req.Clone()
			} else {
				chosen = c.Theirs.Req.Clone()
			}
			if hasReqFieldOverrides {
				if _, _, err := applyFieldModifications(plan.MergedConfig, chosen, p); err != nil {
					return 2, nil, nil, "", nil, err
				}
			}
			decisions[c.ID] = repo.ConflictDecision{
				ID:      c.ID,
				Req:     chosen,
				Message: msg,
			}
		}

		termDecisions := map[string]repo.TermConflictDecision{}
		for _, tc := range plan.TermConflicts {
			var chosen *core.Term
			if termChoices[tc.Hash] == "mine" {
				chosen = tc.Mine.Term.Clone()
			} else {
				chosen = tc.Theirs.Term.Clone()
			}
			if hasTermFieldOverrides {
				if p.HasFlag("description") {
					d, err := core.NormalizeString(p.Flags["description"])
					if err != nil {
						return 2, nil, nil, "", nil, err
					}
					if err := core.ValidateTermDescription(d); err != nil {
						return 2, nil, nil, "", nil, err
					}
					chosen.Description = d
				}
				if p.HasFlag("abbreviation") {
					ab, err := core.NormalizeString(p.Flags["abbreviation"])
					if err != nil {
						return 2, nil, nil, "", nil, err
					}
					if ab != "" {
						if err := core.ValidateTermName(ab, 32, "abbreviation"); err != nil {
							return 2, nil, nil, "", nil, err
						}
					}
					chosen.Abbreviation = ab
				}
			}
			termDecisions[tc.Hash] = repo.TermConflictDecision{
				Hash:    tc.Hash,
				Term:    chosen,
				Message: msg,
			}
		}
		return 0, decisions, termDecisions, msg, nil, nil
	}

	if hasReqFieldOverrides || hasTermFieldOverrides {
		return 2, nil, nil, "", nil, errors.New("field options on sync/merge require --mine/--theirs or --mine-term/--theirs-term")
	}

	// snrqmxpkknyhgrtw:a4cc1504f5a7f1c124082ab6f34ea3360f55980b6ce08889168a713e0140fb42: never ask if SHALL_AGENT is set, --json, not a terminal, or plumbing merge
	isTTY := a.forceInteractive || (IsTerminal(a.Stdin) && IsTerminal(a.Stdout))
	if !allowInteractive || p.Bools["json"] || os.Getenv("SHALL_AGENT") != "" || !isTTY {
		return 1, nil, nil, "", nil, nil
	}

	// Interactive resolution (pswqwyyhyyntthys:68c400f1e639f59eaa0a2d5d629692fbdf2a45a17e018137630c74ab5e2d0f60, whjhhgwpmzhkhnxs:1e08cba0260c488c08bc3349f88c365f6f21e3eb30e5955a6e71dc922101b913, gqjszpqzsszpswxq:deebc8e2a51a317106fd402106095047e5206cb7803fbe2e6c91831376e1984e, pjhyhrknwmmvgsvg:4a9174f59176677589c77399a813c8eef3aa565fe99f407a355dcfb924d54d2d)
	tx.Lock.Release()
	reader := bufio.NewReader(a.Stdin)
	decisions := map[string]repo.ConflictDecision{}
	termDecisions := map[string]repo.TermConflictDecision{}
	var decisionMsgs []string
	var tempFiles []string

	for _, c := range plan.Conflicts {
		fmt.Fprintf(a.Stdout, "\nConflict on %s:\n", Shorten(c.ID, 8))
		printConflictDiff(a.Stdout, plan.MergedConfig, c)

		var chosen *core.Requirement
		conflictTempPath := ""
		for chosen == nil {
			fmt.Fprint(a.Stdout, "Choose [m]ine, [t]heirs, [e]dit, or [q]uit: ")
			line, err := reader.ReadString('\n')
			if err != nil {
				tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
				return 0, nil, nil, "", tempFiles, nil
			}
			ans := strings.TrimSpace(strings.ToLower(line))
			switch ans {
			case "m", "mine":
				chosen = c.Mine.Req.Clone()
			case "t", "theirs":
				chosen = c.Theirs.Req.Clone()
			case "q", "quit":
				tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
				return 0, nil, nil, "", tempFiles, nil
			case "e", "edit":
				tf, res, eerr := editConflictInEditor(tx.Repo.Root, plan.MergedConfig, c, conflictTempPath)
				if tf != "" && conflictTempPath == "" {
					conflictTempPath = tf
					tempFiles = append(tempFiles, tf)
				}
				if eerr != nil {
					fmt.Fprintf(a.Stdout, "Editor error: %v\n", eerr)
					continue
				}
				chosen = res
			default:
				fmt.Fprintln(a.Stdout, "Please enter m, t, e, or q.")
			}
		}

		msg := p.Flags["m"]
		if msg == "" {
			for msg == "" {
				fmt.Fprint(a.Stdout, "Reason for decision: ")
				line, err := reader.ReadString('\n')
				if err != nil {
					tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
					return 0, nil, nil, "", tempFiles, nil
				}
				norm, nerr := core.NormalizeString(line)
				if nerr != nil || norm == "" {
					fmt.Fprintln(a.Stdout, "Reason must not be empty.")
					continue
				}
				msg = norm
			}
		} else {
			var nerr error
			msg, nerr = core.NormalizeString(msg)
			if nerr != nil || msg == "" {
				tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
				return 2, nil, nil, "", tempFiles, errors.New("-m message must not be empty")
			}
		}
		decisions[c.ID] = repo.ConflictDecision{ID: c.ID, Req: chosen, Message: msg}
		decisionMsgs = append(decisionMsgs, msg)
	}

	for _, tc := range plan.TermConflicts {
		fmt.Fprintf(a.Stdout, "\nTerm conflict on %q:\n", tc.Mine.Term.Term)
		printTermConflictDiff(a.Stdout, tc)

		var chosen *core.Term
		conflictTempPath := ""
		for chosen == nil {
			fmt.Fprint(a.Stdout, "Choose [m]ine, [t]heirs, [e]dit, or [q]uit: ")
			line, err := reader.ReadString('\n')
			if err != nil {
				tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
				return 0, nil, nil, "", tempFiles, nil
			}
			ans := strings.TrimSpace(strings.ToLower(line))
			switch ans {
			case "m", "mine":
				chosen = tc.Mine.Term.Clone()
			case "t", "theirs":
				chosen = tc.Theirs.Term.Clone()
			case "q", "quit":
				tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
				return 0, nil, nil, "", tempFiles, nil
			case "e", "edit":
				tf, res, eerr := editTermConflictInEditor(tx.Repo.Root, tc, conflictTempPath)
				if tf != "" && conflictTempPath == "" {
					conflictTempPath = tf
					tempFiles = append(tempFiles, tf)
				}
				if eerr != nil {
					fmt.Fprintf(a.Stdout, "Editor error: %v\n", eerr)
					continue
				}
				chosen = res
			default:
				fmt.Fprintln(a.Stdout, "Please enter m, t, e, or q.")
			}
		}

		msg := p.Flags["m"]
		if msg == "" {
			for msg == "" {
				fmt.Fprint(a.Stdout, "Reason for decision: ")
				line, err := reader.ReadString('\n')
				if err != nil {
					tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
					return 0, nil, nil, "", tempFiles, nil
				}
				norm, nerr := core.NormalizeString(line)
				if nerr != nil || norm == "" {
					fmt.Fprintln(a.Stdout, "Reason must not be empty.")
					continue
				}
				msg = norm
			}
		} else {
			var nerr error
			msg, nerr = core.NormalizeString(msg)
			if nerr != nil || msg == "" {
				tx.Lock, _ = repo.AcquireLock(tx.Repo.GitCommonDir)
				return 2, nil, nil, "", tempFiles, errors.New("-m message must not be empty")
			}
		}
		termDecisions[tc.Hash] = repo.TermConflictDecision{Hash: tc.Hash, Term: chosen, Message: msg}
		decisionMsgs = append(decisionMsgs, msg)
	}

	// Re-acquire lock before committing
	lock, lerr := repo.AcquireLock(tx.Repo.GitCommonDir)
	if lerr != nil {
		return 2, nil, nil, "", tempFiles, lerr
	}
	tx.Lock = lock

	commitMsg := p.Flags["m"]
	if commitMsg == "" {
		commitMsg = strings.Join(decisionMsgs, "; ")
	}
	return 0, decisions, termDecisions, commitMsg, tempFiles, nil
}

func editTermConflictInEditor(repoRoot string, tc repo.TermConflict, existingPath string) (string, *core.Term, error) {
	m, t := tc.Mine.Term, tc.Theirs.Term
	tfPath := existingPath
	if tfPath == "" {
		tf, err := os.CreateTemp("", "shall-term-conflict-*.txt")
		if err != nil {
			return "", nil, err
		}
		tfPath = tf.Name()
		var b strings.Builder
		writeField := func(name, mv, tv string) {
			if mv == tv {
				return
			}
			fmt.Fprintf(&b, "# field: %s\n<<<<<<< mine\n%s\n=======\n%s\n>>>>>>> theirs\n\n", name, mv, tv)
		}
		writeField("term", m.Term, t.Term)
		writeField("status", m.Status, t.Status)
		writeField("description", m.Description, t.Description)
		writeField("abbreviation", m.Abbreviation, t.Abbreviation)
		if _, err := tf.WriteString(b.String()); err != nil {
			_ = tf.Close()
			return tfPath, nil, err
		}
		_ = tf.Close()
	}

	editor := gitx.Editor(repoRoot)
	cmd := exec.Command("sh", "-c", editor+` "$1"`, "--", tfPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return tfPath, nil, fmt.Errorf("editor failed: %w", err)
	}
	edited, err := os.ReadFile(tfPath)
	if err != nil {
		return tfPath, nil, err
	}
	text := string(edited)
	if strings.Contains(text, "<<<<<<<") || strings.Contains(text, "=======") || strings.Contains(text, ">>>>>>>") {
		return tfPath, nil, errors.New("conflict markers still present in edited file")
	}

	res := m.Clone()
	var curField string
	var curLines []string
	flush := func() error {
		if curField == "" {
			return nil
		}
		lines := append([]string(nil), curLines...)
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		val, err := core.NormalizeString(strings.Join(lines, "\n"))
		if err != nil {
			return err
		}
		switch curField {
		case "term":
			if err := core.ValidateTermName(val, 128, "term"); err != nil {
				return err
			}
			if core.TermHash(val) != tc.Hash {
				return fmt.Errorf("term spelling %q changes the term key", val)
			}
			res.Term = val
		case "status":
			if !core.IsValidTermStatus(val) {
				return fmt.Errorf("invalid term status %q", val)
			}
			res.Status = val
		case "description":
			if err := core.ValidateTermDescription(val); err != nil {
				return err
			}
			res.Description = val
		case "abbreviation":
			if val != "" {
				if err := core.ValidateTermName(val, 32, "abbreviation"); err != nil {
					return err
				}
			}
			res.Abbreviation = val
		}
		return nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "# field: ") {
			if err := flush(); err != nil {
				return tfPath, nil, err
			}
			curField = strings.TrimSpace(strings.TrimPrefix(line, "# field: "))
			curLines = nil
		} else if curField != "" {
			curLines = append(curLines, line)
		}
	}
	if err := flush(); err != nil {
		return tfPath, nil, err
	}
	return tfPath, res, nil
}

// editConflictInEditor opens the Git editor on a temp file outside the repo with conflict markers.
// Reuses existingPath when retrying so edited text is never lost (xyzqssxgqkzpgxkv:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33).
// Ref: kwgjvkjnmnrkmpmp:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177, yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a, xyzqssxgqkzpgxkv:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33, hrnynjkqznqnrwgv:e4a2b07fd66875c53c0cc1882d94e0162740dd8fbfb8b4d8690da9c32b679375, vzgxnwjvjtzhwtzz:7dee2ab5026d99250fb7c1bc7d11b68ae0e841efa706b43e47ccc0c8074d0080
func editConflictInEditor(repoRoot string, cfg *core.Config, c repo.Conflict, existingPath string) (string, *core.Requirement, error) {
	m, t := c.Mine.Req, c.Theirs.Req
	tfPath := existingPath

	if tfPath == "" {
		tf, err := os.CreateTemp("", "shall-conflict-*.txt")
		if err != nil {
			return "", nil, err
		}
		tfPath = tf.Name()

		var b strings.Builder
		writeField := func(name, mv, tv string) {
			if mv == tv {
				return
			}
			fmt.Fprintf(&b, "# field: %s\n<<<<<<< mine\n%s\n=======\n%s\n>>>>>>> theirs\n\n", name, mv, tv)
		}
		writeField("text", m.Content.Text, t.Content.Text)
		writeField("formal", m.Content.Formal, t.Content.Formal)
		writeField("formal-language", m.Content.FormalLanguage, t.Content.FormalLanguage)
		writeField("status", m.Status, t.Status)
		writeField("group", core.FormatGroupPath(m.Group), core.FormatGroupPath(t.Group))
		writeField("labels", strings.Join(m.Labels, ","), strings.Join(t.Labels, ","))
		writeField("rationale", m.Rationale, t.Rationale)

		// Differing links (yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a: one line each)
		if !reflect.DeepEqual(m.Links, t.Links) {
			writeField("links", formatLinksForEditor(m.Links), formatLinksForEditor(t.Links))
		}
		// Differing illustrations (yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a: one line each)
		if !reflect.DeepEqual(m.Attachments, t.Attachments) {
			writeField("attachment", formatAttsForEditor(m.Attachments), formatAttsForEditor(t.Attachments))
		}
		// Differing binding attachments (yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a: one line each)
		if !reflect.DeepEqual(m.Content.Attachments, t.Content.Attachments) {
			writeField("content.attachment", formatAttsForEditor(m.Content.Attachments), formatAttsForEditor(t.Content.Attachments))
		}
		// Differing custom fields (both outer and content)
		customKeys := map[string]bool{}
		for k := range m.Custom {
			customKeys[k] = true
		}
		for k := range t.Custom {
			customKeys[k] = true
		}
		for k := range m.Content.Custom {
			customKeys[k] = true
		}
		for k := range t.Content.Custom {
			customKeys[k] = true
		}
		var sortedCustom []string
		for k := range customKeys {
			sortedCustom = append(sortedCustom, k)
		}
		sort.Strings(sortedCustom)
		for _, k := range sortedCustom {
			mv := formatCustomValForEditor(cfg, m, k)
			tv := formatCustomValForEditor(cfg, t, k)
			writeField(k, mv, tv)
		}

		if _, err := tf.WriteString(b.String()); err != nil {
			_ = tf.Close()
			return tfPath, nil, err
		}
		_ = tf.Close()
	}

	editor := gitx.Editor(repoRoot)
	cmd := exec.Command("sh", "-c", editor+` "$1"`, "--", tfPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return tfPath, nil, fmt.Errorf("editor failed: %w", err)
	}

	edited, err := os.ReadFile(tfPath)
	if err != nil {
		return tfPath, nil, err
	}
	text := string(edited)
	if strings.Contains(text, "<<<<<<<") || strings.Contains(text, "=======") || strings.Contains(text, ">>>>>>>") {
		return tfPath, nil, errors.New("conflict markers still present in edited file")
	}

	// Build allowed pools for links and attachments (yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a: can only be kept or removed)
	allowedLinks := map[string]core.Link{}
	for _, l := range m.Links {
		allowedLinks[l.String()] = l
	}
	for _, l := range t.Links {
		allowedLinks[l.String()] = l
	}
	allowedIllus := map[string]core.Attachment{}
	for _, att := range m.Attachments {
		allowedIllus[formatAttLine(att)] = att
	}
	for _, att := range t.Attachments {
		allowedIllus[formatAttLine(att)] = att
	}
	allowedBinding := map[string]core.Attachment{}
	for _, att := range m.Content.Attachments {
		allowedBinding[formatAttLine(att)] = att
	}
	for _, att := range t.Content.Attachments {
		allowedBinding[formatAttLine(att)] = att
	}

	res := m.Clone()
	var curField string
	var curLines []string
	flush := func() error {
		if curField == "" {
			return nil
		}
		// Strip trailing blank lines added between sections
		lines := append([]string(nil), curLines...)
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		val, err := core.NormalizeString(strings.Join(lines, "\n"))
		if err != nil {
			return err
		}
		switch curField {
		case "text":
			if val == "" {
				return errors.New("text must not be empty")
			}
			res.Content.Text = val
		case "formal":
			res.Content.Formal = val
		case "formal-language":
			res.Content.FormalLanguage = val
		case "status":
			if !core.IsValidStatus(val) {
				return fmt.Errorf("invalid status %q", val)
			}
			res.Status = val
		case "group":
			gp, err := core.ParseGroupPath(val)
			if err != nil {
				return err
			}
			if len(gp) > 0 && cfg != nil && !cfg.HasGroup(gp) {
				return fmt.Errorf("group %q is not declared", val)
			}
			res.Group = gp
		case "labels":
			if val == "" {
				res.Labels = nil
			} else {
				var ls []string
				seen := map[string]bool{}
				for _, x := range strings.Split(val, ",") {
					l := strings.TrimSpace(x)
					if cfg != nil && !cfg.HasLabel(l) {
						return fmt.Errorf("label %q is not declared", l)
					}
					if !seen[l] {
						seen[l] = true
						ls = append(ls, l)
					}
				}
				sort.Strings(ls)
				res.Labels = ls
			}
		case "rationale":
			res.Rationale = val
		case "links":
			var kept []core.Link
			seen := map[core.Link]bool{}
			for _, ln := range lines {
				ln = strings.TrimSpace(ln)
				if ln == "" {
					continue
				}
				lk, ok := allowedLinks[ln]
				if !ok {
					return fmt.Errorf("link %q was not on either side; links can only be kept or removed", ln)
				}
				if !seen[lk] {
					seen[lk] = true
					kept = append(kept, lk)
				}
			}
			core.SortLinks(kept)
			res.Links = kept
		case "attachment":
			var kept []core.Attachment
			seen := map[string]bool{}
			for _, ln := range lines {
				ln = strings.TrimSpace(ln)
				if ln == "" {
					continue
				}
				att, ok := allowedIllus[ln]
				if !ok {
					return fmt.Errorf("attachment %q was not on either side; attachments can only be kept or removed", ln)
				}
				if seen[att.Name] {
					return fmt.Errorf("duplicate attachment name %q", att.Name)
				}
				seen[att.Name] = true
				kept = append(kept, att)
			}
			core.SortAttachments(kept)
			res.Attachments = kept
		case "content.attachment":
			var kept []core.Attachment
			seen := map[string]bool{}
			for _, ln := range lines {
				ln = strings.TrimSpace(ln)
				if ln == "" {
					continue
				}
				att, ok := allowedBinding[ln]
				if !ok {
					return fmt.Errorf("binding attachment %q was not on either side; attachments can only be kept or removed", ln)
				}
				if seen[att.Name] {
					return fmt.Errorf("duplicate attachment name %q", att.Name)
				}
				seen[att.Name] = true
				kept = append(kept, att)
			}
			core.SortAttachments(kept)
			res.Content.Attachments = kept
		default:
			if core.IsValidCustomFieldName(curField) && cfg != nil {
				decl, ok := cfg.Fields[curField]
				if !ok {
					return fmt.Errorf("custom field %q is not declared", curField)
				}
				parsed, err := parseCustomFieldValue(decl.Type, val)
				if err != nil {
					return fmt.Errorf("custom field %s: %w", curField, err)
				}
				if decl.Content {
					if res.Content.Custom == nil {
						res.Content.Custom = map[string]any{}
					}
					res.Content.Custom[curField] = parsed
				} else {
					if res.Custom == nil {
						res.Custom = map[string]any{}
					}
					res.Custom[curField] = parsed
				}
			}
		}
		return nil
	}

	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "# field: ") {
			if err := flush(); err != nil {
				return tfPath, nil, err
			}
			curField = strings.TrimSpace(strings.TrimPrefix(line, "# field: "))
			curLines = nil
		} else if curField != "" {
			curLines = append(curLines, line)
		}
	}
	if err := flush(); err != nil {
		return tfPath, nil, err
	}
	if (res.Content.Formal == "") != (res.Content.FormalLanguage == "") {
		return tfPath, nil, errors.New("formal and formal-language must only occur together")
	}
	// Check attachment name uniqueness across binding and illustrations
	attNames := map[string]bool{}
	for _, a := range res.Content.Attachments {
		attNames[a.Name] = true
	}
	for _, a := range res.Attachments {
		if attNames[a.Name] {
			return tfPath, nil, fmt.Errorf("duplicate attachment name %q across binding and illustrations", a.Name)
		}
	}
	return tfPath, res, nil
}

func formatLinksForEditor(links []core.Link) string {
	lines := make([]string, len(links))
	for i, l := range links {
		lines[i] = l.String()
	}
	return strings.Join(lines, "\n")
}

func formatAttLine(a core.Attachment) string {
	return fmt.Sprintf("%s %s %s %s", a.Name, a.Type, a.Hash, a.Description)
}

func formatAttsForEditor(atts []core.Attachment) string {
	lines := make([]string, len(atts))
	for i, a := range atts {
		lines[i] = formatAttLine(a)
	}
	return strings.Join(lines, "\n")
}

func formatCustomValForEditor(cfg *core.Config, req *core.Requirement, key string) string {
	if v, ok := req.Content.Custom[key]; ok {
		return fmt.Sprintf("%v", v)
	}
	if v, ok := req.Custom[key]; ok {
		return fmt.Sprintf("%v", v)
	}
	if cfg != nil {
		if decl, ok := cfg.Fields[key]; ok {
			return fmt.Sprintf("%v", decl.Default)
		}
	}
	return ""
}

// computeIncomingAffected reports affected requirements for changes arriving via sync or plumbing merge (jwhvzqrrpsyhghhh:8d8473e25774bf2be974ff51cdcb151db875f0fbbd36c71b202b7724301c7727).
func computeIncomingAffected(before, after *repo.Repository) []repo.Finding {
	if before == nil || after == nil {
		return nil
	}
	trigger := map[string]bool{}
	contentChanged := map[string]bool{}
	for id, newLR := range after.Reqs {
		if newLR.Req == nil {
			continue
		}
		oldLR, existed := before.Reqs[id]
		if !existed || oldLR.Req == nil {
			continue
		}
		if oldLR.Version != newLR.Version {
			trigger[id] = true
			contentChanged[id] = true
		}
		becameEnded := (oldLR.Req.Status != core.StatusRejected && oldLR.Req.Status != core.StatusRetired) &&
			(newLR.Req.Status == core.StatusRejected || newLR.Req.Status == core.StatusRetired)
		if becameEnded {
			trigger[id] = true
		}
	}
	for id, newPR := range after.PartnerReqs {
		if newPR.Req == nil {
			continue
		}
		oldPR, existed := before.PartnerReqs[id]
		if !existed || oldPR.Req == nil {
			continue
		}
		becameEnded := (oldPR.Req.Status != core.StatusRejected && oldPR.Req.Status != core.StatusRetired) &&
			(newPR.Req.Status == core.StatusRejected || newPR.Req.Status == core.StatusRetired)
		if oldPR.Version != newPR.Version || becameEnded {
			trigger[id] = true
		}
	}
	if aff := repo.ComputeAffectedNotice(after, trigger, contentChanged); aff != nil {
		return []repo.Finding{*aff}
	}
	return nil
}
