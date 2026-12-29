# Open Questions

What the requirements do not say, or not clearly enough. An answered question is removed, the answer
is in the requirements.

## `modified` of a requirement whose log cannot be read

`ywmmxzhqwjyjpkyq` says that a requirement in JSON always has `modified`, and `kvqqvvrtrqgwpyxh` that
it is the date of the head of the log. If `log.toml` is damaged, the program takes the date of its
last entry. No requirement says what to output if the file is no TOML any more or that entry has no
date. The program outputs `0001-01-01T00:00:00Z` then, which is a made-up date.

## The current version in `versions`

`jmnxkjzjjjgmhxtw` says that `versions` has a file for every version of the log except the current
one. If a conflict is decided for a version that an earlier entry names as well, the program keeps
the file of that version, although it is the current one. `shall check` accepts it and nothing is
lost, but it is not said whether the file may be there.
