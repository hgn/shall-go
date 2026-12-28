package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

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

	tx, findings, err := repo.BeginWrite(a.WorkDir)
	if err != nil {
		return 2, ErrWithFindings(err.Error(), findings)
	}
	defer tx.Close()

	branch, hasOrigin, givenURL, fetchTarget, err := resolveSyncOrigin(tx.Repo.Root, a.WorkDir, p.Args)
	if err != nil {
		return 2, err
	}
	remoteRef := "refs/remotes/origin/" + branch
	prevRemoteCommit, prevRemoteRepo := loadPrevRemoteState(tx.Repo.Root, tx.Repo.GitCommonDir, remoteRef)
	allNotices := repo.FetchAllPartners(tx.Repo)

	sc := &syncContext{
		tx:               tx,
		p:                p,
		branch:           branch,
		remoteRef:        remoteRef,
		fetchTarget:      fetchTarget,
		givenURL:         givenURL,
		hasOrigin:        hasOrigin,
		prevRemoteCommit: prevRemoteCommit,
		prevRemoteRepo:   prevRemoteRepo,
		allNotices:       &allNotices,
	}
	return a.syncUntilSent(sc)
}

// A push fails for as long as others are faster, and every time somebody else has made progress.
// The limit is far above that and only ends the case of a push that is refused for another reason
// while the origin never comes to rest.
const defaultSyncAttempts = 100

// syncUntilSent starts over as long as the origin changes before the changes are sent
// (kxghnyxtnytgrwyn:f23f23f8273bc56b17bc7c13266f679c0bbc25c53e9afd87d701d42a645f7a0b).
func (a *App) syncUntilSent(sc *syncContext) (int, error) {
	limit := a.syncAttempts
	if limit == 0 {
		limit = defaultSyncAttempts
	}
	for attempt := 1; ; attempt++ {
		done, exitCode, err := a.runSyncAttempt(sc)
		if done {
			return exitCode, err
		}
		if gitx.IsInterrupted() {
			return 2, gitx.ErrInterrupted
		}
		if attempt >= limit {
			return 2, fmt.Errorf("origin kept changing during %d attempts: %w", attempt, err)
		}
		// Copies that failed together should not try again together.
		time.Sleep(rand.N(time.Duration(min(attempt, 10)) * 20 * time.Millisecond))
		if sc.p.decides() {
			sc.p, sc.decided = sc.p.withoutDecisions(), true
		}
	}
}

type syncContext struct {
	tx               *repo.WriteTx
	p                *ParsedArgs
	branch           string
	remoteRef        string
	fetchTarget      string
	givenURL         string
	hasOrigin        bool
	prevRemoteCommit string
	prevRemoteRepo   *repo.Repository
	allNotices       *[]repo.Finding
	// incoming describes what the merge of the last attempt brought, relative to the state before
	// the command.
	incoming []repo.Finding
	received int
	commit   *string
	// decided is set when an earlier attempt has used the decisions of the command line.
	decided bool
}

func (sc *syncContext) notices() []repo.Finding {
	return slices.Concat(*sc.allNotices, sc.incoming)
}

func resolveSyncOrigin(top, workDir string, args []string) (branch string, hasOrigin bool, givenURL, fetchTarget string, err error) {
	branch, err = gitx.CurrentBranch(top)
	if err != nil || branch == "" {
		return "", false, "", "", errors.New("sync requires a checked-out branch (HEAD is detached)")
	}
	_, origErr := gitx.Run(top, nil, "remote", "get-url", "origin")
	hasOrigin = origErr == nil
	if len(args) == 1 {
		givenURL = repo.ResolvePartnerURL(workDir, args[0])
	}
	if !hasOrigin && givenURL == "" {
		return "", false, "", "", errors.New("no origin configured; pass a URL to shall sync <url>")
	}
	fetchTarget = "origin"
	if givenURL != "" {
		fetchTarget = givenURL
	}
	return branch, hasOrigin, givenURL, fetchTarget, nil
}

func loadPrevRemoteState(top, common, remoteRef string) (string, *repo.Repository) {
	out, err := gitx.Run(top, nil, "rev-parse", "--verify", remoteRef)
	if err != nil {
		return "", nil
	}
	prevCommit := strings.TrimSpace(out)
	if prevCommit == "" {
		return "", nil
	}
	opened, err := repo.OpenAtCommit(top, prevCommit, common)
	if err != nil {
		return prevCommit, nil
	}
	return prevCommit, opened
}

func (a *App) runSyncAttempt(sc *syncContext) (done bool, exitCode int, err error) {
	top, common := sc.tx.Repo.Root, sc.tx.Repo.GitCommonDir
	if err := fetchSyncOrigin(top, sc.givenURL); err != nil {
		return true, 2, err
	}
	oursCommit, err := gitx.HeadCommit(top)
	if err != nil {
		return true, 2, err
	}
	theirsCommit := ""
	if out, rerr := gitx.Run(top, nil, "rev-parse", "--verify", sc.remoteRef); rerr == nil {
		theirsCommit = strings.TrimSpace(out)
	}
	if sc.prevRemoteCommit != "" && theirsCommit != "" && !gitx.IsAncestor(top, sc.prevRemoteCommit, theirsCommit) {
		if _, rerr := gitx.RunProtected(top, nil, "update-ref", sc.remoteRef, sc.prevRemoteCommit); rerr != nil {
			return true, 2, fmt.Errorf("origin history was rewritten and restoring %s failed: %w", sc.remoteRef, rerr)
		}
		return true, 2, fmt.Errorf("origin history was rewritten (newest commit %s does not descend from %s)", Shorten(theirsCommit, 8), Shorten(sc.prevRemoteCommit, 8))
	}

	received, commitPtr, code, handled, err := a.handleSyncIncoming(sc, oursCommit, theirsCommit)
	if err != nil {
		return true, code, err
	}
	if handled {
		return true, code, nil
	}
	sc.received += received
	if commitPtr != nil {
		sc.commit = commitPtr
	}

	newHead, err := gitx.HeadCommit(top)
	if err != nil {
		return true, 2, err
	}
	sent := countSyncSentCommits(top, theirsCommit, newHead)
	if sent > 0 {
		retry, pushErr := pushSyncedBranch(sc, common, theirsCommit, newHead)
		if retry {
			sc.prevRemoteCommit = theirsCommit
			return false, 0, pushErr
		}
		if pushErr != nil {
			return true, 2, pushErr
		}
	}
	if err := saveSyncOriginURL(top, sc.givenURL, sc.hasOrigin); err != nil {
		return true, 2, err
	}
	return true, 0, a.outputSyncSuccess(top, sc.p.Bools["json"], sc.commit, sc.received, sent, sc.notices())
}

