package cli

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/repo"
)

// Static prime text (< 5000 characters).
// Ref: xyjwpwgmshkvmgrt:9848d94df91f26a08dc46cc12a43af09dd039e76edc67096a011a5eec1d819dd, hsypzxpmqjzgqjkv:82f52ad3c2d1d2b2eabe3009d78c3d32e45b1f7000967d402d98803b316ca5e2, grkmnnqnjwrnmmpy:5e68c61da066fca5d6eb06529fc0e55a08b00d4d4441c0bde44cf75728d3ea37, ktzgsqqwmgqgjrqr:ac21cc5505e91dde7d4d645f4860ed21381571f60ea7ae1ac6ee838913f1d064, mwvjzxgmmtygxsnk:24babd6b5804deb21f922c460ca1daefe9eb9a3c82cbd31f50005daf0da550b1, pypvwmnsnxjnmjsz:ef25f8700ae95ffda5a11628830c092fe0bde29e7800c87ae8e911e0fd908483, pzqgyxygvmzvtrvx:b9e1f6eaec977f989ed44b1aea511169310c1abeea2e756fda0522180e46dbdf, zmnjrsmkmqhvsjnj:a2b66176a514baf83d474ac016f05602e713e6ed9d6c79e8322b6d5a131965fc, mpjhwypntjkwxpxw:13e34a0c7d79bd9bdac8827c6fac674b8ed30dec07bc9b467850271282aa6f30
const primeStaticText = `# shall: requirements of this project

Requirements define what must hold and why. Use shall to read and change them.

RULES
- NEVER read, edit, or delete files in the Shall repository directly. NEVER run git on it.
- ALWAYS pass --json to commands. Text output is for people and may change. Exceptions:
  shall prime, --help, --version, and writing attachments to files with --attachment.
- NEVER invent or guess an ID; always take IDs and anchors from shall output.
- Every change to a requirement requires -m with the reason for the change.
- The Shall repository is the only source for what has to hold: a new rule, or an answer
  to an open question, becomes a requirement. Code, tests, and documents only refer to
  requirements by their anchor (<id>:<version>) and never state rules of their own.
- Set status to active, rejected, or retired only if a person decided so.
- Set SHALL_AGENT to your name so the log records agent changes.

START
  shall term --json            project glossary (read before reading/writing requirements)
  shall list --json            draft and active requirements
  shall show <id> --json       one requirement with links and attachments
If notice view-attachments appears, extract and inspect those files first using the
command named in the notice (without --json).
"omitted" lists non-empty keys left out; retrieve them with --full, --log, or --versions.

TERMS (GLOSSARY)
  Terms define project words, abbreviations, and keywords with one meaning across the
  repository. Read them with shall term --json before reading or writing requirements,
  and use them with exactly that meaning.
  A term description explains what is meant and states nothing that has to hold (rules
  belong in requirements). Propose a missing or unclear term to a person instead of
  inventing a meaning, and add, change, or remove a term only if a person decided so.

A REQUIREMENT
  text        what must hold (one checkable statement)
  formal      optional formal statement, paired with formal-language
  rationale   why it exists and which alternatives were rejected
  status      draft (in progress, not binding), active (in force),
              rejected (turned down, do not re-propose), retired (no longer in force)
  group       declared path such as gui:left
  labels      declared labels (e.g. hlr, llr, adr)
  x-...       project-defined custom fields
  version     SHA-256 of content; changes only when content changes
  anchor      <id>:<version>; use in code/tests/docs, check with shall outdated

LINKS (always point to current state, never versions)
  refines     makes target more concrete
  depends-on  holds only as long as target holds
  replaces    takes the place of target

FIND
  shall list --group gui --labels llr --json
  shall list --filter 'req.status == "active" && "hlr" in req.labels' --json
  shall list --all --json      includes rejected, retired, and snapshots

CHANGE
  shall new --text "..." --group gui --labels llr -m "why" --json
  shall modify <id> --text "..." -m "why" --json
  shall link <id> refines <id> -m "why" --json
Check shall list --all before adding a new requirement.
After a change, review every requirement named in the notice "affected".
Requirements are never deleted. Declare groups/labels/fields before use.

SNAPSHOTS
  shall snapshot new --name release-1.0 --json
  shall list --snapshot release-1.0 --json
  shall diff --since-snapshot release-1.0 --json

EXCHANGE
  shall sync --json
On conflicts, show both sides to a person unless the resolution is obvious.

EXIT CODES  0 success, 1 findings/outdated/conflicts, 2 failed (see "error")
More: shall --help
Run shall prime again if this text is no longer in your context.
`

