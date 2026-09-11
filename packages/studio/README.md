# @atomyx/studio — module (skeleton)

**Status**: not yet implemented. Placeholder for the GUI client
module per `.claude/docs/architecture.md` §6.

## Persona

**Power User** who wants a visual interface for everything:
live screen preview, click-to-inspect element selection,
visual test recording, replay debugger, report dashboards.
Installs `@atomyx/studio` which auto-discovers whichever
sibling modules (`@atomyx/driver`, `@atomyx/test-mgmt`,
`@atomyx/cloud`) are present in the runtime.

## Where the GUI client lives

`packages/studio/` holds no application code. The implemented GUI
client is `apps/studio/`, a Tauri desktop app. Inside
`apps/studio/src/` the code is organized into four layers: `ui/`
(components, views, styling), `state/` (state stores), `domain/`
(framework-agnostic logic and ports), and `platform/` (Tauri and
OS adapters). See `apps/studio/README.md` for setup and usage.

## Composition pattern

Studio imports sibling modules via npm package boundaries
(`import { Orchestra } from "@atomyx/driver"`,
`import { IosDriver } from "@atomyx/ios-driver"`). At runtime,
missing siblings are detected via dynamic-import try/catch and
the corresponding UI sections are disabled gracefully. No HTTP
between Studio and other modules — they run in-process.