func (a *App) handleSyncIncoming(sc *syncContext, oursCommit, theirsCommit string) (int, *string, int, bool, error) {
	p := sc.p
	hasDecisionFlags := p.decides()
	if theirsCommit == "" || theirsCommit == oursCommit {
		if hasDecisionFlags {
			return 0, nil, 2, false, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
		}
		return 0, nil, 0, false, nil
	}
	received := 0
	if cntOut, err := gitx.Run(sc.tx.Repo.Root, nil, "rev-list", "--count", oursCommit+".."+theirsCommit); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(cntOut)); perr == nil {
			received = n
		}
	}
	commitPtr, code, handled, err := a.mergeSyncIncoming(sc, oursCommit, theirsCommit, hasDecisionFlags)
	return received, commitPtr, code, handled, err
}

func saveSyncOriginURL(top, givenURL string, hasOrigin bool) error {
	if givenURL == "" {
		return nil
	}
	if hasOrigin {
		if _, err := gitx.Run(top, nil, "remote", "set-url", "origin", givenURL); err != nil {
			return fmt.Errorf("update origin url: %w", err)
		}
		return nil
	}
	if _, err := gitx.Run(top, nil, "remote", "add", "origin", givenURL); err != nil {
		return fmt.Errorf("add origin remote: %w", err)
	}
	return nil
}

func fetchSyncOrigin(top, givenURL string) error {
	if givenURL != "" {
		if _, err := gitx.Run(top, nil, "fetch", givenURL, "+refs/heads/*:refs/remotes/origin/*"); err != nil {
			return fmt.Errorf("fetch %s: %w", givenURL, err)
		}
		return nil
	}
	if _, err := gitx.Run(top, nil, "fetch", "origin"); err != nil {
		return fmt.Errorf("fetch origin: %w", err)
	}
	return nil
}

func originMovedNamedConflict(r *repo.Repository, prevRemote *repo.Repository, plan *repo.MergePlan, p *ParsedArgs) bool {
	if prevRemote == nil {
		return false
	}
	if namedIDs, err := parseConflictIDs(r, p); err == nil {
		for id := range namedIDs {
			prevHead, newHead := "", ""
			if pr := prevRemote.Reqs[id]; pr != nil {
				prevHead = pr.HeadID
			}
			if nr := plan.TheirsRepo.Reqs[id]; nr != nil {
				newHead = nr.HeadID
			}
			if prevHead != newHead {
				return true
			}
		}
	}
	if namedTerms, err := parseTermConflictChoices(p); err == nil {
		for h := range namedTerms {
			if !sameLoadedTerm(prevRemote.Terms[h], plan.TheirsRepo.Terms[h]) {
				return true
			}
		}
	}
	return false
}

func (a *App) mergeSyncIncoming(sc *syncContext, oursCommit, theirsCommit string, hasDecisionFlags bool) (*string, int, bool, error) {
	tx, p, prevRemoteRepo, jsonMode := sc.tx, sc.p, sc.prevRemoteRepo, sc.p.Bools["json"]
	top := tx.Repo.Root
	common := tx.Repo.GitCommonDir

	plan, err := repo.PlanMerge(top, common, oursCommit, theirsCommit)
	if err != nil {
		return nil, 2, false, err
	}
	if plan.UpToDate {
		if hasDecisionFlags {
			return nil, 2, false, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
		}
		return nil, 0, false, nil
	}

	if hasDecisionFlags && plan.HasConflicts() && originMovedNamedConflict(tx.Repo, prevRemoteRepo, plan, p) {
		return nil, 1, true, a.outputSyncConflicts(jsonMode, plan, sc.notices(), nil)
	}

	if plan.HasConflicts() {
		// The origin changed again what had been decided. Do not ask in the middle of sending.
		if sc.decided {
			return nil, 1, true, a.outputSyncConflicts(jsonMode, plan, sc.notices(), nil)
		}
		return a.executeConflictingSyncMerge(sc, plan, oursCommit)
	}

	if hasDecisionFlags {
		return nil, 2, false, errors.New("--mine/--theirs/--mine-term/--theirs-term specified, but there are no conflicts")
	}
	msg := p.Flags["m"]
	if msg == "" {
		msg = "sync"
	} else {
		msg, err = core.NormalizeString(msg)
		if err != nil || msg == "" {
			return nil, 2, false, errors.New("-m message must not be empty")
		}
	}
	authorDate, derr := gitx.AuthorDate()
	if derr != nil {
		return nil, 2, false, derr
	}
	mergedCommit, after, mNotices, merr := repo.ExecuteMerge(top, common, plan, repo.MergeOptions{
		CommitMsg: msg,
		Author:    tx.Author,
		Agent:     tx.Agent,
		Now:       authorDate,
	})
	if merr != nil {
		return nil, 2, false, merr
	}
	var commitPtr *string
	if !plan.FastForward && mergedCommit != "" {
		commitPtr = &mergedCommit
	}
	sc.incoming = append(mNotices, computeIncomingAffected(tx.Repo, after)...)
	return commitPtr, 0, false, nil
}

