package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"dev.atomyx/internal/runfolder"
)

func seedMCPRun(t *testing.T, root, name string, start time.Time, found ...runfolder.Finding) {
	t.Helper()
	seedRecordedRun(t, root, "mcp", start, time.Minute, runfolder.OutcomePassed, runfolder.Meta{
		Kind: runfolder.KindMCP,
		MCP:  &runfolder.MCPInfo{Name: name, Source: "mcp", Findings: found},
	})
}

func finding(title, description string, at time.Time) runfolder.Finding {
	return runfolder.Finding{ID: "f", Title: title, Description: description, Timestamp: at.UnixMilli()}
}

func TestRunsSummaryGroupsAcrossRuns(t *testing.T) {
	root := runsStorageDir(t)
	seedMCPRun(t, root, "x1-android-a", runsEpoch,
		finding("Cart shows 3 items in com.example.shop", "", runsEpoch))
	seedMCPRun(t, root, "x1-ios-a", runsEpoch.Add(time.Hour),
		finding("Cart shows 8 items in com.example.shop", "", runsEpoch.Add(time.Hour)),
		finding("Login hangs", "", runsEpoch.Add(time.Hour)))

	code, out, errOut := execRuns(t, "summary")
	if code != 0 || errOut != "" {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
	for _, want := range []string{"cart shows # items in com example shop", "com.example.shop", "x1-android-a,x1-ios-a", "login hangs", "3 findings in 2 groups across 2 runs."} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "cart shows") > strings.Index(out, "login hangs") {
		t.Errorf("larger group must come first:\n%s", out)
	}
}

func TestRunsSummaryNamePrefixAndSince(t *testing.T) {
	root := runsStorageDir(t)
	seedMCPRun(t, root, "keep-1", runsEpoch.Add(48*time.Hour), finding("Bug A", "", runsEpoch))
	seedMCPRun(t, root, "other-1", runsEpoch.Add(48*time.Hour), finding("Bug B", "", runsEpoch))
	seedMCPRun(t, root, "keep-old", runsEpoch, finding("Bug C", "", runsEpoch))

	_, out, _ := execRuns(t, "summary", "--name-prefix", "keep-", "--since", "2026-03-02")
	if !strings.Contains(out, "bug a") || strings.Contains(out, "bug b") || strings.Contains(out, "bug c") {
		t.Errorf("filters not applied:\n%s", out)
	}
}

func TestRunsSummaryJSON(t *testing.T) {
	root := runsStorageDir(t)
	seedMCPRun(t, root, "n-1", runsEpoch, finding("Crash 5", "AGENT_NOT_READY", runsEpoch))

	code, out, _ := execRuns(t, "summary", "--json")
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	var doc runSummaryJSON
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if doc.Runs != 1 || doc.Findings != 1 || len(doc.Groups) != 1 {
		t.Fatalf("doc = %+v", doc)
	}
	g := doc.Groups[0]
	if g.Title != "crash #" || g.Code != "AGENT_NOT_READY" || g.Count != 1 || len(g.RunNames) != 1 {
		t.Errorf("group = %+v", g)
	}
}

func TestRunsSummaryEmpty(t *testing.T) {
	runsStorageDir(t)

	code, out, _ := execRuns(t, "summary")
	if code != 0 || !strings.Contains(out, "No findings in 0 matching runs.") {
		t.Errorf("code = %d, out = %q", code, out)
	}
	_, out, _ = execRuns(t, "summary", "--json")
	if !strings.Contains(out, `"groups": []`) {
		t.Errorf("JSON groups must be an empty array:\n%s", out)
	}
}

func TestRunsSummaryRejectsBadFlags(t *testing.T) {
	runsStorageDir(t)

	if code, _, _ := execRuns(t, "summary", "--since", "yesterday"); code != 2 {
		t.Errorf("bad --since: code = %d, want 2", code)
	}
	if code, _, _ := execRuns(t, "summary", "--test", "a"); code != 2 {
		t.Errorf("unknown flag: code = %d, want 2", code)
	}
}

func TestParseRunsArgvSummaryFlags(t *testing.T) {
	argv, err := ParseRunsArgv([]string{"--name-prefix", "p-", "--since=2026-03-01", "--json"}, RunsCommandSummary)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := flagString(argv.Flags, "--name-prefix"); got != "p-" {
		t.Errorf("--name-prefix = %q", got)
	}
	if !flagBool(argv.Flags, "--json") {
		t.Error("--json not set")
	}
}

func TestRunsSummaryIgnoresRunErrorCode(t *testing.T) {
	root := runsStorageDir(t)
	seedRecordedRun(t, root, "mcp", runsEpoch, time.Minute, runfolder.OutcomeFailed, runfolder.Meta{
		Kind:      runfolder.KindMCP,
		ErrorCode: "AGENT_NOT_READY",
		MCP: &runfolder.MCPInfo{Name: "m-1", Source: "mcp",
			Findings: []runfolder.Finding{finding("Login hangs", "", runsEpoch)}},
	})
	seedMCPRun(t, root, "m-2", runsEpoch.Add(time.Hour), finding("Login hangs", "", runsEpoch.Add(time.Hour)))

	_, out, _ := execRuns(t, "summary", "--json")
	var doc runSummaryJSON
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if len(doc.Groups) != 1 || doc.Groups[0].Count != 2 || doc.Groups[0].Code != "" {
		t.Fatalf("groups = %+v", doc.Groups)
	}
}
