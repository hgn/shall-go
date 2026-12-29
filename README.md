# shall-go

[![CI](https://github.com/hgn/shall-go/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/hgn/shall-go/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/hgn/shall-go)](https://github.com/hgn/shall-go/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/hgn/shall-go.svg)](https://pkg.go.dev/github.com/hgn/shall-go)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/hgn/shall-go/badges/coverage.json)](https://github.com/hgn/shall-go/actions/workflows/ci.yml)
[![Requirements tested](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/hgn/shall-go/badges/requirements.json)](https://github.com/hgn/shall-tests)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/hgn/shall-go/badge)](https://scorecard.dev/viewer/?uri=github.com/hgn/shall-go)
[![License](https://img.shields.io/github/license/hgn/shall-go)](LICENSE)

A Go implementation of [Shall](https://github.com/hgn/shall) — requirements engineering built on Git for teams and AI agents.

Every requirement, change history, snapshot, and glossary term lives inside an ordinary Git repository as plain, canonical TOML files. Humans and AI agents share the exact same source of truth, reference exact requirement versions with cryptographic anchors, and sync changes across branches and repositories without lock-in.

> The authoritative specification for Shall lives in the [`requirements/`](requirements/) submodule ([shall-requirements](https://github.com/hgn/shall-requirements)). Where this README summarizes behavior for quick onboarding, `requirements/` is always the source of truth.

---

## Why Shall?

- **Git-native & plain text.** Requirements, logs, snapshots, and glossary terms are stored in Git as TOML 1.0 files (`shall.toml`, `shall.index`, `requirements/`, `snapshots/`, `terms/`). Every write produces a scoped, verified Git commit.
- **Content-addressed anchors.** Every requirement has a 16-letter ID and a SHA-256 version hash derived from its canonicalized content. Tests, code, and issues pin exact versions as `<id>:<version>` — so when a requirement changes, `shall outdated` tells you precisely what needs another look.
- **Safe semantic merges.** Three-way merges compare requirement logs and glossary terms out-of-tree before updating `HEAD`, preserving history and surfacing only real conflicts.
- **Built for AI agents.** `shall prime` emits concise onboarding context, `--json` gives machine-readable output validated against JSON Schemas, and `SHALL_AGENT` records which agent authored a commit.
- **Zero infrastructure.** No server, no database, no SaaS account — just `shall` and `git`.

---

## Getting Started

### Install

`shall` is a single file and needs nothing but Git. Every
[release](https://github.com/hgn/shall-go/releases) has archives for Linux (x86-64 and ARM64), macOS
(ARM64) and Windows (x86-64). Unpack one and put `shall` into a directory of your `PATH`. With Go
installed, this does the same:

```sh
go install github.com/hgn/shall-go/cmd/shall@latest
```

To check that an archive was built by this repository, use the GitHub CLI:

```sh
gh attestation verify shall_*_linux_amd64.tar.gz --repo hgn/shall-go
```

### Build from source

Requires Go (see [`go.mod`](go.mod)) and Git.

```sh
git clone --recurse-submodules https://github.com/hgn/shall-go.git
cd shall-go
go build -o ./bin/shall ./cmd/shall
```

### Quick start

Initialize a repository, declare structure, create a requirement, and inspect it:

```sh
shall init my-reqs
cd my-reqs

shall group add auth -m "add auth group"
shall label add security -m "add security label"

shall new \
  --text "Users must authenticate before accessing private endpoints." \
  --group auth \
  --labels security \
  --status active \
  -m "require authentication"

shall list
shall show <id> --full --log
shall check
```

To use an existing remote repository:

```sh
shall clone <url> my-reqs
cd my-reqs
shall sync
```

---

## Core Concepts

| Concept | Description |
| --- | --- |
| **Requirement** | A unit of specification with a random 16-letter ID (`ghjkmnpqrstvwxyz`), status (`draft`, `active`, `rejected`, `retired`), optional group, labels, rationale, formal statement, custom fields, links, and attachments. |
| **Version & Anchor** | Changing a requirement's content produces a new SHA-256 version hash (computed over RFC 8785 canonical JSON). Combining ID and version gives an immutable anchor: `<id>:<version>`. |
| **Log** | Each requirement carries an append-only DAG log (`log.toml`) recording every change with date, author, optional agent, and commit message. |
| **Links** | Typed directed relationships between requirements (managed with `shall link` / `shall unlink`). Cycles and dangling references are checked automatically. |
| **Snapshots** | Named point-in-time collections of requirement anchors (`shall snapshot new --name <name>`), useful for milestones, releases, or comparing changes with `shall diff` and `shall outdated`. |
| **Glossary Terms** | Shared domain terminology stored under `terms/` with optional abbreviations and change logs (`shall term`). |
| **Partners** | External Shall repositories registered via `shall remote add <name> <url>`. Their requirements are fetched read-only so you can link to them and check whether references are outdated. |

---

## Everyday Workflows

### Authoring & organizing

```sh
# Create and modify requirements
shall new --text "Rate limit login attempts to 5 per minute." --group auth -m "add rate limit"
shall modify <id> --status active --rationale "Mitigate credential stuffing." -m "activate rate limit"

# Link requirements together
shall link <child-id> refines <parent-id> -m "link to auth policy"
shall unlink <child-id> refines <parent-id> -m "remove link"

# Attach supporting files (add --content for binding attachments that affect the version hash)
shall attach <id> diagram.svg --description "Auth flow" -m "attach flow diagram"
shall show <id> --attachment diagram.svg > out.svg
shall detach <id> diagram.svg -m "remove diagram"

# Manage declarations and glossary terms
shall group add api:v1 -m "add api group"
shall label add performance -m "add perf label"
shall field add x-priority --type string --default medium -m "add priority field"
shall term add "Session Token" --description "Opaque credential issued after login." --abbreviation "ST" -m "define session token"
```

### Reviewing, filtering & diffing

```sh
# Filter requirements with groups, labels, or CEL expressions
shall list --group auth --labels security
shall list --filter 'req.status == "active"' --all

# Compare history or check anchor freshness
shall snapshot new --name v1.0 --description "First release" -m "snapshot v1.0"
shall diff --since-snapshot v1.0
shall diff <anchor-a> <anchor-b>
shall outdated <id>:<version>
shall outdated <id>:<version> --snapshot v1.0
```

### Syncing & resolving conflicts

```sh
# Fetch, merge, verify history soundness, and push
shall sync

# Resolve conflicts non-interactively
shall sync --mine <id> --theirs <id2> -m "resolve requirement conflicts"
shall sync --mine-term "Session Token" -m "keep local term definition"

# Run integrity and history checks
shall check
shall check --history
shall recover --dry-run
```

When run on an interactive terminal (without `--json` or `SHALL_AGENT`), `shall sync` prompts for each conflict with single-letter choices: `[m]ine`, `[t]heirs`, `[e]dit`, or `[q]uit`.

### Visualizing with `shall graph`

Generate a self-contained interactive HTML map and link-chain view:

```sh
shall graph > graph.html
shall graph --group auth --snapshot v1.0 > auth-v1.0.html
```

---

## Working with AI Agents

Shall is designed to be used directly from automated coding and review workflows:

- **`shall prime`** prints compact repository context (structure, groups, labels, fields, glossary terms, and conventions) ready to paste or inject into an agent's context.
- **`--json`** switches any command to strict, schema-validated JSON output.
- **`SHALL_AGENT`** sets the agent identifier recorded on commits and log entries (for example, `SHALL_AGENT="my-agent/1.0" shall new ...`). It also disables interactive conflict prompts so automation never hangs waiting for input.
- **`shall outdated`** checks a list of `<id>:<version>` anchors (including from stdin via `-`) against the current repository, a snapshot, a commit, or a branch — exit code `1` indicates at least one anchor is outdated.

---

## Command Reference

Run `shall --help` for the full CLI summary and `shall plumbing --help` for low-level automation commands:

- **Repository & exchange:** `init`, `clone`, `sync`, `remote`, `plumbing` (`apply`, `branch`, `fetch`, `merge`, `push`)
- **Requirements:** `new`, `modify`, `show`, `list`, `link`, `unlink`, `attach`, `detach`
- **Schema & glossary:** `group`, `label`, `field`, `term`
- **History & analysis:** `snapshot`, `diff`, `outdated`, `graph`, `check`, `recover`, `prime`

Global options: `--json`, `--help`, `--version`.

Exit codes: `0` success (including with notices), `1` findings / outdated anchors / undecided conflicts, `2` command failed.

---

## Development & Quality Checks

### Architecture

```text
cmd/shall/       Entry point (main.go)
internal/core/   Pure domain logic: canonical JSON, SHA-256, NFC, IDs, TOML codecs, log DAG replay
internal/gitx/   Git subprocess helpers, tree reading, commit/hook/sync-needed plumbing
internal/repo/   Repository store, locking (shall.lock), integrity/history checks, 3-way merge, snapshots
internal/cli/    Flag parsing, command dispatch, CEL filtering, text/JSON/HTML output
```

### Verification

The [`Makefile`](Makefile) has every check, and the CI runs the same targets:

```sh
make check      # everything below, green before every commit
make lint       # gofmt, go.mod, go vet, golangci-lint, workflows, release configuration
make platforms  # compiles for every system that gets a release
make vuln       # govulncheck
make cover      # tests with race detector, coverage must not fall below .coverage-min
make cases      # the shared cases in tests/
make anchors    # every requirement named here is still current
```

The tools have fixed versions and are fetched by Go. The shared cases need Python 3.

### Releases

A tag on `main` makes a release:

```sh
git tag -s v0.1.0 -m "shall 0.1.0" && git push origin v0.1.0
```

[`release.yml`](.github/workflows/release.yml) runs the whole CI, builds the archives as a draft,
tries each of them on its own system and only then publishes the release. `make snapshot` builds the
same archives locally.

### Tests & conformance

Every test in this repository names the full `<id>:<version>` anchors of the requirements it verifies. See [`coverage.md`](coverage.md) for requirement-to-test mapping and [`progress.md`](progress.md) for current implementation status and performance measurements.

---

## License

[BSD Zero Clause License](LICENSE): do whatever you want with it.