func (a *App) executeConflictingSyncMerge(sc *syncContext, plan *repo.MergePlan, oursCommit string) (*string, int, bool, error) {
	tx, p, jsonMode := sc.tx, sc.p, sc.p.Bools["json"]
	top := tx.Repo.Root
	common := tx.Repo.GitCommonDir

	code, decisions, termDecisions, msg, tempFiles, derr := a.resolveConflicts(tx, plan, p, true)
	if derr != nil {
		if len(tempFiles) > 0 {
			return nil, 2, false, fmt.Errorf("%w (edited file kept at: %s)", derr, strings.Join(tempFiles, ", "))
		}
		return nil, 2, false, derr
	}
	if code == 1 || (code == 0 && decisions == nil && termDecisions == nil) {
		return nil, 1, true, a.outputSyncConflicts(jsonMode, plan, sc.notices(), tempFiles)
	}

	curHead, err := gitx.HeadCommit(top)
	if err != nil {
		return nil, 2, false, fmt.Errorf("read current HEAD after conflict dialog: %w", err)
	}
	if curHead != oursCommit {
		if len(tempFiles) > 0 {
			return nil, 2, false, fmt.Errorf("repository changed while waiting for input (edited file kept at: %s)", strings.Join(tempFiles, ", "))
		}
		return nil, 2, false, errors.New("repository changed while waiting for input; decisions discarded")
	}

	authorDate, derr := gitx.AuthorDate()
	if derr != nil {
		return nil, 2, false, derr
	}
	mergedCommit, after, mNotices, merr := repo.ExecuteMerge(top, common, plan, repo.MergeOptions{
		Decisions:     decisions,
		TermDecisions: termDecisions,
		CommitMsg:     msg,
		Author:        tx.Author,
		Agent:         tx.Agent,
		Now:           authorDate,
	})
	if merr != nil {
		if len(tempFiles) > 0 {
			return nil, 2, false, fmt.Errorf("%w (edited file kept at: %s)", merr, strings.Join(tempFiles, ", "))
		}
		return nil, 2, false, merr
	}
	for _, tf := range tempFiles {
		//nolint:errcheck // best-effort cleanup of resolved conflict temp file
		_ = os.Remove(tf)
	}
	sc.incoming = append(mNotices, computeIncomingAffected(tx.Repo, after)...)
	return &mergedCommit, 0, false, nil
}

func countSyncSentCommits(top, theirsCommit, newHead string) int {
	if theirsCommit == "" {
		if cntOut, err := gitx.Run(top, nil, "rev-list", "--count", newHead); err == nil {
			if n, perr := strconv.Atoi(strings.TrimSpace(cntOut)); perr == nil {
				return n
			}
		}
		return 0
	}
	if newHead != theirsCommit {
		if cntOut, err := gitx.Run(top, nil, "rev-list", "--count", theirsCommit+".."+newHead); err == nil {
			if n, perr := strconv.Atoi(strings.TrimSpace(cntOut)); perr == nil {
				return n
			}
		}
	}
	return 0
}

// pushSyncedBranch sends the branch. It asks to start over if the push failed and the origin no
// longer has theirsCommit, and returns the failed push in either case.
func pushSyncedBranch(sc *syncContext, common, theirsCommit, newHead string) (bool, error) {
	top := sc.tx.Repo.Root
	hRep, herr := repo.AnalyzeHistory(top, common, newHead, theirsCommit)
	if herr != nil {
		return false, herr
	}
	if len(hRep.Errors) > 0 {
		return false, ErrWithFindings(fmt.Sprintf("history is not sound: %s", hRep.Errors[0].Message), hRep.Errors)
	}
	if _, pushErr := gitx.Run(top, nil, "push", sc.fetchTarget, sc.branch+":"+sc.branch); pushErr != nil {
		failed := fmt.Errorf("push failed (merge kept locally; run shall sync again): %w", pushErr)
		moved, err := originMoved(sc, theirsCommit)
		if err != nil {
			return false, fmt.Errorf("%w (%w)", failed, err)
		}
		return moved, failed
	}
	if _, uerr := gitx.RunProtected(top, nil, "update-ref", sc.remoteRef, newHead); uerr != nil {
		return false, fmt.Errorf("update tracking ref %s: %w", sc.remoteRef, uerr)
	}
	return false, nil
}

// originMoved fetches and reports whether the branch at the origin is no longer at known. What Git
// says about a refused push depends on the moment at which another push got in its way, so only the
// branch itself tells. A concurrent push can hold the lock of the branch before it has moved it,
// therefore an unmoved branch is looked at again.
func originMoved(sc *syncContext, known string) (bool, error) {
	for _, wait := range []time.Duration{0, 100 * time.Millisecond, 300 * time.Millisecond} {
		time.Sleep(wait)
		if err := fetchSyncOrigin(sc.tx.Repo.Root, sc.givenURL); err != nil {
			return false, err
		}
		out, err := gitx.Run(sc.tx.Repo.Root, nil, "rev-parse", "--verify", sc.remoteRef)
		if err == nil && strings.TrimSpace(out) != known {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) outputSyncSuccess(top string, jsonMode bool, commitPtr *string, received, sent int, allNotices []repo.Finding) error {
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
		return WriteJSON(a.Stdout, out)
	}
	outf(a.Stdout, "Synced: %d received, %d sent.\n", received, sent)
	PrintFindingsText(a.Stdout, nil, allNotices)
	PrintSyncNeededText(a.Stdout, sn)
	return nil
}

func (a *App) outputSyncConflicts(jsonMode bool, plan *repo.MergePlan, notices []repo.Finding, tempFiles []string) error {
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
		return WriteJSON(a.Stdout, out)
	}
	total := len(plan.Conflicts) + len(plan.TermConflicts)
	outf(a.Stdout, "%d conflict(s) found:\n", total)
	var ids []string
	for _, c := range plan.Conflicts {
		ids = append(ids, core.FormatShortReqID(c.ID, 8))
		outf(a.Stdout, "\nConflict on %s:\n", core.FormatShortReqID(c.ID, 8))
		printConflictDiff(a.Stdout, plan.MergedConfig, c)
	}
	for _, tc := range plan.TermConflicts {
		outf(a.Stdout, "\nTerm conflict on %q:\n", tc.Mine.Term.Term)
		printTermConflictDiff(a.Stdout, tc)
	}
	var hints []string
	if len(ids) > 0 {
		hints = append(hints, fmt.Sprintf("--mine %s (or --theirs)", strings.Join(ids, ",")))
	}
	for _, tc := range plan.TermConflicts {
		hints = append(hints, fmt.Sprintf("--mine-term %q (or --theirs-term)", tc.Mine.Term.Term))
	}
	outf(a.Stdout, "\nResolve with: shall sync %s -m \"...\"\n", strings.Join(hints, " "))
	if len(tempFiles) > 0 {
		outf(a.Stdout, "Temporary editor file(s) kept: %s\n", strings.Join(tempFiles, ", "))
	}
	PrintFindingsText(a.Stdout, nil, notices)
	return nil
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
		outf(w, "  term:         mine=%q  theirs=%q\n", m.Term, t.Term)
	}
	if m.Status != t.Status {
		outf(w, "  status:       mine=%s  theirs=%s\n", m.Status, t.Status)
	}
	if m.Description != t.Description {
		outf(w, "  description:\n    mine:   %s\n    theirs: %s\n", m.Description, t.Description)
	}
	if m.Abbreviation != t.Abbreviation {
		outf(w, "  abbreviation: mine=%q  theirs=%q\n", m.Abbreviation, t.Abbreviation)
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
			"id":     core.FormatReqID(c.ID),
			"mine":   mineMap,
			"theirs": theirsMap,
		})
	}
	return out
}

