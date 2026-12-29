# Progress

## Status

The program does everything that the active requirements in `requirements/` ask for, on Linux, macOS
and Windows. What changed from version to version is in [CHANGELOG.md](CHANGELOG.md).

These numbers change often, so they are not repeated here:

| What | Where |
|---|---|
| which test checks which requirement | [coverage.md](coverage.md), generated from the tests |
| how much of the code the tests reach | badge in the [README](README.md), details in the summary of every [CI run](https://github.com/hgn/shall-go/actions/workflows/ci.yml) |
| the lowest coverage that is accepted | [.coverage-min](.coverage-min) |

## Where things are

| Directory | What it does |
|---|---|
| `cmd/shall` | the entry point |
| `internal/cli` | commands, options, text and JSON output, the dialog for conflicts |
| `internal/core` | requirements, terms, logs and snapshots: format, hashes and rules for a single one |
| `internal/repo` | a whole repository: checks, history, merges, partners, locks |
| `internal/gitx` | running Git |
| `requirements/` | the requirements, a submodule |
| `tests/` | the shared cases and scenarios, a submodule |

## Speed

Measured on 2026-12-29 with v0.1.3 on an Intel i9-13900K. The repositories are generated.

| Requirement | Command | Size | Time |
|---|---|---|---:|
| `req-gjkgyypx` | `shall list --json` | 1000 requirements | 0.13 s |
| `req-gjkgyypx` | `shall show <id> --json` | 1000 requirements | 0.10 s |
| `req-gjkgyypx` | `shall modify <id> --json` | 1000 requirements | 0.33 s |
| `req-jwmtjqvz` | `shall check --history` | 1000 requirements, 1000 commits | 1.5 s |
| `req-vkyrxxww` | `shall graph`, without drawing it in the browser | 1000 requirements in 20 groups | 0.10 s |

`go test -v -run 'TestPerf|TestCheckHistory1000' ./internal/cli` repeats all but the last one.

## Open

- If `shall sync` is interrupted in the wrong moment, Git can leave
  `.git/refs/remotes/origin/main.lock` behind (`req-ktqjkksg`). It happens between the moment when
  `git fetch` creates the file and the moment when it would remove it after a signal. The case
  `write/interrupted-sync` can fail for this reason, very rarely.
- Questions about the requirements are in [questions.md](questions.md).
