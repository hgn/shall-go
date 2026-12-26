# Questions on the Requirements

This document records gaps, ambiguities, and potential contradictions found while reading the active requirements in `requirements/`. For each item, the relevant requirement anchors, the question, the assumption used, and (once resolved) the answering requirement anchor are listed.

## Groups Read Completely

All 28 groups containing active requirements (473 active requirements as of snapshot `build-3`, commit `1ee7d7ab43a895de56125ae8d6b078123c95e607`) and all 37 attachments (JSON Schemas and example files) have been read:

- `attachments` (11)
- `commands:compare` (19)
- `commands:filter` (11)
- `commands:general` (17)
- `commands:partners` (4)
- `commands:plumbing` (10)
- `commands:prime` (12)
- `commands:read` (22)
- `commands:write` (42)
- `config` (18)
- `exchange` (4)
- `exchange:conflicts` (17)
- `exchange:merge` (11)
- `exchange:sync` (28)
- `fields` (21)
- `identity` (22)
- `integrity` (6)
- `integrity:checks` (28)
- `integrity:history` (8)
- `integrity:recovery` (14)
- `interface` (2)
- `interface:json` (58)
- `interface:text` (7)
- `links` (11)
- `log` (29)
- `partners` (10)
- `scope` (14)
- `snapshots` (17)

---

## Questions

### Q1. Local storage of fetched partner repositories — ANSWERED
- **Anchors:**
  - `0ae7505d-3c5d-461c-8a81-45edb19ede50:1c908647ff4de42d8bc34eb79a6c7a245ead2209c633a7672f1cb5737b9cc802`
  - `fe7dd087-5c22-4237-890a-2067bddab779:2c3d069b6433728f31578da7829d089fe2e03422c70258eeffb36d91f9c6a0c9`
  - `48902a52-25b2-440b-8085-3e362998215b:c98af49e58550204c75763d3101508dc4fdd83d6ac2338f0b6af553396d5b04b`
  - `fa1d3461-5b92-476c-afb3-a5d76dbabd7b:cc13ab7fca50931a5c668583a24ea15152d1711e84e92b240ff732149b669a7a`
- **Question:** Where inside the repository (or `.git/`) should fetched partner repositories and transitive partners be stored?
- **Assumption:** Store each fetched partner as a bare Git repository under `<git-common-dir>/shall/partners/<sha256-of-resolved-url>`.
- **Answered by:** `4da2f931-41c4-47b8-a666-c689a987cbcd:059d91e95f4b22ed36b65fa67430fedffc2ca73a3b6a69fccf02be2cf1154865` (implementation-defined; assumption stands).

### Q2. Lock file location for serialized write commands — ANSWERED
- **Anchors:**
  - `34e3a967-af10-4121-9875-2992e7cbce6f:770278763faf972b30af641d05f49435a0ce896000303314fa642266e95274d0`
  - `0729f67f-99f6-49cd-a714-e0573bdbe513:deebc8e2a51a317106fd402106095047e5206cb7803fbe2e6c91831376e1984e`
- **Question:** What lock mechanism and path should be used to serialize write commands, and how should it interact with worktrees?
- **Assumption:** Exclusive `flock(2)` on `<git-common-dir>/shall.lock`, released while `shall sync` waits for interactive user input.
- **Answered by:** `ec4d4acc-0c64-483f-ba24-2ae624c2b1f2:527a5fc1b30ef9c7b0496654749eeb0ccd2e7f6dcda127fb5f0b355e897cb6cd` (matches assumption exactly).

### Q3. Prefix `x-` on `shall field add` / `shall field remove` — ANSWERED
- **Anchors:**
  - `4659ef3a-1c64-4a2c-becf-123453b87ba0:951564acc4d54adb018b24349ca1e273af591de394ee6848d4a0f5f68578ca1c`
  - `4ea42866-a7eb-446f-9f6b-62936ae0fa97:76b9f5cce61dfeb0b9fcf518632996ad0c1ba9541d2b28465e0317b894492ea2`
  - `918e47e3-55fb-48a9-af43-985ffb2a5867:6649eef63c2832c925284f4bd8e45f6bc66dcb82b711b6909570c7e224e2c266`
- **Question:** Does `shall field add <name>` expect `<name>` to include the `x-` prefix (e.g. `x-team`)?
- **Assumption:** Yes, `<name>` must begin with `x-` and the suffix after `x-` must match `^[a-z0-9]+(-[a-z0-9]+)*$`.
- **Answered by:** `918e47e3-55fb-48a9-af43-985ffb2a5867:6649eef63c2832c925284f4bd8e45f6bc66dcb82b711b6909570c7e224e2c266` (confirms name is given with `x-`).

