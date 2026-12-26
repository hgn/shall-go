# Questions on the Requirements

This document records gaps, ambiguities, and potential contradictions found while reading the active requirements in `requirements/`. For each item, the relevant requirement anchors, the question, and the assumption used to proceed are listed.

## Groups Read Completely

All 28 groups containing active requirements (463 active requirements total) and all 37 attachments (JSON Schemas and example files) have been read:

- `attachments` (11)
- `commands:compare` (19)
- `commands:filter` (11)
- `commands:general` (17)
- `commands:partners` (4)
- `commands:plumbing` (10)
- `commands:prime` (12)
- `commands:read` (22)
- `commands:write` (41)
- `config` (18)
- `exchange` (4)
- `exchange:conflicts` (16)
- `exchange:merge` (11)
- `exchange:sync` (27)
- `fields` (20)
- `identity` (21)
- `integrity` (6)
- `integrity:checks` (27)
- `integrity:history` (8)
- `integrity:recovery` (13)
- `interface` (2)
- `interface:json` (57)
- `interface:text` (7)
- `links` (11)
- `log` (28)
- `partners` (9)
- `scope` (14)
- `snapshots` (17)

---

## Questions

### Q1. Local storage of fetched partner repositories
- **Anchors:**
  - `0ae7505d-3c5d-461c-8a81-45edb19ede50:1c908647ff4de42d8bc34eb79a6c7a245ead2209c633a7672f1cb5737b9cc802`
  - `fe7dd087-5c22-4237-890a-2067bddab779:2c3d069b6433728f31578da7829d089fe2e03422c70258eeffb36d91f9c6a0c9`
  - `48902a52-25b2-440b-8085-3e362998215b:c98af49e58550204c75763d3101508dc4fdd83d6ac2338f0b6af553396d5b04b`
  - `fa1d3461-5b92-476c-afb3-a5d76dbabd7b:cc13ab7fca50931a5c668583a24ea15152d1711e84e92b240ff732149b669a7a`
- **Question:** Where inside the repository (or `.git/`) should fetched partner repositories and transitive partners be stored? In particular, a partner may use a different Git object format (sha1 vs sha256) or have its own partners with colliding names.
- **Assumption:** Store each fetched partner as a bare Git repository under `<git-common-dir>/shall/partners/<sha256-of-resolved-url>` (using the canonical resolved URL/path). This keeps the working tree clean, avoids ref/object-format collisions, and naturally supports transitive partners and historical commits referenced by snapshots.

### Q2. Lock file location for serialized write commands
- **Anchors:**
  - `34e3a967-af10-4121-9875-2992e7cbce6f:770278763faf972b30af641d05f49435a0ce896000303314fa642266e95274d0`
  - `0729f67f-99f6-49cd-a714-e0573bdbe513:deebc8e2a51a317106fd402106095047e5206cb7803fbe2e6c91831376e1984e`
- **Question:** What lock mechanism and path should be used to serialize write commands, and how should it interact with worktrees?
- **Assumption:** Use an exclusive `flock(2)` on `<git-common-dir>/shall.lock`, acquired for the duration of every write command and released while `shall sync` waits for interactive user input.

### Q3. Prefix `x-` on `shall field add` / `shall field remove`
- **Anchors:**
  - `4659ef3a-1c64-4a2c-becf-123453b87ba0:951564acc4d54adb018b24349ca1e273af591de394ee6848d4a0f5f68578ca1c`
  - `4ea42866-a7eb-446f-9f6b-62936ae0fa97:76b9f5cce61dfeb0b9fcf518632996ad0c1ba9541d2b28465e0317b894492ea2`
  - `918e47e3-55fb-48a9-af43-985ffb2a5867:28e5a9c67dd53f837c15360423ef56daa07c85e059d2f7889fbdef062ed45748`
- **Question:** Does `shall field add <name>` expect `<name>` to include the `x-` prefix (e.g. `x-team`)?
- **Assumption:** Yes, `<name>` must begin with `x-` and the suffix after `x-` must match `^[a-z0-9]+(-[a-z0-9]+)*$`.