func printConflictDiff(w interface{ Write([]byte) (int, error) }, cfg *core.Config, c repo.Conflict) {
	m, t := c.Mine.Req, c.Theirs.Req
	if m.Content.Text != t.Content.Text {
		outf(w, "  text:\n    mine:   %s\n    theirs: %s\n", m.Content.Text, t.Content.Text)
	}
	if m.Content.Formal != t.Content.Formal {
		outf(w, "  formal:\n    mine:   %s\n    theirs: %s\n", m.Content.Formal, t.Content.Formal)
	}
	if m.Content.FormalLanguage != t.Content.FormalLanguage {
		outf(w, "  formal-language: mine=%s  theirs=%s\n", m.Content.FormalLanguage, t.Content.FormalLanguage)
	}
	if m.Status != t.Status {
		outf(w, "  status:   mine=%s  theirs=%s\n", m.Status, t.Status)
	}
	if !core.EqualStringSlice(m.Group, t.Group) {
		outf(w, "  group:    mine=%s  theirs=%s\n", core.FormatGroupPath(m.Group), core.FormatGroupPath(t.Group))
	}
	if !core.EqualStringSlice(m.Labels, t.Labels) {
		outf(w, "  labels:   mine=%s  theirs=%s\n", strings.Join(m.Labels, ","), strings.Join(t.Labels, ","))
	}
	if m.Rationale != t.Rationale {
		outf(w, "  rationale:\n    mine:   %s\n    theirs: %s\n", m.Rationale, t.Rationale)
	}
	if !reflect.DeepEqual(m.Links, t.Links) {
		outf(w, "  links:\n    mine:   %s\n    theirs: %s\n", strings.ReplaceAll(formatLinksForEditor(m.Links), "\n", "; "), strings.ReplaceAll(formatLinksForEditor(t.Links), "\n", "; "))
	}
	if !reflect.DeepEqual(m.Attachments, t.Attachments) {
		outf(w, "  attachment:\n    mine:   %s\n    theirs: %s\n", strings.ReplaceAll(formatAttsForEditor(m.Attachments), "\n", "; "), strings.ReplaceAll(formatAttsForEditor(t.Attachments), "\n", "; "))
	}
	if !reflect.DeepEqual(m.Content.Attachments, t.Content.Attachments) {
		outf(w, "  content.attachment:\n    mine:   %s\n    theirs: %s\n", strings.ReplaceAll(formatAttsForEditor(m.Content.Attachments), "\n", "; "), strings.ReplaceAll(formatAttsForEditor(t.Content.Attachments), "\n", "; "))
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
			outf(w, "  %s: mine=%s  theirs=%s\n", k, mv, tv)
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
	hasReqFieldOverrides := p.HasFlag("text") || p.HasFlag("formal") || p.HasFlag("formal-language") ||
		p.HasFlag("status") || p.HasFlag("group") || p.HasFlag("labels") || p.HasFlag("rationale") ||
		len(p.CustomFlags) > 0
	hasTermFieldOverrides := p.HasFlag("description") || p.HasFlag("abbreviation")
	hasReqDecisionFlags := p.HasFlag("mine") || p.HasFlag("theirs")
	hasTermDecisionFlags := len(p.MultiFlags["mine-term"]) > 0 || len(p.MultiFlags["theirs-term"]) > 0

	if hasReqDecisionFlags || hasTermDecisionFlags {
		return resolveConflictsByFlags(plan, p, hasReqFieldOverrides, hasTermFieldOverrides)
	}
	if hasReqFieldOverrides || hasTermFieldOverrides {
		return 2, nil, nil, "", nil, errors.New("field options on sync/merge require --mine/--theirs or --mine-term/--theirs-term")
	}

	isTTY := IsTerminal(a.Stdin) && IsTerminal(a.Stdout)
	if !allowInteractive || p.Bools["json"] || os.Getenv("SHALL_AGENT") != "" || !isTTY {
		return 1, nil, nil, "", nil, nil
	}
	return a.resolveConflictsInteractive(tx, plan, p)
}

func resolveConflictsByFlags(plan *repo.MergePlan, p *ParsedArgs, hasReqOverrides, hasTermOverrides bool) (int, map[string]repo.ConflictDecision, map[string]repo.TermConflictDecision, string, []string, error) {
	if !p.HasFlag("m") {
		return 2, nil, nil, "", nil, errors.New("--mine/--theirs/--mine-term/--theirs-term require -m")
	}
	msg, err := core.NormalizeString(p.Flags["m"])
	if err != nil || msg == "" {
		return 2, nil, nil, "", nil, errors.New("-m message must not be empty")
	}
	choices, termChoices, err := validateConflictFlagChoices(plan, p)
	if err != nil {
		return 2, nil, nil, "", nil, err
	}
	if len(choices) != len(plan.Conflicts) || len(termChoices) != len(plan.TermConflicts) {
		return 1, nil, nil, "", nil, nil
	}
	if hasReqOverrides && (len(plan.Conflicts) != 1 || len(plan.TermConflicts) != 0) {
		return 2, nil, nil, "", nil, errors.New("requirement field options can only be used when a single requirement is the only conflict")
	}
	if hasTermOverrides && (len(plan.TermConflicts) != 1 || len(plan.Conflicts) != 0) {
		return 2, nil, nil, "", nil, errors.New("--description and --abbreviation can only be used when a single term is the only conflict")
	}

	decisions, err := buildReqFlagDecisions(plan, p, choices, hasReqOverrides, msg)
	if err != nil {
		return 2, nil, nil, "", nil, err
	}
	termDecisions, err := buildTermFlagDecisions(plan, p, termChoices, hasTermOverrides, msg)
	if err != nil {
		return 2, nil, nil, "", nil, err
	}
	return 0, decisions, termDecisions, msg, nil, nil
}

func validateConflictFlagChoices(plan *repo.MergePlan, p *ParsedArgs) (map[string]string, map[string]string, error) {
	conflictByID := make(map[string]bool, len(plan.Conflicts))
	for _, c := range plan.Conflicts {
		conflictByID[c.ID] = true
	}
	termConflictByHash := make(map[string]bool, len(plan.TermConflicts))
	for _, tc := range plan.TermConflicts {
		termConflictByHash[tc.Hash] = true
	}
	choices, err := parseConflictIDs(plan.OursRepo, p)
	if err != nil {
		return nil, nil, err
	}
	for id := range choices {
		if !conflictByID[id] {
			return nil, nil, fmt.Errorf("requirement %s is not in conflict", id)
		}
	}
	termChoices, err := parseTermConflictChoices(p)
	if err != nil {
		return nil, nil, err
	}
	for h := range termChoices {
		if !termConflictByHash[h] {
			return nil, nil, errors.New("named term is not in conflict")
		}
	}
	return choices, termChoices, nil
}

func buildReqFlagDecisions(plan *repo.MergePlan, p *ParsedArgs, choices map[string]string, hasOverrides bool, msg string) (map[string]repo.ConflictDecision, error) {
	decisions := make(map[string]repo.ConflictDecision, len(plan.Conflicts))
	for _, c := range plan.Conflicts {
		chosen := c.Theirs.Req.Clone()
		if choices[c.ID] == "mine" {
			chosen = c.Mine.Req.Clone()
		}
		if hasOverrides {
			if _, _, err := applyFieldModifications(plan.MergedConfig, chosen, p); err != nil {
				return nil, err
			}
		}
		decisions[c.ID] = repo.ConflictDecision{ID: c.ID, Req: chosen, Message: msg}
	}
	return decisions, nil
}

func buildTermFlagDecisions(plan *repo.MergePlan, p *ParsedArgs, termChoices map[string]string, hasOverrides bool, msg string) (map[string]repo.TermConflictDecision, error) {
	termDecisions := make(map[string]repo.TermConflictDecision, len(plan.TermConflicts))
	for _, tc := range plan.TermConflicts {
		chosen := tc.Theirs.Term.Clone()
		if termChoices[tc.Hash] == "mine" {
			chosen = tc.Mine.Term.Clone()
		}
		if hasOverrides {
			if err := applyTermFlagOverrides(chosen, p); err != nil {
				return nil, err
			}
		}
		termDecisions[tc.Hash] = repo.TermConflictDecision{Hash: tc.Hash, Term: chosen, Message: msg}
	}
	return termDecisions, nil
}

func applyTermFlagOverrides(chosen *core.Term, p *ParsedArgs) error {
	if p.HasFlag("description") {
		d, err := core.NormalizeString(p.Flags["description"])
		if err != nil {
			return err
		}
		if err := core.ValidateTermDescription(d); err != nil {
			return err
		}
		chosen.Description = d
	}
	if p.HasFlag("abbreviation") {
		ab, err := core.NormalizeString(p.Flags["abbreviation"])
		if err != nil {
			return err
		}
		if ab != "" {
			if err := core.ValidateTermName(ab, 32, "abbreviation"); err != nil {
				return err
			}
		}
		chosen.Abbreviation = ab
	}
	return nil
}

func reacquireLock(tx *repo.WriteTx) error {
	lock, err := repo.AcquireLock(tx.Repo.GitCommonDir)
	if err != nil {
		return fmt.Errorf("re-acquire repository lock: %w", err)
	}
	tx.Lock = lock
	return nil
}

type dialogReader struct {
	r     *bufio.Reader
	sigCh chan os.Signal
}

func (d *dialogReader) readLine() (string, bool) {
	select {
	case <-d.sigCh:
		return "", false
	default:
	}
	type readRes struct {
		line string
		err  error
	}
	ch := make(chan readRes, 1)
	go func() {
		line, err := d.r.ReadString('\n')
		ch <- readRes{line: line, err: err}
	}()
	select {
	case <-d.sigCh:
		return "", false
	case res := <-ch:
		if res.err != nil {
			return "", false
		}
		return res.line, true
	}
}

func (d *dialogReader) drainSignals() {
	for {
		select {
		case <-d.sigCh:
		default:
			return
		}
	}
}

// Ref: vhjjwpstkptkqsxm:99fc7b58ddb96cfb5757911cab4b4b29998be561093f2dccd6130900e9211f3d, gnpkkmvmysvpyynj:11c0dbd045c6f965c8a74b3cc32b3274df96ab9b79c38180d370609714d04c33
func promptConflictChoice(reader *dialogReader, out io.Writer, onEdit func() (bool, error)) (choice string, quit bool, err error) {
	for {
		if _, err := fmt.Fprint(out, "Choose [m]ine, [t]heirs, [e]dit, or [q]uit: "); err != nil {
			return "", false, err
		}
		line, ok := reader.readLine()
		if !ok {
			return "", true, nil
		}
		switch strings.TrimSpace(strings.ToLower(line)) {
		case "m":
			return "mine", false, nil
		case "t":
			return "theirs", false, nil
		case "q":
			return "", true, nil
		case "e":
			ok, eerr := onEdit()
			reader.drainSignals()
			if eerr != nil {
				outf(out, "Editor error: %v\n", eerr)
				continue
			}
			if ok {
				return "edit", false, nil
			}
		default:
			outln(out, "Please enter m, t, e, or q.")
		}
	}
}

// Ref: zzqzppzpmpjpzvxp:0d24f55d98b4d95a8b7743477a5eaf71418586de14630062f0afa29bd422a380, gnpkkmvmysvpyynj:11c0dbd045c6f965c8a74b3cc32b3274df96ab9b79c38180d370609714d04c33
func promptDecisionReason(reader *dialogReader, out io.Writer, flagMsg string) (msg string, quit bool, err error) {
	if flagMsg != "" {
		norm, nerr := core.NormalizeString(flagMsg)
		if nerr != nil || norm == "" {
			return "", false, errors.New("-m message must not be empty")
		}
		return norm, false, nil
	}
	for {
		if _, err := fmt.Fprint(out, "Reason for decision: "); err != nil {
			return "", false, err
		}
		line, ok := reader.readLine()
		if !ok {
			return "", true, nil
		}
		norm, nerr := core.NormalizeString(line)
		if nerr != nil || norm == "" {
			outln(out, "Reason must not be empty.")
			continue
		}
		return norm, false, nil
	}
}

// Ref: ykxyszswwxvjzwnr:613b3eb4c79e770e24b6eeb1c037ac12c76f0f9ad2c9489736616d23cdc0aad4
func (a *App) resolveConflictsInteractive(tx *repo.WriteTx, plan *repo.MergePlan, p *ParsedArgs) (int, map[string]repo.ConflictDecision, map[string]repo.TermConflictDecision, string, []string, error) {
	tx.Lock.Release()
	tx.Lock = nil

	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, os.Interrupt)
	defer signal.Stop(sigCh)
	reader := &dialogReader{r: bufio.NewReader(a.Stdin), sigCh: sigCh}
	decisions := map[string]repo.ConflictDecision{}
	termDecisions := map[string]repo.TermConflictDecision{}
	var decisionMsgs []string
	var tempFiles []string

	abort := func(code int, err error) (int, map[string]repo.ConflictDecision, map[string]repo.TermConflictDecision, string, []string, error) {
		if lerr := reacquireLock(tx); lerr != nil {
			if err != nil {
				return 2, nil, nil, "", tempFiles, fmt.Errorf("%w (%w)", err, lerr)
			}
			return 2, nil, nil, "", tempFiles, lerr
		}
		return code, nil, nil, "", tempFiles, err
	}

	for _, c := range plan.Conflicts {
		dec, quit, err := a.promptSingleReqConflict(reader, tx.Repo.Root, plan.MergedConfig, c, p.Flags["m"], &tempFiles)
		if err != nil {
			return abort(2, err)
		}
		if quit {
			return abort(0, nil)
		}
		decisions[c.ID] = dec
		decisionMsgs = append(decisionMsgs, dec.Message)
	}

	for _, tc := range plan.TermConflicts {
		dec, quit, err := a.promptSingleTermConflict(reader, tx.Repo.Root, tc, p.Flags["m"], &tempFiles)
		if err != nil {
			return abort(2, err)
		}
		if quit {
			return abort(0, nil)
		}
		termDecisions[tc.Hash] = dec
		decisionMsgs = append(decisionMsgs, dec.Message)
	}

	if err := reacquireLock(tx); err != nil {
		return 2, nil, nil, "", tempFiles, err
	}
	commitMsg := p.Flags["m"]
	if commitMsg == "" {
		commitMsg = strings.Join(decisionMsgs, "; ")
	}
	return 0, decisions, termDecisions, commitMsg, tempFiles, nil
}