// cmdPrime implements `shall prime`.
// Ref: kvkkwvkwzsnqhvkp:74f16f269eec40db0a1913c83d41a8d8544fc8696e779a858791d9615ea667f8, vttzzxqpkgvypyqh:4bd3b627e7e733c3ddc25539652c358d4b4b4f5258b4e04226497fe22d476393, vtmpqggnnzszpwnm:5b1e077e518c16c36887fcd896d8aa261a97e6948c619e5272fdb87fbd7ce469, nywgyzwhmzrpszrs:ad40e7ef49ecb34ac3725d95f1c2ca9ab5623bd382725ad12e02d7c24442eeda, hsypzxpmqjzgqjkv:82f52ad3c2d1d2b2eabe3009d78c3d32e45b1f7000967d402d98803b316ca5e2
func (a *App) cmdPrime(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if p.Bools["json"] {
		return 2, errors.New("shall prime prints plain text and does not support --json")
	}
	if len(p.Args) > 0 {
		return 2, errors.New("prime takes no positional arguments")
	}

	_, _ = io.WriteString(a.Stdout, primeStaticText)

	r, err := repo.Open(a.WorkDir)
	if err != nil {
		// vttzzxqpkgvypyqh:4bd3b627e7e733c3ddc25539652c358d4b4b4f5258b4e04226497fe22d476393: outside of a Shall repository, print static part, say so, and succeed
		fmt.Fprintln(a.Stdout, "\nNot inside a Shall repository.")
		return 0, nil
	}

	fmt.Fprintln(a.Stdout, "\nTHIS REPOSITORY")

	// Check validity (vtmpqggnnzszpwnm:5b1e077e518c16c36887fcd896d8aa261a97e6948c619e5272fdb87fbd7ce469)
	chk := r.Check()
	if chk.HasBlockingErrors() {
		fmt.Fprintf(a.Stdout, "  WARNING: this repository is invalid (%d error(s)). Run shall check or shall recover.\n", len(chk.Errors))
	}

	// Groups
	groups := sortedGroups(r.Config)
	if len(groups) == 0 {
		fmt.Fprintln(a.Stdout, "  groups   none")
	} else {
		gs := make([]string, len(groups))
		for i, g := range groups {
			gs[i] = core.FormatGroupPath(g)
		}
		fmt.Fprintf(a.Stdout, "  groups   %s\n", strings.Join(gs, ", "))
	}

	// Labels
	labels := sortedLabels(r.Config)
	if len(labels) == 0 {
		fmt.Fprintln(a.Stdout, "  labels   none")
	} else {
		fmt.Fprintf(a.Stdout, "  labels   %s\n", strings.Join(labels, ", "))
	}

	// Custom fields
	if r.Config == nil || len(r.Config.Fields) == 0 {
		fmt.Fprintln(a.Stdout, "  fields   none")
	} else {
		var fnames []string
		for k, f := range r.Config.Fields {
			if !f.Retired {
				fnames = append(fnames, k)
			}
		}
		sort.Strings(fnames)
		if len(fnames) == 0 {
			fmt.Fprintln(a.Stdout, "  fields   none")
		} else {
			fmt.Fprintf(a.Stdout, "  fields   %s\n", strings.Join(fnames, ", "))
		}
	}

	// Counts by status + snapshots + active terms (nywgyzwhmzrpszrs:ad40e7ef49ecb34ac3725d95f1c2ca9ab5623bd382725ad12e02d7c24442eeda)
	counts := map[string]int{
		core.StatusDraft:    0,
		core.StatusActive:   0,
		core.StatusRejected: 0,
		core.StatusRetired:  0,
	}
	total := 0
	for _, lr := range r.Reqs {
		if lr.Req != nil {
			counts[lr.Req.Status]++
			total++
		}
	}
	ownActiveTerms := 0
	for _, lt := range r.Terms {
		if lt.Term != nil && lt.Term.Status == core.TermStatusActive {
			ownActiveTerms++
		}
	}
	partnerActiveTerms := 0
	for _, lt := range r.PartnerTerms {
		if lt.Term != nil && lt.Term.Status == core.TermStatusActive {
			partnerActiveTerms++
		}
	}
	if partnerActiveTerms > 0 {
		fmt.Fprintf(a.Stdout, "  %d requirements: %d draft, %d active, %d rejected, %d retired. %d snapshots. %d active terms (%d partner terms).\n",
			total, counts[core.StatusDraft], counts[core.StatusActive], counts[core.StatusRejected], counts[core.StatusRetired], len(r.Snapshots), ownActiveTerms, partnerActiveTerms)
	} else {
		fmt.Fprintf(a.Stdout, "  %d requirements: %d draft, %d active, %d rejected, %d retired. %d snapshots. %d active terms.\n",
			total, counts[core.StatusDraft], counts[core.StatusActive], counts[core.StatusRejected], counts[core.StatusRetired], len(r.Snapshots), ownActiveTerms)
	}

	return 0, nil
}
