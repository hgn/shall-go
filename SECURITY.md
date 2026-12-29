# Security

Please report a vulnerability in private, not as an issue: use
[Report a vulnerability](https://github.com/hgn/shall-go/security/advisories/new) on GitHub. You get
an answer within a week, and we agree on when the problem becomes public.

Only the latest release gets fixes.

`shall` works on repositories that others can change. These are the problems we care about most:

- a repository, an origin or a partner that makes `shall` run a command or write outside of the
  repository
- a change to stored requirements that `shall check --history` does not notice
- a requirement whose text does something other than being shown, for example in a terminal or on the
  page of `shall graph`

Every archive of a release says which commit it was built from. Check it with
`gh attestation verify <archive> --repo hgn/shall-go`.
