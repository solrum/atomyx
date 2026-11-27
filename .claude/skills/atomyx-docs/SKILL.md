---
name: atomyx-docs
description: Rules for writing or editing any markdown file in Atomyx, including README files, AGENTS.md, docs/, .claude/docs/, skills and rules. Load before creating or changing a doc.
---

# Atomyx: documentation rules

## Purpose

Who reads this: a contributor or an AI agent about to create or edit a
markdown file anywhere in the repository.

What this skill does NOT cover: comments inside source code, which the
`atomyx-code-comments` skill covers.

Goal: a contributor or an agent who knows nothing about the repository
reads the docs and the code and contributes safely.

## TL;DR

- Every markdown file is in English.
- A doc describes the present. Git keeps the past.
- One file answers one question, declared in a Purpose section.
- Every path, command and symbol a doc names exists at commit time.
- Docs state contracts, not implementation.
- Rewrite a section in place. Never append dated updates.
- Proposals and ADRs are gitignored and stay out of reference docs.

## 1. English only

Every markdown file is written in English, including files under
`.claude/`, because contributors and downstream agents are not all
Vietnamese speakers. Chat with the owner may use another language.

## 2. Docs describe the present

Never narrate history in a reference doc. Banned:

- Plan markers: phase, batch, week, sprint, milestone numbers.
- Status markers: an emoji or symbol for pass or fail, "SHIPPED", "Exit
  criteria".
- Retirement narrative: "legacy X was retired", "pre-refactor", "old
  path", a refactor codename such as "observation-driven refactor",
  "sidecar split", "feature-api migration" or "DI migration".
- Review artifacts: "Finding #N", a decision log with many entries.

A decision worth keeping goes into an ADR, not a reference doc.

## 3. One file, one question

Each doc opens with a Purpose section that states who reads it, when,
and what it does not cover, with a pointer to the right file. If the
same fact appears in two files, one copy is deleted and replaced by a
relative link. The `.claude/docs` files answer these questions:

| File | Question |
|---|---|
| `architecture.md` | What contract is Atomyx built on, and why? |
| `repo-map.md` | Where do I find this? |
| `tools.md` | What does each MCP tool do and which core method does it call? |
| `development.md` | How do I build, test, and extend? |
| `pitfalls.md` | What traps does each subsystem have? |
| `ios.md`, `android.md` | How does each platform work, how is it set up, what are its quirks? |
| `android-device-setup.md` | How do I set up proxy, certificates and screen lock on an Android device? |

A new doc declares its question or is not created.

## 4. One type per doc

A doc is one of: explanation of why, reference of exact facts, how-to
steps for one task, or a tutorial from zero to running. Mixing types is
the main cause of bloat. Split a file that serves two.

## 5. Depth gradient

Shape every file as a Purpose paragraph, then a TL;DR that most readers
stop at, then detailed sections, then references. A reader who stops at
any tier still gets value.

## 6. Every reference is verifiable

Every path, command and API symbol a doc names must exist at commit
time. A rename updates the docs in the same change. CI runs
`scripts/lint-doc-paths.mjs` and `scripts/lint-banned-phrases.mjs` to
catch the common cases.

## 7. Contract, not implementation

A doc states what a caller can rely on: port interfaces, tool input and
output, wire shapes, invariants. How it is implemented, which class
delegates to which, and performance history belong in commit messages.

## 8. Update in place

When the system changes, rewrite the section that describes it. Never
append a dated update or a revision section.

## 9. Proposals and decisions

```
.claude/docs/               Reference, tracked
.claude/docs/proposals/     Unshipped design sketches, gitignored
.claude/docs/decisions/     ADRs, gitignored
```

When a proposal ships, rewrite it as reference and delete the proposal.
When it is cancelled, delete it. An ADR has Context, Decision and
Consequences sections, one decision per file.

## 10. Platform deep dives

`ios.md`, `android.md` and any new platform doc use these sections, in
150 to 250 lines: Purpose, Architecture, Command surface (port method,
wire command, runner handler), Setup and run, Platform-specific quirks
in present tense, Limitations, Extension points, References.

## 11. Writing style

- No emoji, including as a status marker.
- No em dash, en dash, semicolon or arrow joining two ideas. Use a
  connecting word.
- No plus sign, ampersand or slash standing in for a word.
- One idea per line. Break several ideas into a dash list.
- Hyphens in compound words and symbols in code stay legal.

## Self-check

1. Does every path in the file exist?
2. Any banned phrase or status marker?
3. Implementation detail instead of contract?
4. An appended section instead of a rewrite?
5. Does the file make sense without git log, chat or an ADR?
