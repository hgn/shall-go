# Open Questions

All 28 groups (482 active requirements as of snapshot `build-5`, commit `4531e8652a267e77274394bbfaec0837719835aa`) and all 37 attachments have been read.

## Partners that only snapshots use in `shall plumbing fetch`

`wqqrtnsgmmphzjqj` says that fetch fails "if a partner cannot be fetched, or a commit at which the
checked-out state uses a partner is still missing afterwards". It is open whether "a partner" in the
first half includes a repository that only a snapshot still names, which fetch gets as well. The
program reports such a partner with the notice remote-unreachable and succeeds, because a partner
that was removed long ago and no longer exists would otherwise make every fetch fail.

## `.gitattributes` in a merge

`nkzyqmhzgvjkmznm` makes `.gitattributes` a Shall file, so Git does not merge it, and no
requirement says how shall does. The program keeps the file of the current branch. Lines that only
the other branch has are lost. They can only differ if somebody committed the file with Git
directly.
