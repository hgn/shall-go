# Implementation Progress

## Status
All active requirements in snapshot `build-5` (commit `4531e8652a267e77274394bbfaec0837719835aa`, 482 active requirements) are implemented and built to `./bin/shall`.

- **Core (`internal/core`):** RFC 8785 canonical JSON, SHA-256 hashing, Unicode NFC normalization, UUID v4, TOML 1.0 parsers/formatters (strict + lenient fallback for read commands on invalid `requirement.toml`), log DAG validation and replay. Verified against all attached example hashes.
- **Git & Repo (`internal/gitx`, `internal/repo`):** `FSStore`, `GitTreeStore`, persistent `git --no-replace-objects cat-file --batch` reader with native Git tree parsing and tree-OID caching, `flock` locking on `<git-common-dir>/shall.lock`, `SHALL_COMMIT` hooks (skipped in Git submodules), `GIT_AUTHOR_DATE` support, integrity checker (`check`, suppressing secondary errors when a file hash fails), history soundness (`check --history`), partner fetching, snapshot reconstruction (scoping versions to the snapshot's log), and 3-way semantic merge with full rollback on failure.
- **CLI (`cmd/shall`, `internal/cli`):** All commands implemented (`init`, `clone`, `new`, `modify`, `show`, `list` with CEL `--filter`, `link`, `unlink`, `attach`, `detach`, `group`, `label`, `field`, `remote`, `snapshot`, `diff`, `outdated`, `check`, `recover`, `sync`, `prime`, `plumbing apply/branch/fetch/merge/push`). JSON outputs validated against Draft 2020-12 JSON Schemas in `testdata/schemas/`.

## Measurements
- `2c4a27bf-c543-48dd-8217-c4a9f5b9829c:ee92a7b559bbc1b15e5c6761b3c5fac7e3611daa1df94a81a57def13380a9116`: On a generated repository with 1000 commits and 1000 requirements (`TestCheckHistory1000CommitsAnd1000Reqs`), `shall check --history --json` took **1.76 s** (and **7.63 s** under `go test -race`).
- `0230ee6d-4b0e-4f9d-9326-b9c9f7797ea7:619ed683574c89ec3da7af2d1c6f6d7117f281081d5ba62a92a765ce3f05dee2`: On a generated repository with 1000 requirements (`TestPerf1000Requirements0230ee6d`), `shall list --json` took **133 ms**, `shall show <id> --json` took **134 ms**, and `shall modify <id> ... --json` took **338 ms** (under `go test -race`: 577 ms / 495 ms / 1.06 s).

## Known Limitations / Open Items
- See `coverage.md` for the exact per-anchor test coverage across all active requirements.
