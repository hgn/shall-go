# Open Questions

All 28 groups (482 active requirements as of snapshot `build-5`, commit `4531e8652a267e77274394bbfaec0837719835aa`) and all 37 attachments have been read.

## `modified` of a requirement whose log cannot be read

`ywmmxzhqwjyjpkyq` says that a requirement in JSON always has `modified`, and `kvqqvvrtrqgwpyxh` that
it is the date of the head of the log. If `log.toml` is damaged, the program takes the date of its
last entry. No requirement says what to output if the file is no TOML any more or that entry has no
date. The program outputs `0001-01-01T00:00:00Z` then, which is a made-up date.