func (a *App) promptSingleReqConflict(reader *dialogReader, root string, cfg *core.Config, c repo.Conflict, flagMsg string, tempFiles *[]string) (repo.ConflictDecision, bool, error) {
	outf(a.Stdout, "\nConflict on %s:\n", core.FormatShortReqID(c.ID, 8))
	printConflictDiff(a.Stdout, cfg, c)

	var chosen *core.Requirement
	conflictTempPath := ""
	choice, quit, err := promptConflictChoice(reader, a.Stdout, func() (bool, error) {
		tf, res, eerr := editConflictInEditor(root, cfg, c, conflictTempPath)
		if tf != "" && conflictTempPath == "" {
			conflictTempPath = tf
			*tempFiles = append(*tempFiles, tf)
		}
		if eerr != nil {
			return false, eerr
		}
		chosen = res
		return true, nil
	})
	if err != nil || quit {
		return repo.ConflictDecision{}, quit, err
	}
	switch choice {
	case "mine":
		chosen = c.Mine.Req.Clone()
	case "theirs":
		chosen = c.Theirs.Req.Clone()
	}
	msg, quit, err := promptDecisionReason(reader, a.Stdout, flagMsg)
	if err != nil || quit {
		return repo.ConflictDecision{}, quit, err
	}
	return repo.ConflictDecision{ID: c.ID, Req: chosen, Message: msg}, false, nil
}