### Q4. Retired custom fields in CEL filters and JSON output — ANSWERED
- **Anchors:**
  - `a9e2e4a4-258a-4547-aefb-1af8626131d3:aa2ed8f89f50017f6e32d14c790e58f1dc643f898048804a46266316f535146c`
  - `4b379921-9fe6-4ddc-9198-416c564cf15b:fff8a69ac9180ecbcd1c3d9f8ed81200faaf119efcda6157ba013a5e6648aafe`
  - `f68d0eb1-6ca5-49cb-b456-9173f0ccd8ba:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5`
- **Question:** How should retired custom fields appear in CEL filters (`req` and `req.content`)?
- **Assumption:** Retired custom fields outside of content are excluded; inside `content` they exist only if the requirement has them there.
- **Answered by:** `f68d0eb1-6ca5-49cb-b456-9173f0ccd8ba:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5` (matches assumption exactly).

### Q5. Empty illustration list in `requirement.toml` vs `log.toml` — ANSWERED
- **Anchors:**
  - `c8df6b69-2598-4943-a224-abb5d10d7ff3:9808f2c335a468cc51d04ebdba63bade14f3e5a908633679131bd951685942e5`
  - `fafabc06-5322-4548-b066-4a0ec499bb3a:5692c790685e17be28d53fe9d9343aaa5536fde53d42c6d66c7bb3b976d46463`
  - `6ec88cc5-42de-4bd1-83da-5727743ce3f6:f41ab2a0eb6d0ef75d0491b5183dce6541dbcce8a8cc4aff145475fc07f36091`
- **Question:** When all illustrations are detached, should `attachment` be omitted in `requirement.toml` while `set.attachment = []` is recorded in `log.toml`?
- **Assumption:** Yes.
- **Answered by:** `db15bba6-fb00-4691-89f7-c7be9137a32a:6b1c08de121c0dfd3b88e08008f727ca191f933302c2c35d2631448c1088fd58` and `baeeaf8a-c1d1-490e-843f-6b9e6f8064d8:8f8f03b5a13b6d355119ea59cdc914e339e7aa8fe85cac1633770ab1f32ed912` (matches assumption exactly).

### Q6. Setting a previously-set custom field back to its default — ANSWERED
- **Anchors:**
  - `00f3ba75-d437-42ab-af5b-6abcc25ae1eb:75f3afa152d601bf0ae329ad0cdae671240d35b9e5322c0d7d5332418d7531eb`
  - `08782314-2d4d-49cd-8019-bd7d3d1a9c94:5855c6720d73941a95c734adda67de016bfc9d794daf63bc4a6169fcda8bbb94`
  - `58a76c1b-b27b-4f21-a42b-9fb45a6eb320:5b47e1ae7c1f191722c182cd3528e8cd02d593a0e792f013e59642aebc058b8a`
- **Question:** When a requirement explicitly stores a non-default value for a custom field and `shall modify` sets it back to its default, does the field stay in the requirement with the default value?
- **Assumption:** Yes.
- **Answered by:** `b04886dd-1e99-4856-93c3-22096e1116c8:555479cb790f6286b6c6f8fc049c2de75cd3912d75f748a99922f2e18c67de16` (matches assumption exactly).

### Q7. Error code classification for structural/sorting violations in TOML files — ANSWERED
- **Anchors:**
  - `97148a22-9f95-4f20-99f5-7705ee50b68a:8b322676cd053f41f5fc49374375059bff74d1f760f967be6443244ae2007f69`
  - `6ec88cc5-42de-4bd1-83da-5727743ce3f6:f41ab2a0eb6d0ef75d0491b5183dce6541dbcce8a8cc4aff145475fc07f36091`
  - `c531dfa0-5187-489c-aab2-84818204f4b4:7dd8c0746c4a441341820cd9d4b5808ca1da271300a18e4aeccc73e863757d3b`
- **Question:** Which error code should be reported for structural/sorting violations without a dedicated error code?
- **Assumption:** Report `format`.
- **Answered by:** `00813cea-b293-46dd-ace9-b7649469d310:bea6eff5c705483bc34343853e2ad5c34afd412e61b4e5d67aad82fc0bba561d` (matches assumption exactly).

### Q8. Git hook mechanism for distinguishing `shall` commits from direct Git commits — ANSWERED
- **Anchors:**
  - `b69b853f-5fe9-4a0d-b840-cd2b8d0d45a1:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f`