### Q4. Retired custom fields in CEL filters and JSON output
- **Anchors:**
  - `a9e2e4a4-258a-4547-aefb-1af8626131d3:aa2ed8f89f50017f6e32d14c790e58f1dc643f898048804a46266316f535146c`
  - `4b379921-9fe6-4ddc-9198-416c564cf15b:fff8a69ac9180ecbcd1c3d9f8ed81200faaf119efcda6157ba013a5e6648aafe`
  - `f68d0eb1-6ca5-49cb-b456-9173f0ccd8ba:4c045f0ac01068b413718596207a7a5993bb6556b1404ee0ccfdbb01e460d3fb`
- **Question:** For a retired custom field outside of content, should it be excluded from `req` in CEL filters as well as JSON/text output? For a retired custom field inside `content`, should requirements that do not have it still get its default in CEL `req.content`?
- **Assumption:** Retired custom fields outside of content are excluded from JSON/text output, `omitted`, and CEL `req`. Inside `content`, existing values of retired custom fields remain present (as they are part of `content` and the version hash), while missing retired fields are not injected as defaults.

### Q5. Empty illustration list in `requirement.toml` vs `log.toml`
- **Anchors:**
  - `c8df6b69-2598-4943-a224-abb5d10d7ff3:9808f2c335a468cc51d04ebdba63bade14f3e5a908633679131bd951685942e5`
  - `fafabc06-5322-4548-b066-4a0ec499bb3a:5692c790685e17be28d53fe9d9343aaa5536fde53d42c6d66c7bb3b976d46463`
  - `6ec88cc5-42de-4bd1-83da-5727743ce3f6:f41ab2a0eb6d0ef75d0491b5183dce6541dbcce8a8cc4aff145475fc07f36091`
- **Question:** When all illustrations are detached from a requirement, should top-level `attachment` be omitted in `requirement.toml` while `set.attachment = []` is recorded in `log.toml`?
- **Assumption:** Yes. In `requirement.toml`, omit top-level `attachment` (and `link`) when empty, matching the attached `requirement.toml` example. In `log.toml`, record `attachment = []` in `[entry.set]` when illustrations change to empty so log replay clears them.

### Q6. Setting a previously-set custom field back to its default
- **Anchors:**
  - `00f3ba75-d437-42ab-af5b-6abcc25ae1eb:75f3afa152d601bf0ae329ad0cdae671240d35b9e5322c0d7d5332418d7531eb`
  - `08782314-2d4d-49cd-8019-bd7d3d1a9c94:5855c6720d73941a95c734adda67de016bfc9d794daf63bc4a6169fcda8bbb94`
  - `58a76c1b-b27b-4f21-a42b-9fb45a6eb320:5b47e1ae7c1f191722c182cd3528e8cd02d593a0e792f013e59642aebc058b8a`
- **Question:** When a requirement explicitly stores a non-default value for a custom field and `shall modify` sets it to the default value, is the field stored explicitly with the default value (not deleted)?
- **Assumption:** Yes. The key stays present with the default value, and a log entry (and new version if `content = true`) is created. Only setting a *missing* custom field to its default is a no-op (`58a76c1b`).

### Q7. Error code classification for structural/sorting violations in TOML files
- **Anchors:**
  - `97148a22-9f95-4f20-99f5-7705ee50b68a:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69`
  - `6ec88cc5-42de-4bd1-83da-5727743ce3f6:f41ab2a0eb6d0ef75d0491b5183dce6541dbcce8a8cc4aff145475fc07f36091`
  - `c531dfa0-5187-489c-aab2-84818204f4b4:7dd8c0746c4a441341820cd9d4b5808ca1da271300a18e4aeccc73e863757d3b`
- **Question:** Which error code should be reported when `requirement.toml`'s `id` mismatches its directory name, when `labels`/`links`/`attachment` are unsorted, when duplicate attachment names exist, or when `shall.toml` has a subgroup without its parent?
- **Assumption:** Report `format` for all these structural/value violations, reserving specialized codes (`undeclared`, `link-duplicate`, `link-target`, `link-cycle`, `log-hash`, `log-structure`, `log-replay`, `version-hash`, `version-missing`, `attachment-hash`, `attachment-missing`, `snapshot-hash`, `snapshot-ref`, `index`, `gitattributes`, `remote-missing`, `history`) for their specifically defined conditions.