func (a *App) promptSingleTermConflict(reader *dialogReader, root string, tc repo.TermConflict, flagMsg string, tempFiles *[]string) (repo.TermConflictDecision, bool, error) {
	outf(a.Stdout, "\nTerm conflict on %q:\n", tc.Mine.Term.Term)
	printTermConflictDiff(a.Stdout, tc)

	var chosen *core.Term
	conflictTempPath := ""
	choice, quit, err := promptConflictChoice(reader, a.Stdout, func() (bool, error) {
		tf, res, eerr := editTermConflictInEditor(root, tc, conflictTempPath)
		if tf != "" && conflictTempPath == "" {
			conflictTempPath = tf
			*tempFiles = append(*tempFiles, tf)
		}
		if eerr != nil {
			return false, eerr
		}
		chosen = res
		return true, nil
	})
	if err != nil || quit {
		return repo.TermConflictDecision{}, quit, err
	}
	switch choice {
	case "mine":
		chosen = tc.Mine.Term.Clone()
	case "theirs":
		chosen = tc.Theirs.Term.Clone()
	}
	msg, quit, err := promptDecisionReason(reader, a.Stdout, flagMsg)
	if err != nil || quit {
		return repo.TermConflictDecision{}, quit, err
	}
	return repo.TermConflictDecision{Hash: tc.Hash, Term: chosen, Message: msg}, false, nil
}

