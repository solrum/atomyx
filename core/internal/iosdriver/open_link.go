package iosdriver

import (
	"context"
	"time"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
)

// unsupportedOSReason is the reason the runner reports when the device
// OS predates the XCUITest link API.
const unsupportedOSReason = "unsupported-os"

// openLinkCandidateQueryMaxTimeout caps the installed-app query that
// gathers openLink candidates. On a physical device the query runs
// devicectl, which can be slow, and the candidates are optional.
const openLinkCandidateQueryMaxTimeout = 5 * time.Second

// openLinkCandidateQueryDeadlineShare is the fraction of the caller's
// remaining deadline the candidate query may use, so the openLink call
// itself always keeps the rest.
const openLinkCandidateQueryDeadlineShare = 0.5

type openLinkResponse struct {
	Opened bool   `json:"opened"`
	Reason string `json:"reason"`
}

// OpenLink asks the runner to open link through the system, or in
// opts.AppID when it is set. A device OS older than iOS 16.4 fails with
// diag.CodeLinkUnsupported. When the runner opens the link in a named
// app, the driver treats that app as the one last launched, because the
// runner tracks it as the app under test.
//
// Without opts.AppID the handler is unknown, so the installed bundle ids
// go along as candidates the runner probes to find the app in front,
// which gestures and screen size reads are mapped by. The installed list
// is used on a simulator too, where the hierarchy sends running apps
// instead, because the link itself often launches the handler. The
// query is bounded so it never takes the time the openLink needs, and
// when it fails or runs out of time the link is opened without
// candidates.
func (d *IosDriver) OpenLink(ctx context.Context, link string, opts driver.OpenLinkOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := driver.ValidateLink(link); err != nil {
		return err
	}
	params := map[string]any{"url": link}
	if opts.AppID != "" {
		params["bundleId"] = opts.AppID
	} else if candidates := d.openLinkCandidates(ctx); len(candidates) > 0 {
		params["bundleIdCandidates"] = candidates
	}
	var resp openLinkResponse
	if err := d.conn.CallInto(ctx, "openLink", params, &resp); err != nil {
		return d.fail(err)
	}
	if !resp.Opened {
		if resp.Reason == unsupportedOSReason {
			return diag.NewLinkUnsupported("this device needs iOS 16.4 or later")
		}
		return diag.NewLinkNotOpened("")
	}
	if opts.AppID != "" {
		d.lastLaunchedBundleID = opts.AppID
	}
	return nil
}

// openLinkCandidates runs the installed-app query under its own
// timeout: openLinkCandidateQueryMaxTimeout, shortened to
// openLinkCandidateQueryDeadlineShare of the caller's remaining time
// when the caller has a deadline.
func (d *IosDriver) openLinkCandidates(ctx context.Context) []string {
	queryCtx, cancel := context.WithTimeout(ctx, openLinkCandidateQueryTimeout(ctx))
	defer cancel()
	return d.installedBundleIDs(queryCtx)
}

func openLinkCandidateQueryTimeout(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return openLinkCandidateQueryMaxTimeout
	}
	share := time.Duration(float64(time.Until(deadline)) * openLinkCandidateQueryDeadlineShare)
	return min(share, openLinkCandidateQueryMaxTimeout)
}
