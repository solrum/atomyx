---
name: atomyx-agent-surface
description: Rules for changing the MCP tool surface, MCP prompts, the default get_ui_tree output, device conditions, release artifacts, or anything that starts an agent process. Load before writing or reviewing such a change.
---

# Atomyx: agent surface, orchestration, and release rules

## Purpose

Who reads this: a contributor or an AI agent about to change the MCP
tool surface, add an MCP prompt, change what `get_ui_tree` returns by
default, add a device condition to the `Driver` port, write anything
that starts an AI agent process, or change how release artifacts are
built.

When to read it: before writing the change, because each rule below is
enforced by a gate that fails CI.

What this file does NOT cover:

- How to add a tool or a parameter step by step. See
  `.claude/docs/development.md` and `.claude/docs/tools.md`.
- The layer import graph inside `core/internal`. See
  `core/.go-arch-lint.yml` and `.claude/docs/architecture.md`.
- Comment and docs style. See the `atomyx-code-comments` and
  `atomyx-docs` skills.

## TL;DR

| Rule | Gate that fails CI |
|---|---|
| 1. The MCP surface grows by parameter, never by a new tool or prompt without an approved surface change | Tool and prompt schema goldens with no exclusions, and the surface change gate |
| 2. The default `get_ui_tree` output is frozen | A dedicated MCP corpus golden, locked by the surface change gate |
| 3. No MCP handler branches on the platform | The MCP platform branch gate |
| 4. Core never starts an AI agent process | The agent launch gate and the `os/exec` import restriction |
| 5. A device condition a platform cannot apply fails with a coded error | The condition capability registry test in the shared driver contract suite |
| 6. Every release artifact is signed where the platform allows, notarized for macOS, checksummed, and verified by the release workflow before it is published | The verify job of the release workflow and the release workflow shape gate |

Every gate has a probe violation that proves it fails. The probes are
listed with each rule.

---

## 1. The MCP surface grows by parameter

The MCP surface is the set of tool names, prompt names, and their input
schemas that `atomyx-mcp` advertises. Downstream agents choose between
tools by name and description alone, so an overlapping tool causes
measurable agent confusion, and a renamed or tightened parameter breaks
every agent prompt that used it.

Rules:

- A new intent is served by a new optional parameter on the existing
  tool that owns the closest intent. A new tool or a new prompt needs
  the owner's approval, recorded as a surface change.
- A new parameter is optional and additive. When it is absent, the tool
  behaves and answers exactly as before.
- Removing a parameter, renaming one, making one required, or narrowing
  its accepted values is a breaking change. It needs an ADR and a
  coordinated update of `docs/mcp-tools.md`.
- The surface carries exactly one prompt, `explore_app`. Its text is
  read from the embedded explorer agent file in `core/internal/skills`,
  so the methodology has one source.
- Every registered tool and prompt is part of the frozen schema. No
  tool is excluded from the tool schema golden.

Enforcement:

- The tool schema golden, `core/internal/conformance/goldens/mcp/tool-schema.json`,
  holds the name, description, and input schema of every registered
  tool. The MCP schema differential test in `core/internal/conformance`
  fails on any difference.
- A prompt schema golden next to it holds the name, description, and
  arguments of every registered prompt, diffed by its own test in the
  same package.
- The surface change gate, a root script run by the repo-wide CI job,
  compares the MCP goldens between the pull request base and head. The
  owner's approvals live in the append-only log
  `core/internal/conformance/goldens/mcp/surface-approvals.txt`, and the
  gate reads only the lines the range adds to it. A changed schema needs
  an added `change: <reason>` line. A new or removed tool or prompt name
  needs an added `add <name>: <reason>` line, which records the owner's
  approval. A line without a reason does not count. Regenerating goldens
  with `-update` therefore cannot pass CI on its own.

Probe violations:

- Register a tool named `probe_tool` in a scratch branch. The schema
  test fails. After `-update`, the surface change gate fails because no
  added `add probe_tool:` line is in the approval log.
- Add an optional parameter to `get_ui_tree` and regenerate the golden.
  The surface change gate fails until the range adds a `change:` line
  to the approval log.

## 2. The default get_ui_tree output is frozen

`get_ui_tree` is the observation tool every agent calls after each
action, so its default output is the contract agent prompts and token
budgets are built on.

Rules:

- New output modes, such as an interactive-only list, a compact
  encoding, or accessibility findings, are opt-in parameters. Without
  them the response is byte for byte the same as before.
- Changing the default output needs an ADR that records the token
  measurement behind the change.
- Shaping logic for any mode lives in `core/internal/orchestra`, next
  to the other tree projections. The tool handler only decodes the
  arguments, calls the projection, and returns its result.

Enforcement:

- A dedicated MCP corpus case calls `get_ui_tree` with no arguments
  against a fixture tree that holds a system overlay, a secure field,
  non-interactive containers, extension attributes, and nested
  elements. Its golden sits in `core/internal/conformance/goldens/mcp`.
- The surface change gate lists that golden as locked, so a changed
  default needs a `change:` line in the approval log as well as a
  regenerated golden.

Probe violation: make the flattening omit `depth` for root elements.
The corpus case fails. After `-update`, the surface change gate fails
without an approval line.

## 3. No MCP handler branches on the platform

A handler in `core/internal/mcp` never decides behavior from the
platform of the current device. When behavior must differ, the driver
adapter or the `device` package owns the difference, and the handler
calls one platform-neutral method.

