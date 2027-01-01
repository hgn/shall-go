# Changes

What users notice. Everything else is in the history of the repository. The section of a version
becomes the text of its release.

## 0.2.0

**Added**

- Assumptions: things that have to be true but that the project cannot control. A new repository
  has the label `assumption` and a term that explains it, and `shall prime` tells agents how to use
  them and that they are never built. If one turns out to be wrong, `shall` names what depends on
  it. Nobody has to use assumptions: remove the label and the term, and `shall prime` does not
  mention them. An existing repository gets them with `shall label add assumption` and
  `shall term add assumption`.
- `shall skill` helps to find what is missing when a project begins: goal, boundary, the qualities
  that matter most, constraints and assumptions. It works without a new `shall skill install`. To
  get the new description for agents as well, delete the two installed files first.

## 0.1.5

**Fixed**

- Ctrl-C at the very moment in which a command starts to write no longer leaves a half written
  change. Before, this happened rarely, and `shall recover` was needed.
- A command that was started with `nohup` or in the background of a script no longer stops because
  of a Ctrl-C that is not meant for it.

## 0.1.4

**New**

- `shall skill` prints rules for writing and reviewing requirements, made for AI agents and useful
  for people. `shall prime` tells agents to read them before they write a requirement.
- `shall skill install` lets agents in your project find these rules on their own. It writes a small
  file to `.agents/skills` and `.claude/skills`, which only refers to `shall skill`.

**Fixed**

- If the log of a requirement cannot be read and there is no date of its last change, `modified` is
  left out and `omitted` names it. Before, the output had the date `0001-01-01T00:00:00Z`.

## 0.1.3

**Fixed**

- `shall recover --history` fails if terms of a merged branch would still be missing. Before, it
  reported success and left a history that `shall check --history` refuses.

## 0.1.2

**Fixed**

- A merge keeps the lines that both sides added to `.gitattributes`. Before, those of the other
  side were lost.
- `shall list`, `shall show` and `shall check` no longer wait while a commit hook is slow or Git
  asks for a passphrase in the same directory.
- An error about the order of `shall.index` and the notice about a repaired history name the
  requirements they are about, so `shall list` and `shall show` report them as well.
- If the log of a requirement cannot be read, the output says that it was left out.
- `shall plumbing fetch` also reports a commit of a partner that only a snapshot names and that
  cannot be fetched.

## 0.1.1

**Fixed**

- `shall sync` starts over as often as necessary if others send their changes at the same moment.
  Before, most of them got an error.
- Nothing can be written while no branch is checked out, as it is usual in a Git submodule. Before,
  such a change could disappear with the next `git submodule update`.
- Commands that only read never see a change that is half written, and do not wait for the network.
- Branches that were merged in both directions no longer report conflicts where only one side
  changed something.
- After a merge, a snapshot no longer shows versions that did not belong to it.
- `shall sync --theirs` works if only your own side has a value for a custom field with a default.
- IDs inside of messages start with `req-`, too.

**Changed**

- `shall plumbing fetch` fails and names the partner if a partner stays incomplete.

## 0.1.0

The first release, for Linux (x86 and ARM), macOS (ARM) and Windows (x86).
