package cli

import (
	"context"
	"fmt"
	"strings"

	"dev.atomyx/internal/findings"
	"dev.atomyx/internal/runfolder"
)

// runSummaryJSON is the --json shape of runs summary. Groups is present
// and never null, and each group's RunNames is too.
type runSummaryJSON struct {
	Groups   []runSummaryGroupJSON `json:"groups"`
	Runs     int                   `json:"runs"`
	Findings int                   `json:"findings"`
	Skipped  int                   `json:"skipped"`
}

type runSummaryGroupJSON struct {
	Title     string   `json:"title"`
	App       string   `json:"app,omitempty"`
	Code      string   `json:"code,omitempty"`
	Count     int      `json:"count"`
	RunNames  []string `json:"runNames"`
	FirstSeen string   `json:"firstSeen"`
	LastSeen  string   `json:"lastSeen"`
}

// runsSummary groups the bug findings of the agent-driven runs that
// match --name-prefix and --since, so the runs of one exploration read
// as one list of distinct bugs.
//
// Exit codes: 0 on success, 1 when the storage cannot be read, and 2
// when the command is misused.
func runsSummary(ctx context.Context, deps Deps, env runsEnv, flags map[string]FlagValue) int {
	sinceMs, err := parseSinceFlag(flags)
	if err != nil {
		return runsMisuse(deps, "%s", err)
	}
	prefix, _ := flagString(flags, "--name-prefix")
	listing, err := env.Catalog.List()
	if err != nil {
		return reportUncaught(ctx, deps.stderr(), deps.Debug, err)
	}
	var all []findings.Finding
	runCount := 0
	for _, m := range listing.Runs {
		if m.Kind != runfolder.KindMCP || m.MCP == nil {
			continue
		}
		if sinceMs > 0 && m.StartedAt < sinceMs {
			continue
		}
		if !strings.HasPrefix(m.MCP.Name, prefix) {
			continue
		}
		runCount++
		for _, f := range m.MCP.Findings {
			all = append(all, findings.Finding{
				RunID:       m.RunID,
				RunName:     m.MCP.Name,
				Title:       f.Title,
				Description: f.Description,
				ErrorCode:   m.ErrorCode,
				Timestamp:   f.Timestamp,
			})
		}
	}
	groups := findings.GroupFindings(all)
	if flagBool(flags, "--json") {
		return printSummaryJSON(ctx, deps, groups, runCount, len(all), len(listing.Skipped))
	}
	return printSummaryTable(deps, groups, runCount, len(all), len(listing.Skipped))
}

func printSummaryJSON(ctx context.Context, deps Deps, groups []findings.Group, runs, total, skipped int) int {
	doc := runSummaryJSON{
		Groups:   make([]runSummaryGroupJSON, 0, len(groups)),
		Runs:     runs,
		Findings: total,
		Skipped:  skipped,
	}
	for _, g := range groups {
		doc.Groups = append(doc.Groups, runSummaryGroupJSON{
			Title:     g.Signature.Title,
			App:       g.Signature.App,
			Code:      g.Signature.Code,
			Count:     g.Count,
			RunNames:  g.RunNames,
			FirstSeen: formatTimeMs(g.FirstSeen),
			LastSeen:  formatTimeMs(g.LastSeen),
		})
	}
	if err := encodeJSON(deps.stdout(), doc); err != nil {
		return reportUncaught(ctx, deps.stderr(), deps.Debug, err)
	}
	return 0
}

func printSummaryTable(deps Deps, groups []findings.Group, runs, total, skipped int) int {
	out := deps.stdout()
	if len(groups) == 0 {
		_, _ = fmt.Fprintf(out, "No findings in %d matching runs.\n", runs)
	} else {
		table := newTable(out)
		_, _ = fmt.Fprintln(table, "COUNT\tTITLE\tAPP\tCODE\tRUNS\tFIRST SEEN\tLAST SEEN")
		for _, g := range groups {
			_, _ = fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
				g.Count, dash(g.Signature.Title), dash(g.Signature.App), dash(g.Signature.Code),
				strings.Join(g.RunNames, ","), formatTimeMs(g.FirstSeen), formatTimeMs(g.LastSeen))
		}
		_ = table.Flush()
		_, _ = fmt.Fprintf(out, "%d findings in %d groups across %d runs.\n", total, len(groups), runs)
	}
	if footer := skippedFooter(skipped); footer != "" {
		_, _ = fmt.Fprintln(out, footer)
	}
	return 0
}
