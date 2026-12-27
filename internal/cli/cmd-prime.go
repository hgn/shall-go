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
// Ref: de2c6c04, 19e6fd64, 08345575, 3af0977c, 4cb2fd04, 6e6bc459, 6f70ede0, f4528943, 4621ce65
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
// Ref: 3b33cb3c, baaffd76, ba467005, 5ec0efc1, 19e6fd64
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
		// baaffd76: outside of a Shall repository, print static part, say so, and succeed
		fmt.Fprintln(a.Stdout, "\nNot inside a Shall repository.")
		return 0, nil
	}

	fmt.Fprintln(a.Stdout, "\nTHIS REPOSITORY")

	// Check validity (ba467005)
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

	// Counts by status + snapshots + active terms (5ec0efc1)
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
