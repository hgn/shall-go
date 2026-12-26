# Implementation Progress

## Status
- **Step 1 (Understand):** Done. All 463 active requirements (28 groups) and 37 attachments read; `questions.md` written; attachments extracted to `testdata/schemas/` and `testdata/examples/`.
- **Step 2 (Build):** Starting part 1 (identity, fields, config, log).

## Plan
1. `identity`, `fields`, `config`, `log`: files, RFC 8785 canonical JSON, SHA-256 hashes, string normalization, reading and writing
2. `integrity:checks` and general CLI rules (flag parsing, locking, JSON/text output, error handling, Git wrapper)
3. Basic commands: `init`, `new`, `modify`, `show`, `list`, `group`, `label`, `field`
4. `links`, `attachments`, `filters` (CEL)
5. `snapshots`, `diff`, `outdated`, `prime`
6. `integrity:history` (`check --history`) and `integrity:recovery` (`recover`)
7. `clone`, `sync`, `conflicts`, `merge`, `partners` (`remote`), `plumbing` (`apply`, `branch`, `fetch`, `merge`, `push`)
8. Schema validation tests, `coverage.md`, fresh-clone verification

## Known Issues / Missing
- Nothing implemented yet.