Enforcement: the MCP platform branch gate, a root script run by the
repo-wide CI job, scans the non-test Go files of `core/internal/mcp`
for a comparison against a platform constant of the `device` or
`driver` package, a call to a `Platform()` method used in a condition,
and a platform name string literal in a comparison. It has no
allowlist.

Probe violation: add `if active.Platform == device.PlatformIOS` to any
tool handler. The gate fails and names the file and line.

## 4. Core never starts an AI agent process

Atomyx is the runtime that agents call. Starting, scheduling, or
supervising agent processes, such as running several headless agents
across devices or personas, is orchestration. It lives in recipe
templates under `examples/`, outside `core/`, so the runtime stays
usable without any agent installed and no agent vendor is bound into
the binary.

Rules:

- No Go package under `core/` starts an agent CLI or imports an agent
  vendor SDK.
- CLI commands may write configuration that an agent client reads, for
  example an MCP server list. Writing a file is not starting a process.
- Every external process core starts goes through
  `core/internal/process`, so the set of executables core runs has one
  owner.

Enforcement:

- The agent launch gate, a root script run by the repo-wide CI job,
  fails when a non-test Go file under `core/` holds a string literal
  that names a known agent CLI executable, or when `core/go.mod`
  requires a known agent vendor SDK module. The denylist lives in the
  script and grows when a new agent CLI becomes common.
- A `depguard` rule in `core/.golangci.yml` allows the `os/exec`
  import only in `core/internal/process` and the device gating helpers
  of `core/internal/driver/drivertest`. The lint step of
  `make -C core check` runs it.

Probe violations:

- Add a call that runs `claude` with `-p` through the process package
  in `core/internal/cli`. The agent launch gate fails.
- Import `os/exec` in `core/internal/cli`. The lint gate fails.

## 5. A device condition a platform cannot apply fails with a coded error

A device condition is a setting the runtime applies to the device
before or during a test, such as location, orientation, permissions,
appearance, locale, text size, or network shaping. Personas are named
sets of conditions. A condition that silently does nothing on one
platform makes a test pass for the wrong reason.

Rules:

- Each condition has a capability flag on `driver.Capabilities` whose
  name starts with `CanSet`.
- When the flag is false, the setter fails with a coded error whose
  code names the condition and ends in `_UNSUPPORTED`, and it touches
  nothing on the device.
- When the flag is true, an out-of-range value fails with
  `INVALID_ARGUMENT` before any device round trip.
- The difference between platforms lives in the driver adapters. The
  MCP layer, the runner, and `orchestra` pass the error through
  unchanged.

Enforcement:

- The shared driver contract suite in `core/internal/driver/drivertest`
  keeps a registry of condition cases keyed by capability field name.
  A registry test reflects over `driver.Capabilities` and fails when a
  `CanSet` field has no registered case.
- Each registered case asserts the unsupported and invalid argument
  split above. The in-memory driver runs every case in
  `make -C core check`, with the flag both true and false, so no device
  is needed for the gate.

Probe violation: add a `CanSetAppearance` field to `driver.Capabilities`
without a registered case. The registry test fails and names the field.

## 6. Release artifacts are signed, notarized, checksummed, and verified

A release publishes the macOS and Linux builds of the CLI and the MCP
server, the Android agent APK, and the prebuilt iOS Simulator runner.
A user installs them without building, so the artifact itself must
prove where it came from.

Rules:

- macOS binaries are signed with the owner's Developer ID Application
  identity and the hardened runtime, and notarized by Apple before
  publication.
- The Android agent APK is signed with one release key that does not
  change between releases, because Android refuses to update an app
  signed with a different key.
- Every published file is listed in one checksum file published with
  the release.
- The release workflow verifies its own artifacts in a job that the
  publish job depends on. The verify job checks the code signature and
  the Developer ID authority of each macOS binary, the notarization
  status, the APK signature, and every checksum. A failed check stops
  the release before anything is published.
- Signing material is read only from repository secrets. No key,
  certificate, or password is committed.

Enforcement:

- The verify job of the release workflow runs the checks above on the
  exact files the publish job uploads.
- The release workflow shape gate, a root script run by the repo-wide
  CI job, parses the release workflow and fails when the verify job is
  missing, when the publish job does not depend on it, or when a
  required verification command is absent. Its self-test runs it
  against fixture workflows with each check removed.
- The secret scan in CI covers committed signing material.

Probe violations:

- Delete the notarization status check from the verify job. The shape
  gate fails.
- Run the release workflow in dry-run mode with an ad hoc signature.
  The verify job fails on the Developer ID authority check, and the
  publish job does not run.

---

## Pre-commit self-check

1. Does the change add a tool or prompt name? Then it carries a
   `add <name>:` line in the approval log and the owner approved it.
2. Does the change alter any MCP schema or the default `get_ui_tree`
   output? Then it adds a `change:` line to the approval log, and a
   default change has an ADR.
3. Does any handler in `core/internal/mcp` compare against a platform?
   Move the difference into the adapter.
4. Does any code under `core/` start an agent or import `os/exec`
   outside the process package? Move it to a recipe under `examples/`.
5. Does a new `CanSet` capability have its registered contract case?
6. Does the release workflow still verify every artifact before
   publishing?

## References

- `.claude/docs/tools.md` for the tool invariants and the handler
  boundary.
- `.claude/docs/development.md` for the conformance golden workflow.
- `core/internal/conformance/goldens/mcp/tool-schema.json` for the
  frozen tool schema.
