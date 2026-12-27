# Implementation Progress

## Status
All active requirements at `requirements/` commit `88990d42db6035829d970b0083e70a53c442661d` (559 active requirements, including `shall graph`) are implemented and built to `./bin/shall`.

- **Core (`internal/core`):** RFC 8785 canonical JSON, SHA-256 hashing, Unicode NFC normalization, 16-letter random IDs (`ghjkmnpqrstvwxyz`), TOML 1.0 parsers/formatters (requirements, config, logs, snapshots, and glossary terms `terms/<hash>.toml` with default terms), log DAG validation and replay. Verified against all attached example hashes.
- **Git & Repo (`internal/gitx`, `internal/repo`):** `FSStore`, `GitTreeStore`, persistent `git --no-replace-objects cat-file --batch` reader with native Git tree parsing and tree-OID/blob-OID caching, strict commit ID and local/`origin/` branch resolution, `flock` locking on `<git-common-dir>/shall.lock`, `SHALL_COMMIT` hooks with byte-for-byte renewal of outdated hooks on write commands (skipped in Git submodules), `git commit --only` scoped to Shall paths (`shall.toml`, `shall.index`, `.gitattributes`, `requirements`, `snapshots`, `terms`), `GIT_AUTHOR_DATE` support, integrity checker (`check`, single-cause reporting), history soundness (`check --history`, including term/term-log monotonicity and pre-push verification in `sync`), partner fetching (including partner terms), snapshot reconstruction, and out-of-tree 3-way semantic merge (`merge-tree` + temporary index + `commit-tree` + `merge --ff-only`, including term log merging and conflict resolution).
- **CLI (`cmd/shall`, `internal/cli`):** All commands implemented (`init`, `clone`, `new`, `modify`, `show`, `list` with CEL `--filter`, `link`, `unlink`, `attach`, `detach`, `group`, `label`, `field`, `remote`, `term` with `show`/`add`/`modify`/`remove`, `snapshot`, `diff` with `--since-*`/`--until-*` and two-anchor mode, `outdated` with `--snapshot`/`--commit`/`--branch`, `graph` single-file interactive HTML map & chain view, `check`, `recover`, `sync`, `prime`, `plumbing apply/branch/fetch/merge/push`). JSON outputs validated against Draft 2020-12 JSON Schemas in `testdata/schemas/`.

## Measurements
- `jwmtjqvzwnmkrxxj:ee92a7b559bbc1b15e5c6761b3c5fac7e3611daa1df94a81a57def13380a9116`: On a generated repository with 1000 commits and 1000 requirements (`TestCheckHistory1000CommitsAnd1000Reqs`), `shall check --history --json` took **1.76 s** (and **7.63 s** under `go test -race`).
- `gjkgyypxmvgyzsxk:619ed683574c89ec3da7af2d1c6f6d7117f281081d5ba62a92a765ce3f05dee2`: On a generated repository with 1000 requirements (`TestPerf1000Requirements0230ee6d`), `shall list --json` took **133 ms**, `shall show <id> --json` took **134 ms**, and `shall modify <id> ... --json` took **338 ms** (under `go test -race`: 572 ms / 495 ms / 1.04 s).

- `vkyrxxwwpqkkhvtq:b64368f204d683ec11c75a4126e6134bf8b121fccd9b3e1db7afd7d6e1a90a0f`: On a generated repository with 1000 requirements across 20 groups, `shall graph` generated the 471 KB self-contained HTML page in **136 ms**, and headless Chromium loaded and rendered all 1000 tiles in **48 ms**.

## Known Limitations / Open Items
- **Direct test coverage:** 540 / 559 active requirements have dedicated tests naming their full anchor in `*_test.go`; the remaining 19 are non-programmatically-testable goals (`hlr`), architecture decisions (`adr`), meta-rules, or build/platform properties, each documented with its reason in `coverage.md`.
- **Shared conformance suite (`tests/run.py ./bin/shall`):** 115 / 115 cases passing.