func writeConflictFieldBlock(b *strings.Builder, name, mv, tv string) {
	if mv == tv {
		return
	}
	fmt.Fprintf(b, "# field: %s\n<<<<<<< mine\n%s\n=======\n%s\n>>>>>>> theirs\n\n", name, mv, tv)
}

func runEditorOnConflictFile(repoRoot, pattern, initialContent, existingPath string) (string, string, error) {
	tfPath := existingPath
	if tfPath == "" {
		tf, err := os.CreateTemp("", pattern)
		if err != nil {
			return "", "", fmt.Errorf("create conflict temp file: %w", err)
		}
		tfPath = tf.Name()
		if _, err := tf.WriteString(initialContent); err != nil {
			//nolint:errcheck // best-effort close after write error
			_ = tf.Close()
			return tfPath, "", fmt.Errorf("write conflict temp file: %w", err)
		}
		if err := tf.Close(); err != nil {
			return tfPath, "", fmt.Errorf("close conflict temp file: %w", err)
		}
	}

	editor := gitx.Editor(repoRoot)
	cmd := editorCommand(context.Background(), editor, tfPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return tfPath, "", fmt.Errorf("editor failed: %w", err)
	}
	edited, err := os.ReadFile(tfPath)
	if err != nil {
		return tfPath, "", fmt.Errorf("read edited conflict file: %w", err)
	}
	text := string(edited)
	if strings.Contains(text, "<<<<<<<") || strings.Contains(text, "=======") || strings.Contains(text, ">>>>>>>") {
		return tfPath, "", errors.New("conflict markers still present in edited file")
	}
	return tfPath, text, nil
}

func parseEditedFieldBlocks(text string, apply func(field string, lines []string, normVal string) error) error {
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
		return apply(curField, lines, val)
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "# field: ") {
			if err := flush(); err != nil {
				return err
			}
			curField = strings.TrimSpace(strings.TrimPrefix(line, "# field: "))
			curLines = nil
		} else if curField != "" {
			curLines = append(curLines, line)
		}
	}
	return flush()
}

func editTermConflictInEditor(repoRoot string, tc repo.TermConflict, existingPath string) (string, *core.Term, error) {
	m, t := tc.Mine.Term, tc.Theirs.Term
	var initial string
	if existingPath == "" {
		var b strings.Builder
		writeConflictFieldBlock(&b, "term", m.Term, t.Term)
		writeConflictFieldBlock(&b, "status", m.Status, t.Status)
		writeConflictFieldBlock(&b, "description", m.Description, t.Description)
		writeConflictFieldBlock(&b, "abbreviation", m.Abbreviation, t.Abbreviation)
		initial = b.String()
	}

	tfPath, text, err := runEditorOnConflictFile(repoRoot, "shall-term-conflict-*.txt", initial, existingPath)
	if err != nil {
		return tfPath, nil, err
	}

	res := m.Clone()
	err = parseEditedFieldBlocks(text, func(field string, _ []string, val string) error {
		return applyEditedTermField(res, tc.Hash, field, val)
	})
	if err != nil {
		return tfPath, nil, err
	}
	return tfPath, res, nil
}

