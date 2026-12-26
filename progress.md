# Implementation Progress

## Status
All 7 build parts are implemented, built to `./bin/shall`, and tested against the attached examples and Draft 2020-12 JSON Schemas (snapshot `build-4`, commit `c6caef6fc0fc465dbb0921f450d89db6c63fb305`, 475 active requirements).

- **Part 1 (`internal/core`):** Done. RFC 8785 canonical JSON, SHA-256 hashing, Unicode NFC normalization, UUID v4, TOML parsers/formatters for `shall.toml`, `requirement.toml`, `versions/`, `log.toml`, `snapshots/`, `shall.index`, `.gitattributes`, log DAG validation and replay. Verified against all attached examples and real hashes.
- **Part 2 (`internal/gitx`, `internal/repo`, `internal/cli`):** Done. Git wrapper (`SHALL_COMMIT` hooks, submodule detection), `flock` locking on `<git-common-dir>/shall.lock`, `FileStore` (`FSStore` + `GitTreeStore`), full integrity checker (`shall check`), CLI flag parser, JSON/text output formatting, `--help`, `--version`.
- **Part 3 (`init`, `group`, `label`, `field`, `new`, `modify`, `show`, `list`):** Done. All basic read/write commands with schema-validated JSON output and text table output.
- **Part 4 (`link`, `unlink`, `attach`, `detach`, CEL `--filter`):** Done. Cycle detection, affected and inactive-target notices, binding vs illustration attachments, stdin support, `view-attachments` notice, Base64 JSON attachment output, CEL filtering with `cel-go`.
- **Part 5 (`snapshot`, `diff`, `outdated`, `prime`):** Done. Snapshot creation/listing/reconstruction, snapshot and anchor diff, `outdated` with `--against` and stdin, `prime` (< 5000 chars static text, build-4 single-source rule).
- **Part 6 (`check --history`, `recover`):** Done. Full history soundness analysis (`--no-replace-objects`, shallow detection, `history` / `history-repaired` / `history-incomplete`), `recover` (`--history`, `--discard`, `--dry-run`).
- **Part 7 (`remote`, `clone`, `sync`, `merge`, `conflicts`, `plumbing`):** Done. Partner fetching and `remote add/remove/update`, `clone`, 3-way semantic merge, `sync` with `--mine`/`--theirs`, single-conflict field overrides, interactive prompt and editor combining, and `plumbing` (`apply`, `branch`, `fetch`, `merge`, `push`).

## Known Limitations / Untested Areas
- Interactive terminal conflict resolution (`shall sync` TTY prompts and external `$GIT_EDITOR` flow) and editor link/attachment line-editing are implemented in `internal/cli/cmd-sync.go`, but not covered by automated TTY/editor tests.
- Performance benchmark for 1000 requirements (`0230ee6d-4b0e-4f9d-9326-b9c9f7797ea7:619ed683574c89ec3da7af2d1c6f6d7117f281081d5ba62a92a765ce3f05dee2`) has not been formally benchmarked in tests.
- See `coverage.md` for the exact per-anchor test coverage across all 475 active requirements.
