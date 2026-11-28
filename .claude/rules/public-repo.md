# Atomyx: public repository privacy rule

## Purpose

Who reads this: a contributor or an AI agent about to commit, write a
commit message, add a test fixture, or push.

When to read it: before putting a device id, a signing detail, a team
id, or an email address anywhere in a tracked file or a commit. The
repository solrum/atomyx is public, so anything pushed is visible to
everyone and cannot be recalled.

What this file does NOT cover:

- Secrets such as tokens and keys. The secret scan in CI covers them.
- Release signing material. See the `atomyx-agent-surface` skill in
  `.claude/skills/`.

## TL;DR

- Real device ids, signing identities, team ids, bundle ids of private
  apps, and personal emails never appear in a tracked file, a commit
  message, or a commit identity.
- Real values live in the ignored `platforms/ios-agent/device.env`, in
  `ATOMYX_*` environment variables, or in `.git/info/private-denylist`.
- A pre-push hook blocks the push locally. CI blocks pattern matches
  again, so the hook is not the only gate.
- Tests use synthetic values. A synthetic value that looks real goes
  in `scripts/private-info-allowlist.txt` with a reason.

## What counts as private

- A physical iPhone UDID, in the `0000XXXX-` form with 16 hex digits
  or the legacy 40 hex digit form.
- An Android device serial of a real device.
- An Apple signing identity such as the Apple Development name with
  its team id in parentheses.
- An Apple team id, the 10 character value used for
  `DEVELOPMENT_TEAM`, `DEV_TEAM`, and `ATOMYX_DEV_TEAM`.
- A provisioning profile specifier or bundle id that names a private
  app.
- A personal email address, including the author or committer email of
  a commit. The allowed commit identities are the owner's two
  addresses built into `scripts/check-private-info.sh`, the
  repo-local one and the Solrum one. Contributors never change the
  repo-local git identity.
- Any name or value the owner lists in the local denylist.

## Where real values may live

- `platforms/ios-agent/device.env`, which git ignores. Read it key by
  key, never source it, because a value may contain spaces.
- Environment variables `ATOMYX_DEV_TEAM`, `ATOMYX_BUNDLE_ID`, and
  `ATOMYX_PROVISIONING_PROFILE_SPECIFIER`.
- `.git/info/private-denylist`, one value per line, never committed.
  Use it for names and emails that no pattern can recognize.

## Enforcement

- The pre-push hook `scripts/hooks/pre-push` runs
  `scripts/check-private-info.sh` over the commits being pushed. It
  reports the commit, file, line, and a masked value, then blocks the
  push. `make hooks` installs it.
- The same script runs in CI with `--ci`, which runs the pattern
  detectors only, because CI holds no local values. A pattern match
  fails CI even when the hook was skipped with `--no-verify`.
- When a push rewrites history, CI scans the whole history reachable
  from the pushed commit instead of the pushed range.
- Exact local values are checked only by the hook. They cannot be
  checked in CI, so keep the hook installed.
- `scripts/check-private-info-test.sh` proves the guard against a
  fixture repository and a real push to a local bare remote.

## Allowlist policy

`scripts/private-info-allowlist.txt` holds synthetic values only. Each
line has the value, then a hash sign and a reason that says why the
value is not real. An entry without a reason makes the guard fail. A
real value is never allowlisted. When a test needs a value that looks
real, prefer an obvious counting pattern, and add it to the allowlist.

## If a real value was committed

Remove it from the file, then rewrite the unpushed commits that
contain it, because a later commit that deletes the value leaves it in
history and the guard scans every commit in the range. Never push
first and clean up afterwards.