- **Question:** How should the installed Git hooks allow commits and merges made by `shall` while rejecting direct Git commits/merges that touch Shall files?
- **Previous Assumption:** Used `SHALL_INTERNAL_GIT=1`.
- **Answered by:** `dbcce224-aec9-469f-9823-eedf6fd48de6:8d89471a479da6d9450db44252e92a86165ac3e921c0c0d2e7e503c0c41d9014` and `b69b853f-5fe9-4a0d-b840-cd2b8d0d45a1:642717f8f2f3fec2ed89a51f06620ca046e9412fdb515332e578f77ebfc4b22f`. Updated implementation to use `SHALL_COMMIT` (non-empty) and skip hook installation in Git submodules.

### Q9. `shall sync` interactive conflict editor file format — ANSWERED
- **Anchors:**
  - `3c02b325-4583-4464-a62a-0cc0f3a3f939:9f2bc92541fc416556e59028f3960551cabc75624b19959cabecd3df09ea9177`
  - `ee0d1129-6ba3-4687-9b45-5683e7f99117:7b2944e691476a63a944dd94d270989303b439f403e59c3ceaaa374daf547b1a`
  - `def799d0-73f6-40d3-bbab-b45c5964509c:210076123df9f5a8d0d929a8611f3f448f900afd93fb18c5cfab8a474f8ffb33`
- **Question:** What exact text syntax should the temporary conflict file use?
- **Assumption:** Section-based format with Git conflict markers.
- **Answered by:** `bf0d5c2b-2af1-4caf-bff2-fa43d4f6f526:7dee2ab5026d99250fb7c1bc7d11b68ae0e841efa706b43e47ccc0c8074d0080` (implementation-defined; assumption stands).

### Q10. `shall outdated` JSON fields `status` and `current` for `changed` vs `ended` — ANSWERED
- **Anchors:**
  - `162fde69-1b48-4df9-9e89-a86cf326d7a0:2a70625ff78b97845851cae018296fd946fd8d177e767a448a5460bf0670b019`
  - `5e108f43-928c-40f2-8e58-21faf3a89d33:79a5f37524cf01749ab40e9413fdff8f42b08192d22efbaa25edc8d623936704`
  - `56e9da24-761f-49ff-9849-291416e6ee46:f1907620dbc39e71cccd58c23c44a0b2bb166bb0727f56492462f51b61b59068`
- **Question:** In `shall outdated --json`, when should `current`, `status`, and `messages` be included?
- **Assumption:** Include `current` and `status` whenever the requirement exists in the compared state, and `messages` whenever `changed` applies.
- **Answered by:** `3aef482e-c619-402a-9b36-2bdc5b0af05d:aeced08ea90ad76e141e6512677c672085e137fe380e2b5dd4152542ac993762` (matches assumption exactly).

### Q11. `shall list --json` key `sync-needed` — ANSWERED
- **Anchors:**
  - `d9edeeb6-607b-46af-a40e-c1b3986fdaa5:5523c381a542a2ec5b4abde2b7e1a032615b5faf6aab6ea034a9d0cf70c9063c`
  - `e5396f2a-b85c-4733-b351-dfa12376a9de:3ef50d226ccbf74e97d03c7a2caed80795359c682c29647b7e600b63c1abf664`
- **Question:** Should read-only commands omit `sync-needed`?
- **Assumption:** Yes, only write commands and `shall check` emit `sync-needed`.
- **Answered by:** `cdd5a1b7-337d-4148-b01b-5e595fedce26:a1d8566c421544cd4e1f16a9216604fba5cac60bbfd7ec2b74c18d6ab71a99e6` (matches assumption exactly).

### Q12. `shall plumbing branch` read-only vs write behavior — ANSWERED
- **Anchors:**
  - `54a3da1e-1c14-4bd9-8eb3-f896f488cb7a:80ead8fc446d5c313b86588f7cc8b5db0e74fc26d364661b35bd8b527df1b86e`
  - `7344bf22-66ed-439b-9024-272560d83a4f:f880cde105ff08f792529b222eb82630afd741bc45c0660ed1e63e3dcbed17fa`
- **Question:** Is `shall plumbing branch` without `<name>` read-only?
- **Assumption:** Yes.
- **Answered by:** `54a3da1e-1c14-4bd9-8eb3-f896f488cb7a:80ead8fc446d5c313b86588f7cc8b5db0e74fc26d364661b35bd8b527df1b86e` (matches assumption exactly).
