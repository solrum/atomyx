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

// installedCandidateRetryIntervalMs is the shortest time between two
// installed-app queries for the same tracked app after one fails. A
// failing device listing can take installedCandidateQueryMaxTimeout, so
// this keeps a persistent failure to a small share of dump time.
const installedCandidateRetryIntervalMs int64 = 30_000

// installedCandidateState tracks whether the installed apps have been
// sent as candidates for the tracked app. The zero value means nothing
// was sent and no query has failed.
type installedCandidateState struct {
	sentFor    string
	failedFor  string
	failedAtMs int64
}

// due reports whether a hierarchy read for bundleID should query the
// installed apps: none were sent for it yet, and no query for it failed
// within the last installedCandidateRetryIntervalMs.
func (s *installedCandidateState) due(bundleID string, nowMs int64) bool {
	if s.sentFor == bundleID {
		return false
	}
	if s.failedFor == bundleID && nowMs-s.failedAtMs < installedCandidateRetryIntervalMs {
		return false
	}
	return true
}

func (s *installedCandidateState) recordSent(bundleID string) {
	*s = installedCandidateState{sentFor: bundleID}
}

func (s *installedCandidateState) recordFailed(bundleID string, nowMs int64) {
	s.failedFor = bundleID
	s.failedAtMs = nowMs
}

func (s *installedCandidateState) reset() {
	*s = installedCandidateState{}
}
