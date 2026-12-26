# Implementation Progress

## Status
- **Step 1 (Understand):** Done. All 463 active requirements (28 groups) and 37 attachments read; `questions.md` written.
- **Step 2.1 (Core: identity, fields, config, log, snapshot):** Done. Implemented `internal/core` with RFC 8785 canonical JSON, SHA-256 hashing, Unicode NFC normalization, UUID v4, TOML parsing/formatting for `shall.toml`, `requirement.toml`, `versions/`, `log.toml`, `snapshots/`, `shall.index`, and `.gitattributes`. Verified against all attached examples and real hashes.
- **Step 2.2 (Integrity checks & CLI framework):** In progress.

## Next
- Implement Git wrapper, file locking, repository reader (from working tree or any Git commit/tree), full integrity checker (`internal/repo`), and CLI framework (`internal/cli`, `cmd/shall`).
- Implement basic commands (`init`, `new`, `modify`, `show`, `list`, `group`, `label`, `field`).
- Implement `links`, `attachments`, CEL `filters`.
- Implement `snapshots`, `diff`, `outdated`, `prime`.
- Implement `check --history` and `recover`.
- Implement `clone`, `sync`, `conflicts`, `merge`, `remote`, and `plumbing`.

## Known Issues / Missing
- CLI binary and commands not yet implemented.