### Q8. Git hook mechanism for distinguishing `shall` commits from direct Git commits
- **Anchors:**
  - `b69b853f-5fe9-4a0d-b840-cd2b8d0d45a1:22e18ada8a4373a7c6255ccfd303721b64f5233b08f1daf4084d90e15efdfc20`
- **Question:** How should the installed Git hooks allow commits and merges made by `shall` while rejecting direct Git commits/merges that touch Shall files, without disabling existing user hooks?
- **Assumption:** Install `pre-commit` and `pre-merge-commit` hook logic that checks an internal environment variable (`SHALL_INTERNAL_GIT=1`). When `shall` invokes `git commit` or `git merge`, it sets `SHALL_INTERNAL_GIT=1` so the Shall check passes while any pre-existing hook logic still runs.

### Q9. `shall sync` interactive conflict editor file format
- **Anchors:**
  - `3c02b325-4583-4464-a62a-0cc0f3a3f939:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177`
  - `ee0d1129-6ba3-4687-9b45-5683e7f99117:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a`
  - `def799d0-73f6-40d3-bbab-b45c5964509c:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33`
- **Question:** What exact text syntax should the temporary conflict file use for each differing field, link, and attachment?
- **Assumption:** Format each differing field as a section header `# field: <name>` followed by `<<<<<<< mine` / `<mine value>` / `=======` / `<theirs value>` / `>>>>>>> theirs`. For `links`, list each link as `<type> <target>` one per line. For `attachment` and `content.attachment`, list each attachment as `<name> <type> <hash> <description>` one per line (validated against the union of both sides so links/attachments can only be kept or removed).

### Q10. `shall outdated` JSON fields `status` and `current` for `changed` vs `ended`
- **Anchors:**
  - `162fde69-1b48-4df9-9e89-a86cf326d7a0:2a70625ff78b97845851cae018296fd946fd8d177e767a448a5460bf0670b019`
  - `5e108f43-928c-40f2-8e58-21faf3a89d33:79a5f37524cf01749ab40e9413fdff8f42b08192d22efbaa25edc8d623936704`
  - `56e9da24-761f-49ff-9849-291416e6ee46:f1907620dbc39e71cccd58c23c44a0b2bb166bb0727f56492462f51b61b59068`
- **Question:** In `shall outdated --json`, should `status` be included for all known outdated anchors (both `changed` and `ended`), or only when `ended` applies?
- **Assumption:** Include `current` and `status` whenever the requirement exists in the compared state, and include `messages` whenever `changed` is in `results`. Both conform to `outdated.json`.

### Q11. `shall list --json` key `sync-needed`
- **Anchors:**
  - `d9edeeb6-607b-46af-a40e-c1b3986fdaa5:5523c381a542a2ec5b4abde2b7e1a032615b5faf6aab6ea034a9d0cf70c9063c`
  - `e5396f2a-b85c-4733-b351-dfa12376a9de:3ef50d226ccbf74e97d03c7a2caed80795359c682c29647b7e600b63c1abf664`
- **Question:** Although `sync-needed` is present as an optional property in all command JSON schemas, `d9edeeb6` specifies it only for write commands and `shall check`. Should read commands (`show`, `list`, `diff`, `outdated`) omit `sync-needed`?
- **Assumption:** Include `sync-needed` on all write commands and `shall check` (when origin exists and `unsent > 0 || unmerged > 0`), and omit it on read-only commands.

### Q12. `shall plumbing branch` read-only vs write behavior
- **Anchors:**
  - `54a3da1e-1c14-4bd9-8eb3-f896f488cb7a:06e881f54ca94ceef448d3e3f496a238c2335cfbb93bc929236c471c60f6a3e1`
  - `7344bf22-66ed-439b-9024-272560d83a4f:f880cde105ff08f792529b222eb82630afd741bc45c0660ed1e63e3dcbed17fa`
- **Question:** When `shall plumbing branch` is called without `<name>` (to list branches), should it work even in an invalid repository or with uncommitted changes?
- **Assumption:** Yes, `shall plumbing branch` without `<name>` is read-only; with `<name>` it enforces write-command preconditions (lock, clean Shall files, valid repository).
