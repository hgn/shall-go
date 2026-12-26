# Instructions for AI agents

Build the command `shall` in Go in this repository. `requirements/` contains the requirements, as a
Git submodule. They are the only source for what the program has to do.

1. Run `shall prime` in `requirements/` before anything else, and again whenever its text is no
   longer in your context, for example after a summary. The program `shall` is installed.
2. Read the goals (`hlr`) and decisions (`adr`) first, then the rules (`llr`) group by group.
   Look at the attachments: they contain JSON Schemas and examples with real hashes.
3. Build what is `active`, and nothing that no requirement asks for.
4. Never change anything in `requirements/`.
5. Do not look at the source code or the specification of any other implementation of Shall, in
   particular not at github.com/hgn/shall. Do not run the installed `shall` to find out how
   something should behave. Use it only to read the requirements.
6. If something is missing, unclear or contradictory, write it to `questions.md`: the anchors of the
   requirements concerned, the question, and the assumption you continue with. Never fill a gap
   silently. These questions are as valuable as the code.
7. Every test names the anchors `<id>:<version>` of the requirements it checks, in full. When the
   requirements move to a newer commit, `shall outdated` shows which tests to look at again.

The module path is `github.com/hgn/shall-go`, the command is `cmd/shall`.
