# Writing requirements

shall prime explains the commands. This text says what a good requirement is and how to get there.

## The question that decides

**Which observation would prove that the requirement is violated?**

Answer it with a concrete situation and the wrong result. If you cannot, the text is not finished:
a number, a condition or the visible behavior is missing. Ask a person for it.

## Who reads it

A person who is unsure asks. An AI agent mostly guesses, says nothing about it, and the next agent
guesses differently. So a requirement has to work without anybody who explains it:

- **Nothing is obvious.** What is not written is invented by somebody. Write the condition, the
  limit and the error case, or name them as open.
- **It is read alone.** Agents find single requirements with a search. No "as above", "it" or "the
  same applies". Name the thing, and link what belongs together.
- **One word for one thing.** Another word looks like another thing. Use the terms of the glossary
  exactly.
- **Say what happens instead.** "If the file is damaged, the import stops and names the line" is
  better than "damaged files are not imported". Prohibitions are fine if the violation can be seen.
- **An example is not the rule.** Agents like to build exactly the example. Write the general rule
  first and mark the example as one.
- **The reason decides the cases nobody thought of.** Without it, an agent satisfies the words or
  the test and misses the purpose. Put it into the rationale.
- **Fewer is better.** The more rules, the more of them get lost. Leave out what nobody would miss,
  and what another requirement already says.

## Know your own weaknesses

If you are an AI agent, these mistakes are likely:

- **Invented numbers.** Every limit, unit and behavior comes from a person or a source. If you
  propose one, mark it as a proposal and ask. Never put it into the text as if it was decided.
- **Silent decisions.** If a wish contradicts a requirement or can be understood in two ways, say so
  before you write anything. Do not choose a side.
- **The code as the truth.** What a program does today may be a bug. Ask whether it is wanted.
- **Too much.** One wish does not need ten requirements. Do not add what nobody asked for, ask
  whether it is missing.

## What is missing?

Ask this when a project or a larger part of it begins, or when a person wants to know whether
something is missing. Not for a single wish.

Look first what the requirements already answer. Ask a person only about the rest, one question at
a time, the most important one first.

| Question | Answered when |
|---|---|
| **Goal:** who needs it, and what is better for them afterwards? | It can be checked later whether the goal was reached. |
| **Boundary:** what does it deliberately not do? | For a new wish, it is clear whether it belongs to it. |
| **Qualities:** which three to five matter most, such as speed, safety or privacy, and which one wins? | Each has a situation and a measurable result. |
| **Constraints:** what is already fixed, by law, a contract, a platform or the company? | It is known who fixed it. |
| **Assumptions:** what has to be true that the project cannot control? Name what you noticed and let the person confirm it. | It is known what no longer holds if it is wrong. |

- The questions find gaps. They are not a form, and "does not matter here" is a good answer.
- They come in addition to the questions about error cases and limits, not instead of them.
- An assumption becomes a requirement with the label `assumption`, if the repository has this label.
  Otherwise write it into the rationale of the requirements that rely on it. If it may fail in daily
  use, ask what has to happen then: that is a requirement of its own.
- Write down only what a person answered. Never fill a gap with a guess.

## Before you write

1. `shall term --json`: the words of the project.
2. `shall list --all --json`: does it exist, was it rejected, does it contradict something? Change
   the existing requirement instead of adding a second one. Do not propose a rejected one again
   without a new reason.
3. Rules of the project for writing requirements win over this text.

## One requirement

| Check | Wrong | Better |
|---|---|---|
| Testable | The export is fast. | An export of 10 000 rows takes at most 2 s on the reference device. |
| One statement: can one half hold and the other not? | The door locks and the light goes off. | two requirements |
| One meaning: could two people build different things? | The user is informed if it fails. | If the upload fails, the page shows the reason that the server gave. |
| When does it hold? | The pump stops. | If the level falls below 5 cm, the pump stops within 1 s. |
| Who or what does it? | The data is deleted. | The server deletes the data. |
| What, not how | Sessions are kept in a Redis hash. | A session survives a restart of the server. |

- These words hide a missing decision: fast, easy, appropriate, sufficient, robust, flexible,
  usually, if possible, as needed, and so on, support, handle.
- A number has a unit, and it is clear whether the limit itself is allowed and where it is measured.
- Patterns: "When <event>, <system> <response>." "While <state>, ..." "If <unwanted case>, ..." A
  rule that always holds needs no condition.
- A how is right if it is the decision itself, such as a format or a protocol that others depend on.

## Together with the others

- **Error case:** what happens if the input is missing, wrong or too large, or nobody answers?
- **Limits:** none, one, the most, two at the same moment.
- **Contradiction:** can all requirements in force hold at the same time?
- **Links:** what does it make more concrete (`refines`), without what is it void (`depends-on`)?
- A goal may be too general to test if requirements that refine it can be tested.

## Review

Read like somebody who has to test it and cannot ask.

- Report only what would lead to a wrong or different result, not what could sound nicer. Most
  requirements deserve no finding.
- Look first whether another requirement, a term or the rationale answers it.
- Name the anchor, what is wrong, and a better text. If a decision is missing, ask the question
  instead.

## Handing it over

A new requirement is a `draft`. While something is open, write it into the rationale as "Open: ...",
otherwise it is lost with the conversation. Show the person the text, the observation that would
violate it, and the open questions. Only a person decides that it becomes `active`.
