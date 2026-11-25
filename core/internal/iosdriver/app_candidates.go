package iosdriver

import "sort"

// springboardBundleID is the home screen's bundle id. It is never a
// candidate, because a runner that bound it as the tracked app would
// read the home screen's frame and state in place of the app under
// test.
const springboardBundleID = "com.apple.springboard"

// appCandidates turns bundle ids gathered from any source into the
// bundleIdCandidates list sent to the runner: sorted, without empty
// ids and without Springboard. Every candidate list goes through it,
// so no source can teach the runner to track the home screen.
func appCandidates(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || id == springboardBundleID {
			continue
		}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
