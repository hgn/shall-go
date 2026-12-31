package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/hgn/shall-go/internal/core"
	"github.com/hgn/shall-go/internal/gitx"
	"github.com/hgn/shall-go/internal/repo"
)

var readBuildInfo = debug.ReadBuildInfo

func programVersion() string {
	if bi, ok := readBuildInfo(); ok && bi != nil && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "(devel)"
}

// App holds IO streams and working directory for running commands (testable in-process).
type App struct {
	WorkDir string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer

	// reading is the lock under which a command that only reads has read, and held its output.
	reading *repo.Lock
	output  *heldOutput
	// syncAttempts limits how often shall sync starts over, zero for the default.
	syncAttempts int
}

// NewApp creates an App wired to standard OS streams and current working directory.
func NewApp() *App {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return &App{
		WorkDir: wd,
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	}
}

type errWriter struct {
	w   io.Writer
	err error
}

func (ew *errWriter) Write(p []byte) (int, error) {
	n, err := ew.w.Write(p)
	if err != nil && ew.err == nil {
		ew.err = err
	}
	return n, err
}

func (ew *errWriter) Unwrap() io.Writer {
	return ew.w
}

// Run dispatches CLI arguments and returns the exit code (0, 1, or 2).
func (a *App) Run(args []string) int {
	origStdout := a.Stdout
	ew := &errWriter{w: origStdout}
	a.Stdout = ew
	defer func() { a.Stdout = origStdout }()

	if len(args) == 0 {
		a.printHelp()
		if ew.err != nil {
			return a.fail(false, fmt.Errorf("write output: %w", ew.err))
		}
		return 0
	}

	// Check top-level --help / -h / --version
	if args[0] == "--help" || args[0] == "-h" {
		if len(args) > 1 {
			return a.fail(false, fmt.Errorf("unexpected argument %q", args[1]))
		}
		a.printHelp()
		if ew.err != nil {
			return a.fail(false, fmt.Errorf("write output: %w", ew.err))
		}
		return 0
	}
	if args[0] == "--version" {
		if len(args) > 1 {
			return a.fail(false, fmt.Errorf("unexpected argument %q", args[1]))
		}
		outf(a.Stdout, "shall %s (spec-version %s)\n", programVersion(), core.SpecVersion)
		if ew.err != nil {
			return a.fail(false, fmt.Errorf("write output: %w", ew.err))
		}
		return 0
	}

	cmd := args[0]
	rest := args[1:]
	wantJSON := hasJSONFlag(rest)

	code, err := a.dispatchCommand(cmd, rest)
	a.finishReading()
	// Ctrl-C reaches Git as well: do not report its death as an error of shall
	gitx.SettleSignals()
	if err != nil {
		return a.fail(wantJSON, err)
	}
	if ew.err != nil {
		return a.fail(false, fmt.Errorf("write output: %w", ew.err))
	}
	return code
}

func (a *App) dispatchCommand(cmd string, rest []string) (int, error) {
	switch cmd {
	case "init":
		return a.cmdInit(rest)
	case "check":
		return a.cmdCheck(rest)
	case "group":
		return a.cmdGroup(rest)
	case "label":
		return a.cmdLabel(rest)
	case "field":
		return a.cmdField(rest)
	case "new":
		return a.cmdNew(rest)
	case "modify":
		return a.cmdModify(rest)
	case "show":
		return a.cmdShow(rest)
	case "list":
		return a.cmdList(rest)
	case "link":
		return a.cmdLink(rest)
	case "unlink":
		return a.cmdUnlink(rest)
	case "attach":
		return a.cmdAttach(rest)
	case "detach":
		return a.cmdDetach(rest)
	case "snapshot":
		return a.cmdSnapshot(rest)
	case "diff":
		return a.cmdDiff(rest)
	case "outdated":
		return a.cmdOutdated(rest)
	case "graph":
		return a.cmdGraph(rest)
	case "prime":
		return a.cmdPrime(rest)
	case "skill":
		return a.cmdSkill(rest)
	case "recover":
		return a.cmdRecover(rest)
	case "remote":
		return a.cmdRemote(rest)
	case "term":
		return a.cmdTerm(rest)
	case "clone":
		return a.cmdClone(rest)
	case "sync":
		return a.cmdSync(rest)
	case "plumbing":
		return a.cmdPlumbing(rest)
	default:
		return 2, fmt.Errorf("unknown command %q (run shall --help)", cmd)
	}
}

func hasJSONFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "--json" {
			return true
		}
	}
	return false
}

func (a *App) fail(jsonMode bool, err error) int {
	var ce *CommandError
	var fe *repo.FindingsError
	var findings []repo.Finding
	msg := err.Error()
	if errors.As(err, &ce) {
		msg = ce.Message
		findings = ce.Findings
	} else if errors.As(err, &fe) {
		msg = fe.Message
		findings = fe.Findings
	}
	if jsonMode {
		out := ErrorOutput{
			Error: ErrorDetail{
				Message: msg,
				Errors:  findings,
			},
		}
		if werr := WriteJSON(a.Stdout, out); werr != nil {
			outf(a.Stderr, "error: %s\n", msg)
		}
	} else {
		outf(a.Stderr, "error: %s\n", msg)
		if len(findings) > 0 {
			PrintFindingsText(a.Stderr, findings, nil)
		}
	}
	return 2
}

// Ref: qnzmnsktzmmqzgnr
func (a *App) printHelp() {
	help := `Usage: shall <command> [options] [arguments]

Commands:
  init [<directory>] [--object-format sha1|sha256]
  clone <url> [<directory>]
  new --text <text> [<field option>]... -m <message>
  modify <id|anchor> <field option>... -m <message>
  show <id|anchor> [--full] [--log] [--versions] [--snapshot <snap>] [--attachment <name>]
  list [--all] [--full] [--group <g>] [--labels <l,...>] [--filter <cel>] [--snapshot <snap>]
  link <id|anchor> <type> <id> -m <message>
  unlink <id|anchor> <type> <id> -m <message>
  attach <id|anchor> <file> --description <text> [--content] [--name <n>] [--type <t>] -m <message>
  detach <id|anchor> <name> -m <message>
  group [add <group> | remove <group>] [-m <message>]
  label [add <label> | remove <label>] [-m <message>]
  field [add <name> --type <t> --default <v> [--content] | remove <name>] [-m <message>]
  remote [add <name> <url> | remove <name> | update <name> [<commit>] [--accept-rewritten]] [-m <message>]
  term [--all | show <term> [--log] | add <term> --description <text> [--abbreviation <text>] -m <message> | modify <term> [--description <text>] [--abbreviation <text>] -m <message> | remove <term> -m <message>]
  snapshot [new --name <name> [--description <text>]] [-m <message>]
  diff (--since-snapshot|--since-commit|--since-branch <ref> [--until-snapshot|--until-commit|--until-branch <ref>] | <anchor> <anchor>)
  outdated <anchor>... [--snapshot <snap> | --commit <commit> | --branch <branch>]
  graph [--all] [--group <g>] [--labels <l,...>] [--filter <cel>] [--snapshot <snap>]
  check [--history]
  recover [--history] [--discard] [--dry-run] [-m <message>]
  sync [<url>] [--mine <ids>] [--theirs <ids>] [--mine-term <term>] [--theirs-term <term>] [<field option>...] [-m <message>]
  prime
  skill [install [<directory>]]
  plumbing <subcommand>   low-level commands for branches, merges and batches (see shall plumbing --help)

Global options:
  --json       exact machine-readable JSON output
  --help       show this help
  --version    show program version and supported spec-version

Exit codes:
  0  success (also with notices)
  1  findings (check), outdated anchors (outdated), or undecided conflicts (sync, plumbing merge)
  2  command failed
`
	outf(a.Stdout, "%s", help)
}

// Ref: shrzvnwpxjyrtpth
func (a *App) printPlumbingHelp() {
	help := `Usage: shall plumbing <subcommand> [options] [arguments]

Subcommands:
  apply -m <message>                      apply batch of operations from stdin in one commit
  branch [<name> [--worktree <dir>]]      list, create or switch branches
  fetch                                   fetch origin and partners without merging
  merge <branch> [--mine <ids>] [--theirs <ids>] [<field option>...] [-m <message>]
  push                                    push current branch to origin
`
	outf(a.Stdout, "%s", help)
}

// Helper to ensure non-empty slices for JSON where required.
func nonNilFindings(f []repo.Finding) []repo.Finding {
	if f == nil {
		return []repo.Finding{}
	}
	return f
}
