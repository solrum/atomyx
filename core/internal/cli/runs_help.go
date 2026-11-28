package cli

import "io"

// PrintRunsCommandHelp writes the full flag reference for one
// runs-module command to w. This text is user-facing help output, so
// its wording and layout are a stable contract that must not change
// without deliberate intent.
func PrintRunsCommandHelp(command RunsCommand, w io.Writer) {
	switch command {
	case RunsCommandList:
		_, _ = io.WriteString(w, `atomyx runs list [--test <key>] [--since <date>] [--json]
  List recorded runs, newest first, with run id, start time, kind, test
  key, result, and duration. A run that is still being written shows
  the result "running". Runs whose records cannot be read are counted
  in a footer and never listed.

  --test <key>      Only runs of this test key (the script path for a
                    run recorded without a key)
  --since <date>    Only runs started at or after this time, as an
                    RFC 3339 timestamp or a YYYY-MM-DD date (midnight UTC)
  --json            Print one JSON document instead of a table
  --help, -h        Show this message
`)
	case RunsCommandStats:
		_, _ = io.WriteString(w, `atomyx runs stats [--test <key>] [--last <n>] [--since <date>] [--json]
  Report outcome statistics per test key: runs, passed, failed, flaky,
  flaky rate, p50 and p95 duration, and the latest outcomes. A suite
  run counts through its entries, and unfinished, cancelled, and
  interrupted runs are left out. Rows are sorted by flaky rate, then
  by failures, both highest first.

  --test <key>      Only this test key
  --last <n>        Count only the most recent n runs of each test
  --since <date>    Count only runs started at or after this time, as an
                    RFC 3339 timestamp or a YYYY-MM-DD date (midnight UTC)
  --json            Print one JSON document instead of a table
  --help, -h        Show this message

  LAST lists up to 10 outcomes, most recent first: P passed, F failed,
  K flaky (failed, then passed on a retry).
`)
	case RunsCommandSummary:
		_, _ = io.WriteString(w, `atomyx runs summary [--name-prefix <prefix>] [--since <date>] [--json]
  Group the bug findings of agent-driven runs into distinct bugs. Runs
  named with a shared prefix, for example one per device and persona,
  read as one exploration. Two findings are the same bug when their
  signature matches: the title lowercased with digit runs replaced by
  "#" and punctuation dropped, the application identifier the finding
  names, and the error code. The error code is the run's own code, else
  the first CODE_LIKE token in the finding. Groups are sorted by count,
  then by last seen.

  --name-prefix <p> Only runs whose name starts with this prefix
  --since <date>    Only runs started at or after this time, as an
                    RFC 3339 timestamp or a YYYY-MM-DD date (midnight UTC)
  --json            Print one JSON document instead of a table
  --help, -h        Show this message

  The JSON document has the keys groups, runs, findings, and skipped.
  runs counts the matching runs, findings counts their findings, and
  skipped counts unreadable run records. Each group holds title, app,
  code, count, runNames (distinct, sorted), firstSeen, and lastSeen as
  RFC 3339 timestamps. The keys app and code are absent when empty.
`)
	case RunsCommandPrune:
		_, _ = io.WriteString(w, `atomyx runs prune [--keep <n>] [--older-than <days>] [--dry-run] [--json]
  Delete old runs. Give --keep, --older-than, or both. With neither, the
  retention policy of the project config applies, and without one the
  command is a usage error. Any prune flag replaces the configured policy
  entirely. When both bounds apply, a run is deleted only if both select it.

  A sharded suite run and its worker runs are kept or deleted together,
  and count once toward --keep. A run that is still being written is
  never deleted, and neither is any group that contains one. Run
  records that cannot be read are left untouched and counted in a footer.

  --keep <n>          Keep the newest n runs and delete the rest
  --older-than <days> Delete runs that started more than this many days ago
  --dry-run           Report what would be deleted and delete nothing
  --json              Print one JSON document instead of a table
  --help, -h          Show this message

  Exit code 0 when every selected group was deleted or --dry-run was
  given, 1 when a deletion failed or was refused, 2 on misuse.
`)
	}
}

// PrintRunsModuleHelp writes the runs module's own top-level usage to
// w. This text is user-facing help output, so its wording and layout
// are a stable contract that must not change without deliberate intent.
func PrintRunsModuleHelp(w io.Writer) {
	_, _ = io.WriteString(w, `atomyx runs: inspect recorded runs

USAGE
  atomyx runs <command> [flags]

COMMANDS
  list             List recorded runs, newest first
  stats            Report pass, fail, and flaky statistics per test
  summary          Group the findings of agent runs into distinct bugs
  prune            Delete old runs and their worker runs
  help             Print this usage and exit

FLAGS (list)
  --test <key>     Only runs of this test key
  --since <date>   Only runs started at or after this time
  --json           Print JSON instead of a table
  --help, -h       Show command help

FLAGS (stats)
  --test <key>     Only this test key
  --last <n>       Count only the most recent n runs of each test
  --since <date>   Count only runs started at or after this time
  --json           Print JSON instead of a table
  --help, -h       Show command help

FLAGS (summary)
  --name-prefix <p>  Only runs whose name starts with this prefix
  --since <date>     Only runs started at or after this time
  --json             Print JSON instead of a table
  --help, -h         Show command help

FLAGS (prune)
  --keep <n>           Keep the newest n runs
  --older-than <days>  Delete runs older than this many days
  --dry-run            Report without deleting
  --json               Print JSON instead of a table
  --help, -h           Show command help

The runs are read from the storage directory, which is
ATOMYX_STORAGE_DIR when set and ~/.atomyx otherwise.

SEE ALSO
  https://atomyx.dev
`)
}
