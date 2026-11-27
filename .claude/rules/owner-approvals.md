# Atomyx: changes that need the owner's approval

## Purpose

Who reads this: every session and every agent, before acting on a
request. It lists the changes no agent makes on its own judgment, so a
session that only plans and delegates knows when to stop and ask.

What this file does NOT cover: how to make those changes. The coding
skills under `.claude/skills/` hold the rules for that.

## Ask the owner first

- Adding, removing or renaming an MCP tool or prompt. The approval is
  recorded as an `add <name>: <reason>` line appended to
  `core/internal/conformance/goldens/mcp/surface-approvals.txt`, which the
  surface change gate reads.
- Changing an MCP input schema, or the default `get_ui_tree` output.
  The approval is recorded as a `change: <reason>` line appended to the
  same file.
- A breaking change to a cross-module contract, a wire format, an
  on-disk format or a validation schema. It also needs an ADR.
- Replacing or adding an iOS bridge, or any change to iOS code.
- Anything irreversible or shared: rewriting history, force pushing,
  pushing at all, deleting branches, tags, releases or remote state.
- Touching signing material, secrets, or anything listed as private in
  `public-repo.md`.

## Delegate coding to the matching agent

Code and docs changes go to the subagents in `.claude/agents/`, which
load the coding skills they need:

| Work | Agent |
|---|---|
| Go runtime, Android agent or iOS agent code, scripts and CI gates | `core-engineer` |
| Markdown docs, skills and rules | `docs-writer` |
| Review of a change, read-only | `code-reviewer` |

A session that edits code itself loads the matching skill first.
