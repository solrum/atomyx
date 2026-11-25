package iosdriver

import (
	"context"
	"time"
)

// installedCandidateQueryMaxTimeout caps the installed-app query that
// gathers candidates for a command. On a physical device the query runs
// devicectl, which can be slow, and the candidates are optional.
const installedCandidateQueryMaxTimeout = 5 * time.Second

// installedCandidateQueryDeadlineShare is the fraction of the caller's
// remaining deadline the candidate query may use, so the command itself
// always keeps the rest.
const installedCandidateQueryDeadlineShare = 0.5

// boundedInstalledBundleIDs runs the installed-app query under its own
// timeout: installedCandidateQueryMaxTimeout, shortened to
// installedCandidateQueryDeadlineShare of the caller's remaining time
// when the caller has a deadline. A failed or late query yields no
// candidates.
func (d *IosDriver) boundedInstalledBundleIDs(ctx context.Context) []string {
	queryCtx, cancel := context.WithTimeout(ctx, installedCandidateQueryTimeout(ctx))
	defer cancel()
	return d.installedBundleIDs(queryCtx)
}

func installedCandidateQueryTimeout(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return installedCandidateQueryMaxTimeout
	}
	share := time.Duration(float64(time.Until(deadline)) * installedCandidateQueryDeadlineShare)
	return min(share, installedCandidateQueryMaxTimeout)
}