func applyEditedTermField(res *core.Term, hash, field, val string) error {
	switch field {
	case "term":
		if err := core.ValidateTermName(val, 128, "term"); err != nil {
			return err
		}
		if core.TermHash(val) != hash {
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

func buildReqConflictEditorText(cfg *core.Config, m, t *core.Requirement) string {
	var b strings.Builder
	writeConflictFieldBlock(&b, "text", m.Content.Text, t.Content.Text)
	writeConflictFieldBlock(&b, "formal", m.Content.Formal, t.Content.Formal)
	writeConflictFieldBlock(&b, "formal-language", m.Content.FormalLanguage, t.Content.FormalLanguage)
	writeConflictFieldBlock(&b, "status", m.Status, t.Status)
	writeConflictFieldBlock(&b, "group", core.FormatGroupPath(m.Group), core.FormatGroupPath(t.Group))
	writeConflictFieldBlock(&b, "labels", strings.Join(m.Labels, ","), strings.Join(t.Labels, ","))
	writeConflictFieldBlock(&b, "rationale", m.Rationale, t.Rationale)

	// Differing links, illustrations, binding attachments (yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a)
	if !reflect.DeepEqual(m.Links, t.Links) {
		writeConflictFieldBlock(&b, "links", formatLinksForEditor(m.Links), formatLinksForEditor(t.Links))
	}
	if !reflect.DeepEqual(m.Attachments, t.Attachments) {
		writeConflictFieldBlock(&b, "attachment", formatAttsForEditor(m.Attachments), formatAttsForEditor(t.Attachments))
	}
	if !reflect.DeepEqual(m.Content.Attachments, t.Content.Attachments) {
		writeConflictFieldBlock(&b, "content.attachment", formatAttsForEditor(m.Content.Attachments), formatAttsForEditor(t.Content.Attachments))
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
	sortedCustom := make([]string, 0, len(customKeys))
	for k := range customKeys {
		sortedCustom = append(sortedCustom, k)
	}
	sort.Strings(sortedCustom)
	for _, k := range sortedCustom {
		writeConflictFieldBlock(&b, k, formatCustomValForEditor(cfg, m, k), formatCustomValForEditor(cfg, t, k))
	}
	return b.String()
}

type conflictAllowedPools struct {
	links   map[string]core.Link
	illus   map[string]core.Attachment
	binding map[string]core.Attachment
}

func buildConflictAllowedPools(m, t *core.Requirement) conflictAllowedPools {
	pools := conflictAllowedPools{
		links:   map[string]core.Link{},
		illus:   map[string]core.Attachment{},
		binding: map[string]core.Attachment{},
	}
	for _, l := range append(append([]core.Link(nil), m.Links...), t.Links...) {
		pools.links[l.String()] = l
		pools.links[core.FormatLinkText(l.Type, l.Target)] = l
	}
	for _, att := range append(append([]core.Attachment(nil), m.Attachments...), t.Attachments...) {
		pools.illus[formatAttLine(att)] = att
	}
	for _, att := range append(append([]core.Attachment(nil), m.Content.Attachments...), t.Content.Attachments...) {
		pools.binding[formatAttLine(att)] = att
	}
	return pools
}

// editConflictInEditor opens the Git editor on a temp file outside the repo with conflict markers.
// Reuses existingPath when retrying so edited text is never lost (xyzqssxgqkzpgxkv:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33).
// Ref: kwgjvkjnmnrkmpmp:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177, yygxhhjspvtkprqv:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a, xyzqssxgqkzpgxkv:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33, hrnynjkqznqnrwgv:e4a2b07fd66875c53c0cc1882d94e0162740dd8fbfb8b4d8690da9c32b679375, vzgxnwjvjtzhwtzz:7dee2ab5026d99250fb7c1bc7d11b68ae0e841efa706b43e47ccc0c8074d0080
func editConflictInEditor(repoRoot string, cfg *core.Config, c repo.Conflict, existingPath string) (string, *core.Requirement, error) {
	m, t := c.Mine.Req, c.Theirs.Req
	var initial string
	if existingPath == "" {
		initial = buildReqConflictEditorText(cfg, m, t)
	}

	tfPath, text, err := runEditorOnConflictFile(repoRoot, "shall-conflict-*.txt", initial, existingPath)
	if err != nil {
		return tfPath, nil, err
	}

	pools := buildConflictAllowedPools(m, t)
	res := m.Clone()
	err = parseEditedFieldBlocks(text, func(field string, lines []string, val string) error {
		return applyEditedReqField(res, cfg, pools, field, lines, val)
	})
	if err != nil {
		return tfPath, nil, err
	}
	if (res.Content.Formal == "") != (res.Content.FormalLanguage == "") {
		return tfPath, nil, errors.New("formal and formal-language must only occur together")
	}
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

func applyEditedReqField(res *core.Requirement, cfg *core.Config, pools conflictAllowedPools, field string, lines []string, val string) error {
	switch field {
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
		ls, err := parseEditedLabels(cfg, val)
		if err != nil {
			return err
		}
		res.Labels = ls
	case "rationale":
		res.Rationale = val
	case "links":
		kept, err := parseEditedLinks(lines, pools.links)
		if err != nil {
			return err
		}
		res.Links = kept
	case "attachment":
		kept, err := parseEditedAttachments(lines, pools.illus, "attachment")
		if err != nil {
			return err
		}
		res.Attachments = kept
	case "content.attachment":
		kept, err := parseEditedAttachments(lines, pools.binding, "binding attachment")
		if err != nil {
			return err
		}
		res.Content.Attachments = kept
	default:
		return applyEditedCustomField(res, cfg, field, val)
	}
	return nil
}

func parseEditedLabels(cfg *core.Config, val string) ([]string, error) {
	if val == "" {
		return nil, nil
	}
	var ls []string
	seen := map[string]bool{}
	for _, x := range strings.Split(val, ",") {
		l := strings.TrimSpace(x)
		if cfg != nil && !cfg.HasLabel(l) {
			return nil, fmt.Errorf("label %q is not declared", l)
		}
		if !seen[l] {
			seen[l] = true
			ls = append(ls, l)
		}
	}
	sort.Strings(ls)
	return ls, nil
}

func parseEditedLinks(lines []string, allowed map[string]core.Link) ([]core.Link, error) {
	var kept []core.Link
	seen := map[core.Link]bool{}
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		lk, ok := allowed[ln]
		if !ok {
			return nil, fmt.Errorf("link %q was not on either side; links can only be kept or removed", ln)
		}
		if !seen[lk] {
			seen[lk] = true
			kept = append(kept, lk)
		}
	}
	core.SortLinks(kept)
	return kept, nil
}

func parseEditedAttachments(lines []string, allowed map[string]core.Attachment, kind string) ([]core.Attachment, error) {
	var kept []core.Attachment
	seen := map[string]bool{}
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		att, ok := allowed[ln]
		if !ok {
			return nil, fmt.Errorf("%s %q was not on either side; attachments can only be kept or removed", kind, ln)
		}
		if seen[att.Name] {
			return nil, fmt.Errorf("duplicate attachment name %q", att.Name)
		}
		seen[att.Name] = true
		kept = append(kept, att)
	}
	core.SortAttachments(kept)
	return kept, nil
}

func applyEditedCustomField(res *core.Requirement, cfg *core.Config, field, val string) error {
	if !core.IsValidCustomFieldName(field) || cfg == nil {
		return nil
	}
	decl, ok := cfg.Fields[field]
	if !ok {
		return fmt.Errorf("custom field %q is not declared", field)
	}
	parsed, err := parseCustomFieldValue(decl.Type, val)
	if err != nil {
		return fmt.Errorf("custom field %s: %w", field, err)
	}
	if decl.Content {
		if res.Content.Custom == nil {
			res.Content.Custom = map[string]any{}
		}
		res.Content.Custom[field] = parsed
	} else {
		if res.Custom == nil {
			res.Custom = map[string]any{}
		}
		res.Custom[field] = parsed
	}
	return nil
}

func formatLinksForEditor(links []core.Link) string {
	lines := make([]string, len(links))
	for i, l := range links {
		lines[i] = core.FormatLinkText(l.Type, l.Target)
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
