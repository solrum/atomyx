# Atomyx: known limitations

## Purpose

For a script author or an agent operator who hit an unexpected
result and wants to know whether it is a known issue before digging
further. Answers one question: what does Atomyx currently not do, or
do wrongly, that a user can hit, and how do you work around it.

This doc does not cover expected behavior. For what a tool or a
script command is supposed to do, read `mcp-tools.md` or
`yml-script-reference.md` instead. Each item below states the
symptom, where it applies, and a workaround verified against the
current code or docs.

## Summary

- [Obscurement check can flag a dialog's backdrop as blocking the dialog's own button](#obscurement-check-can-flag-a-dialogs-backdrop-as-blocking-the-dialogs-own-button)
- [Typing can fail on the iOS Simulator when a field never reports focus or a keyboard](#typing-can-fail-on-the-ios-simulator-when-a-field-never-reports-focus-or-a-keyboard)
- [A misplaced otherwise in a handle step is silently ignored](#a-misplaced-otherwise-in-a-handle-step-is-silently-ignored)
- [A focus-timeout error omits the field name for role-only selectors](#a-focus-timeout-error-omits-the-field-name-for-role-only-selectors)
- [The CLI needs signing settings in the environment to drive a physical iPhone](#the-cli-needs-signing-settings-in-the-environment-to-drive-a-physical-iphone)
- [An iOS run without --device is not provisioned](#an-ios-run-without---device-is-not-provisioned)
- [A scenario file cannot carry a breakpoint](#a-scenario-file-cannot-carry-a-breakpoint)
- [Terminal debugging of atomyx run only resumes](#terminal-debugging-of-atomyx-run-only-resumes)
- [A nested step cannot carry a breakpoint](#a-nested-step-cannot-carry-a-breakpoint)
- [A deduplicated launchApp never fires its breakpoint](#a-deduplicated-launchapp-never-fires-its-breakpoint)
- [A short secret is masked only as a whole word](#a-short-secret-is-masked-only-as-a-whole-word)
- [No failure video on a physical iPhone](#no-failure-video-on-a-physical-iphone)
- [Android secure windows record as black frames](#android-secure-windows-record-as-black-frames)
- [Failure video segments are not concatenated and may have a gap](#failure-video-segments-are-not-concatenated-and-may-have-a-gap)
- [An Android run shorter than about six seconds may keep a single frame](#an-android-run-shorter-than-about-six-seconds-may-keep-a-single-frame)
- [GitLab ignores flaky attempts in JUnit](#gitlab-ignores-flaky-attempts-in-junit)
- [A sharded suite does not route entries by platform](#a-sharded-suite-does-not-route-entries-by-platform)
- [The merged report of a sharded suite does not link videos](#the-merged-report-of-a-sharded-suite-does-not-link-videos)
- [Gestures can miss when the app in front is not known to the iOS driver or runs in a resized iPad window](#gestures-can-miss-when-the-app-in-front-is-not-known-to-the-ios-driver-or-runs-in-a-resized-ipad-window)
- [A repeat launchApp on iOS stays a no-op after the app is terminated outside the flow](#a-repeat-launchapp-on-ios-stays-a-no-op-after-the-app-is-terminated-outside-the-flow)
- [Android custom keypad fallback can tap a short-labeled control](#android-custom-keypad-fallback-can-tap-a-short-labeled-control)

## Obscurement check can flag a dialog's backdrop as blocking the dialog's own button

**Symptom**: a tap on a selector that matches a visible, tappable
button inside a modal dialog fails with `ok: false` and a reason such
as `element is visually obscured by [role=... id=... label=...]`,
naming the dialog's own backdrop as the obscurer, even though the
button renders on top of that backdrop on screen.

**Where**: any `tap`, `long_press`, or `type` call that resolves its
target by selector, on Android and iOS. A tap by coordinates is not
affected.

**Why**: the obscurement check walks the accessibility tree in
pre-order and treats the last node whose bounds contain the target's
center point as topmost, on the assumption that a later position in
that walk means a later paint order. When the backdrop node comes
after the button node in that walk, and carries its own role, id, or
label rather than being a plain, unlabeled container, the check
accepts it as a real obscurer, even though the button is what
actually paints on top of it.

**Workaround**: tap by coordinates using the center point that
`find_element` or `wait_for_element` returns, instead of tapping by
selector. The coordinate path dispatches the tap directly to the
device and skips scrolling and the obscurement check entirely.

## Typing can fail on the iOS Simulator when a field never reports focus or a keyboard

**Symptom**: a `type` step targeting a specific field fails with a
message stating that no field held focus and no on-screen keyboard
appeared, even though the field visibly took focus on screen.

**Where**: observed on the iOS Simulator running
`examples/test-login-flow.yml`. Not observed on Android, where the
same script passes.

**As observed, not proven**: the field visibly takes focus, but the
driver reports no focused element and no on-screen keyboard, so the
wait for the field to hold focus times out. This reproduced on every
attempt regardless of whether the Simulator's hardware keyboard
connection was toggled, so that setting is not a confirmed cause.

**Workaround**: run a text-input flow like this one against a
physical iOS device or an Android target instead of the iOS
Simulator. `examples/README.md` marks this script as verified on
Android for this reason.

## A misplaced otherwise in a handle step is silently ignored

**Symptom**: a `handle` step with `otherwise` written as a sibling
key of `handle` itself, outside the branch list, parses with no
validation error, but behaves as if `otherwise` were never set. When
no branch matches, the step fails after the default timeout instead
of applying the intended skip behavior.

**Where**: the `handle` YAML script step.

**Why**: a step normalizes by reading exactly one command key
(`handle`) and passing only that key's value, the branch array, to
the handle logic. A sibling key placed next to `handle` at the step
level is never read, so it has no effect and produces no error.
Without a recognized `otherwise` entry inside the branch list, a step
whose branches never match falls through to the default: fail after
a 5 second poll budget.

**Workaround**: put `otherwise` inside the branch list, as its own
list entry:

```yaml
- handle:
    - when:
        visible: "Success"
      do:
        - screenshot: success
    - otherwise: fail
```

## A focus-timeout error omits the field name for role-only selectors

**Symptom**: a `type` step whose `into` selector uses only `role` and
`nth`, with no `id`, `label`, `text`, or `value`, fails, when the
field never takes focus, with a message reading that no field was
ready for input because nothing held focus and no keyboard was
shown. That is the same wording used when no field was targeted at
all, even though a specific field was targeted. The failure itself is
real. Only the wording is misleading.

**Where**: `type` with an `into` selector, on Android and iOS.

**Why**: the error names the target by which selector field resolved
the match, checked in order against the resolved element's `id`,
`label`, `text`, `value`, and `hint` attributes. `role` and `nth` are
never part of that check, so a selector using only those two fields
always produces an empty name, and the error falls back to its
generic wording.

**Workaround**: add a `label` or `text` value to the selector when
the target element has one, so the error names the field that failed
to take focus.

## The CLI needs signing settings in the environment to drive a physical iPhone

<!-- atomyx-allow-path: platforms/ios-agent/device.env -->

**Symptom**: `atomyx driver run --device <udid>` against a physical
iPhone fails with `AGENT_SETUP_FAILED` and a message naming
`ATOMYX_DEV_TEAM`, even though `platforms/ios-agent/device.env` holds
the team.

**Where**: `atomyx` and `atomyx-mcp` on a physical iOS device.

**Why**: only `make` reads `device.env`. The binaries read the signing
settings from the environment, and the project config has no key for
them.

**Workaround**: export `ATOMYX_DEV_TEAM` before the command, and also
`ATOMYX_IOS_DRIVER_DIR` when the binary does not sit inside the
checkout. See `getting-started.md`.

## An iOS run without --device is not provisioned

**Symptom**: `atomyx driver run --platform ios` with no `--device`
does not launch a runner. It asks the runner served on the default
port, 22087, which device it belongs to, and fails with
`DEVICE_NOT_FOUND` when nothing serves there, or when the served runner
names no device and the number of connected iPhones is not exactly one.

**Where**: iOS, `run`, `suite`, and `doctor` without `--device`.

**Why**: a launched runner is keyed on a device udid, and no udid
means nothing to key it on. The command can only take over a runner
that is already served.

**Workaround**: pass `--device <udid>`, or start a runner yourself
with `make serve` before the command.

## A scenario file cannot carry a breakpoint

**Symptom**: `atomyx run --break scenario.yml:3` is refused with
`no script of this run is at <path>`, although the scenario names
scripts on that line.

**Where**: `atomyx run --break` on a scenario file, and a breakpoint set
from the inspector.

**Why**: a breakpoint stops the run before a script step. A scenario
only lists the scripts to run, so it has no step of its own to stop
before.

**Workaround**: put the breakpoint in a script the scenario runs, for
example `--break first.yml:2`. The run stops there when the scenario
reaches that script.

## Terminal debugging of atomyx run only resumes

**Symptom**: while `atomyx run --break` holds a run at a breakpoint,
pressing Enter resumes the run, and there is no key to step one step,
run a step, or read variables.

**Where**: `atomyx run --break` in a terminal.

**Why**: the terminal prompt reads only Enter and maps it to resume.
The other debugging actions are served to an attached inspector.

**Workaround**: attach the inspector with `atomyx inspect` while the run
is paused, and step, run a step or read variables from there. See the
`driver inspect` section of `cli.md`.

## A nested step cannot carry a breakpoint

**Symptom**: a breakpoint on a line inside a `runFlow`, `handle`,
`branch`, precondition or `requires` step list is refused with a message
that the line is inside a nested step list.

**Where**: `atomyx run --break` and breakpoints set from the inspector.

**Why**: a nested step has no line of its own, so a location cannot
name it.

**Workaround**: put the breakpoint on the top-level step that holds the
nested list, then step. Step runs the next step at any depth.

## A deduplicated launchApp never fires its breakpoint

**Symptom**: a breakpoint on a `launchApp` step never pauses the run,
and the run ends with a warning that the breakpoint was never reached.

**Where**: a `launchApp` that the run skips because the same app was
already launched.

**Why**: the step gate sits after the skip decision, so a skipped step
never reaches it.

**Workaround**: put the breakpoint on the step after the `launchApp`.

## A short secret is masked only as a whole word

**Symptom**: a very short secret value, for example two characters,
appears unmasked inside a longer word of a free-text message, such as
an act failure message.

**Where**: free text that the debugger shows. The variables panel
masks a secret variable by name, so it is not affected.

**Why**: masking a short value anywhere in the text would also hit
ordinary words, so a short secret is masked only when it stands as a
whole word.

**Workaround**: use a secret of normal length.

## No failure video on a physical iPhone

**Symptom**: a run with `--video` on a physical iPhone keeps no video.
Its `meta.json` `recording` object has state `unsupported` and the
code `RECORDING_UNSUPPORTED`.

**Where**: `atomyx driver run` and `atomyx driver suite` with `--video`
or the config key `video: onFailure`, on a physical iOS device. The iOS
Simulator and Android devices record.

**Why**: there is no screen recorder for a physical iPhone, so
recording reports that it is unsupported and the run continues
normally.

**Workaround**: rely on the failure screenshot and the step lines of
the run. Reproduce on the iOS Simulator when a video is needed.

## Android secure windows record as black frames

**Symptom**: a failure video shows black frames where the app shows a
secure window, such as a screen that blocks screenshots.

**Where**: Android failure video.

**Why**: the system screen recorder does not capture windows that the
app marks as secure.

**Workaround**: use the accessibility tree for such a screen, or run a
build that does not mark the window secure.

## Failure video segments are not concatenated and may have a gap

**Symptom**: a long run keeps two video files, `video-run-1.mp4` and
`video-run-2.mp4`, instead of one. The second may start a short moment
after the first ends.

**Where**: any recorded run or suite entry attempt.

**Why**: the recording rotates into segments and keeps the last two, so
a long run never grows one file without bound. The files are not
joined. The iOS Simulator cannot run two recordings at once, so it
has a gap of a fraction of a second between segments.

**Workaround**: play the files in order.

## An Android run shorter than about six seconds may keep a single frame

**Symptom**: the failure video of a very short Android run shows one
frame instead of motion.

**Where**: Android failure video.

**Why**: the device writes a frame only when the screen changes, so a
short run with little change leaves almost nothing to record.

**Workaround**: use the failure screenshot of the run, which covers
that case.

## GitLab ignores flaky attempts in JUnit

**Symptom**: a flaky flow shows as a plain pass in GitLab, with no sign
of its failed attempts.

**Where**: `junit.xml` read by GitLab. Jenkins shows the attempts.

**Why**: a flaky flow is written as a passing test case with one
`flakyFailure` element per failed attempt, and GitLab does not read
that element.

**Workaround**: read the attempts from `index.json` or `report.json`,
or use a CI system that reads `flakyFailure`.

## A sharded suite does not route entries by platform

**Symptom**: a flow written for one platform fails on a device of the
other platform when `--devices` lists devices of both platforms.

**Where**: `atomyx suite --devices` with an Android and an iOS device in
one list.

**Why**: all flows wait in one queue and any worker takes the next one,
so no flow is matched to a device by platform.

**Workaround**: write the flows of a mixed-platform shard so they work
on every platform in it, or run each platform as its own suite.

## The merged report of a sharded suite does not link videos

**Symptom**: the report of a sharded suite links no videos, although a
worker kept some.

**Where**: `atomyx suite --devices` and `--shard auto`.

**Why**: the command never copies artifacts, so videos stay in each
worker's run folder.

**Workaround**: open the worker run folder named by `workerRunId` for
the attempt in `index.json`, and read the files in its `videos`.

## Gestures can miss when the app in front is not known to the iOS driver or runs in a resized iPad window

**Symptom**: a tap, swipe, or pointer gesture lands rotated away from
the requested point, or `setOrientation` reports that the layout never
changed although the app rotated.

**Where**: the iOS driver, when it does not know which app is in front:

- The first actions of a run are gestures on an app in landscape that
  no `launchApp`, `openLink`, or hierarchy read has shown the driver
  yet.
- The app is missing from the last list of installed apps the driver
  sent, for example an app installed during the run, or the listing
  failed and is not due for a retry yet.
- Within one second after a read that found no app in front, for
  example a tap that opens an app in landscape right after a hierarchy
  read of the home screen, or an app still launching without a window.
  Gestures and screen size reads keep that result for one second.
- An iPad app runs in Split View, Slide Over, or Stage Manager, where
  the window shape does not match the screen orientation.

When the launched app is in the background and the app in front is
not known, typing and key presses that need an app fail with "the app
in front is not known to the driver" instead of reaching a hidden app.

**Why**: the driver decides between portrait and landscape from the
shape of the frame of the app it knows is in front, and falls back to
the home screen's frame, which stays portrait, when it knows none. A
resized iPad window can be taller than wide in landscape, or wider
than tall in portrait.

**Workaround**: start the app under test with `launchApp`, or read the
hierarchy once, before the first gesture. When an app installed during
the run comes to the front, launch it with `launchApp`. On iPad, run
the app under test full screen while a script drives it.

## A repeat launchApp on iOS stays a no-op after the app is terminated outside the flow

**Symptom**: a `launchApp` in default or attach mode for an app that
the flow already launched returns ok, but the app is not running and
the next step fails.

**Where**: the iOS device and simulator drivers. On Android the repeat
launch is skipped only while the app is in the foreground, so a stopped
or replaced app is launched for real.

**Why**: the iOS driver has no foreground query, so the repeat launch
is skipped unconditionally. An app that crashed or was terminated
outside the flow is not detected, and a crash mid-flow shows up as the
next step failing.

**Workaround**: use `mode: fresh` (`stopApp: true` in a YAML script),
which always force-stops and relaunches the app. A launch with
arguments also bypasses the skip.

## Android custom keypad fallback can tap a short-labeled control

**Symptom**: `input_text` or `press_key` taps a control instead of
typing, for example a button labeled "x" on a screen that has no
keypad.

**Where**: Android, when no system keyboard is visible. The fallback
types by tapping on-screen clickable elements whose short labels match
the characters. It serves banking and OTP keypads that have no focused
field.

**Why**: a screen with no keypad can still hold a clickable element
whose short label matches a typed character.

**Workaround**: focus the target field first, so the system keyboard
path is used.
