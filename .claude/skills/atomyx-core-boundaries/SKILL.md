---
name: atomyx-core-boundaries
description: Runtime boundary rules for changing Go code under core/, the Android agent or the iOS agent. Covers handler orchestration, the Driver port, platform adapters, package direction, Android node caching, the iOS host app and the iOS bridge. Load before writing or reviewing such code.
---

# Atomyx: runtime boundary rules

## Purpose

Who reads this: a contributor or an AI agent about to change the Go
runtime under `core/`, the Android agent under
`platforms/android-agent`, or the iOS agent under `platforms/ios-agent`.

When to read it: before writing the change. Each rule exists because
breaking it reintroduced a bug the team had already fixed.

What this file does NOT cover:

- The MCP tool surface, prompts, device conditions, agent processes and
  release artifacts. See the `atomyx-agent-surface` skill.
- How the runtime is built and why. See `.claude/docs/architecture.md`.
- Platform traps in depth. See `.claude/docs/pitfalls.md`.

## TL;DR

| Rule | Enforcement |
|---|---|
| 1. An MCP handler orchestrates, it never holds behavior | MCP driver call gate, review |
| 2. Capabilities go through the `Driver` port, with platform-neutral names | Driver port naming gate |
| 3. Platform differences live in the driver adapters | MCP platform branch gate, see `agent-surface.md` |
| 4. Packages depend one way only | `go-arch-lint` in `make -C core check` |
| 5. Android never keeps an accessibility node across calls | Android node cache gate |
| 6. The iOS app never runs a server | iOS host server gate |
| 7. The iOS bridge stays a Swift XCUITest runner unless the owner reopens it | Review, owner approval |
| 8. A new variant is a new file | Review |
| 9. Unit-testable code never needs a device | Conformance suite on the in-memory driver |

Gate scripts live in `scripts/` and run in the repo-wide CI job.

---

## 1. An MCP handler orchestrates, it never holds behavior

A tool handler decodes its arguments, calls one or more `Orchestra`
methods, or the runner for `run_script`, and shapes the result. It
never calls a `Driver` method itself and never holds business logic,
even a few lines of it.

Why: the CLI reaches the same behavior without the MCP server, so the
behavior must live where both can call it. Logic in a handler is
untested by the shared suites and drifts from the CLI.

How to apply: when a handler needs new behavior, add a method to
`Orchestra` or the runner and call it.

Enforcement: the MCP driver call gate fails when a handler calls a
`Driver` method directly. Inline logic that does not touch the driver
is caught in review.

## 2. Capabilities go through the Driver port, with platform-neutral names

Every device capability is a method on the `Driver` port, and a
platform that cannot provide it reports so through `Capabilities` or a
coded error. Port method names and capability fields never name a
platform or a platform's native concept.

Why: the downstream agent must never know which platform it drives. A
platform word on the port leaks into every layer above it.

Enforcement: the driver port naming gate.

## 3. Platform differences live in the driver adapters

When behavior must differ per platform, the Android adapter, the iOS
adapter, or the device package owns the difference. MCP handlers, the
runner and `Orchestra` call one platform-neutral method.

Enforcement: the MCP platform branch gate, described in
`agent-surface.md`.

## 4. Packages depend one way only

The packages under `core/internal` form an acyclic graph declared in
`core/.go-arch-lint.yml`. The driver port never imports the layers
above it, and one platform driver never imports another.

Why: a cycle or a cross-platform import couples adapters that must
change independently.

How to apply: when a new import is rejected, move the shared piece down
into a package both sides may depend on. Do not widen the declared
graph to make the import pass without an architecture review.

Enforcement: `go-arch-lint`, run by `make -C core check`.

## 5. Android never keeps an accessibility node across calls

The Android agent captures what it needs from a node, such as bounds,
text and identifiers, at dump time. An action resolves a fresh node.

Why: node references go stale as soon as the view tree changes, for
example when the keyboard appears, and a stale node acts on the wrong
element or throws.

Enforcement: the Android node cache gate fails on a property, field or
collection that holds a node.

## 6. The iOS app never runs a server

The iOS control plane runs inside the XCUITest runner process, not in
the host app. The host app never opens a listening socket or an HTTP
server.

Why: iOS suspends an app process soon after it leaves the foreground,
so a server in the app stops answering. The runner process is not
subject to that.

Enforcement: the iOS host server gate.

## 7. The iOS bridge stays a Swift XCUITest runner

The iOS bridge is a Swift XCUITest runner reached over TCP. Replacing
or adding a bridge needs the owner's explicit direction and an ADR.

Why: a different bridge rewrites the whole iOS transport layer and its
trust, signing and provisioning setup.

Enforcement: review. No tool can judge a strategy change, so a change
to the iOS transport needs the owner's approval before it lands.

## 8. A new variant is a new file

Step handlers, driver implementers, selector filters and wait
primitives use the strategy or registry pattern. Adding a variant adds
a file and a registration, and does not edit a switch in a shared file.

Enforcement: review.

## 9. Unit-testable code never needs a device

The in-memory driver implements the `Driver` port, and the conformance
suite runs the same behavior against every implementer. Logic is tested
against the in-memory driver. Only adapter behavior needs a device.

Enforcement: the conformance suite and the shared driver contract suite
run in `make -C core check` with no device attached.

---

## Pre-commit self-check

1. Does a handler gain logic or a direct driver call? Move it into
   `Orchestra` or the runner.
2. Does a port method or capability name mention a platform? Rename it.
3. Does a caller above the adapters branch on the platform? Move the
   branch into the adapter.
4. Did `go-arch-lint` reject an import? Move the shared piece down.
5. Does Android code store a node? Store the captured data instead.
6. Does the iOS host app listen on a socket? Move it into the runner.
7. Does the change alter the iOS bridge? Get the owner's approval first.
