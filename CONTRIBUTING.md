# Contributing

Thank you for helping. Bug reports, questions and pull requests are all welcome, and you do not have
to ask before you start with a small fix. If it is something bigger, please open an issue first.

## Where does it belong?

| You want to | Go to |
|---|---|
| report that the program does something wrong | [issues](https://github.com/hgn/shall-go/issues) here |
| change what `shall` does, or add something | [issues of shall-requirements](https://github.com/hgn/shall-requirements/issues) |
| add a test that every implementation has to pass | [shall-tests](https://github.com/hgn/shall-tests) |
| report a vulnerability | in private, see [SECURITY.md](SECURITY.md) |

This program does what the [requirements](https://github.com/hgn/shall-requirements) say, and nothing
else. So new behavior needs a requirement before it needs code. A pull request that adds an option
which no requirement asks for cannot be merged, however good it is.

A bug report helps most with the output of `shall --version`, the commands that lead to the problem,
what you got and what you expected.

## Change the code

You need Git, Go (the version in [go.mod](go.mod)), Python 3.11 or newer and `make`.

```
git clone --recurse-submodules https://github.com/hgn/shall-go.git
cd shall-go
make build
make check
```

`make check` runs what the CI runs on Linux, `make help` lists the single steps. `make hooks` checks
the formatting before every commit and runs the unit tests before every push. To switch that off
again: `git config --unset core.hooksPath`. A few rules:

- **A bug fix starts with a test that fails.** If the bug can be seen on the command line or in the
  files of a repository, a case in [shall-tests](https://github.com/hgn/shall-tests) is best, since
  other implementations profit from it as well.
- **Tests name the requirements they check**, with ID and version: `<id>:<version>`. Then
  `shall outdated` finds them when a requirement changes. `make coverage.md` updates the
  [overview](coverage.md).
- **Is a requirement unclear?** Do not guess. Ask in an issue or add it to
  [questions.md](questions.md).
- **No linter rule is turned off and no limit is lowered** to get to green.
- **What users notice** gets a line in [CHANGELOG.md](CHANGELOG.md).

[progress.md](progress.md) shows where things are in the code, [RELEASING.md](RELEASING.md) how a
release is made.

## Commits and pull requests

One commit does one thing. The subject says where and what, the text below says why:

```
recover: notice lost terms with the rule of the history check

recover had a rule of its own for whether the result is sound, and it
did not know about terms. So it reported success and left a history that
check --history refuses. Now both use the same one.

Signed-off-by: Your Name <you@example.org>
```

`git commit -s` adds the last line. With it you confirm the [Developer Certificate of
Origin](https://developercertificate.org): you wrote the change or may pass it on, under the
[license](LICENSE) of this repository.

The CI has to be green on all systems. Its summary shows which of your changed lines no test reaches.

## With an AI agent

Gladly, most of this program was written by one. [AGENTS.md](AGENTS.md) has the instructions for it.
You are the author of what you send: read it, understand it, and be able to answer questions about
it.
