---
name: atomyx-code-comments
description: Rules for writing or editing code comments, doc comments, log lines, error messages and tool descriptions in Atomyx Go, Kotlin, Swift and YAML. Load before adding or changing any comment or user-facing string.
---

# Atomyx: code comment rules

## Purpose

Who reads this: a contributor or an AI agent about to write or edit a
comment, a doc comment, a log line, an error message, or an MCP tool
description in Go, Kotlin, Swift or YAML.

What this skill does NOT cover: markdown documentation, which the
`atomyx-docs` skill covers.

Goal: a reader who opens one file today understands every comment in
it without git history, design documents or a chat archive.

## TL;DR

- Write no comment unless the reason behind the code is not obvious.
- A comment states WHY: an invariant, a hidden constraint, a trade-off,
  or a platform workaround. Never WHAT the code does.
- A comment is self-contained. It never names a milestone, a rule file,
  an ADR, a proposal, a retired path or an old component.
- A comment describes the present. It never narrates the change that
  introduced it.
- One doc comment per symbol, and it states the contract.
- User-facing strings never name internal classes, the bridge protocol,
  or one platform in a cross-platform surface.

## 1. Default to no comment

Do not write a comment that says what the code does, who calls it, when
or by whom it was added, or that it is simple. Well-named identifiers,
the call graph and `git blame` answer those. If deleting a comment would
not confuse a future reader, delete it.

## 2. Comments are self-contained

Never reference:

- Plan concepts such as a batch, a phase, a sprint or a milestone.
- Process documents: ADR numbers, rule files by path or section,
  proposals. State the constraint itself, inline, every time.
- Retired files, retired symbols, or what the current code replaced.
- Past refactors by codename, for example "observation-driven
  refactor", "sidecar split", "feature-api migration".
- A brand other than Atomyx in a user-facing string.
- History: "this used to", "originally", "the old path".

A sibling file in the same module may be referenced by relative path.

## 3. Describe WHY, not WHAT

Good comments state:

- An invariant the code relies on, for example that the caller holds a
  lock because the map is mutated in place.
- A hidden constraint from the platform, the protocol or the hardware.
- A non-obvious trade-off, for example that the smallest match wins so
  an ancestor does not shadow the target.
- A workaround for a platform bug, naming the platform version and the
  symptom, never a ticket number.

## 4. Name meaningful numbers

A number with meaning, such as a timeout, a retry budget, a poll
interval or a cap, becomes a named constant. The name carries the
intent, so no comment is needed.

## 5. Platform notes as a list

When behavior differs per platform in a way the caller must know, add a
`Platform notes` block with one bullet per platform in parallel
phrasing. List only platforms whose behavior differs:

- Native Android, through the accessibility service.
- Native iOS, through XCUITest.
- Flutter semantics, on both platforms.
- React Native or Jetpack Compose, when first observed.

A version-specific quirk may name the version, for example "iOS 15 and
later expose this through", because the quirk outlives the version.

## 6. One doc comment per symbol, stating the contract

Never leave two doc blocks on one symbol, because documentation tools
keep the first and drop the rest. A doc comment states what the symbol
does at the level of its signature, its preconditions, its guarantees,
and its error behavior. Implementation notes go next to the lines they
describe, in the body.

## 7. Never narrate the diff

A comment never says "removed the X check", "now uses polling", "after
the refactor" or "no longer used". The diff is in git.

## 8. No commented-out code

Delete dead code. Git keeps it. The one exception is sample usage
inside a doc comment.

## 9. User-facing strings

Error messages, log lines and tool descriptions are product surface and
follow every rule above. In addition:

- Never name internal classes such as `Orchestra`, `Finder`,
  `ScrollController` or adapter types.
- Never name the bridge protocol or a port.
- Never say "On iOS" or "On Android" in a cross-platform tool surface.
  Abstract the behavior, and document the difference on the driver
  adapter instead.

## 10. Writing style

- No emoji, including as a status marker. Write the word.
- No em dash, en dash, semicolon or arrow joining two ideas. Use a
  connecting word such as because, so, but, then.
- No plus sign, ampersand or slash standing in for a word.
- One idea per line. Break several ideas into a dash list.
- Hyphens inside compound words and symbols inside code stay legal.

## Self-check

1. Could this comment be deleted without making the code harder to
   understand? Delete it.
2. Does it answer WHY?
3. Does it make sense with no git log, plan or chat?
4. Does it describe the present, not the diff?
5. Does it depend on a name that could move without the comment
   noticing?
