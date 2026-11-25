package iosdriver

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

const profileMismatchError = `/Users/dev/atomyx/platforms/ios-agent/AtomyxDriver.xcodeproj: error: Provisioning profile "iOS Team Provisioning Profile: *" doesn't include signing certificate "Apple Development: Jane Doe (AB12CD34EF)". (in target 'AtomyxDriverUITests' from project 'AtomyxDriver')`

const profileMismatchStdout = `Command line invocation:
    /Applications/Xcode.app/Contents/Developer/usr/bin/xcodebuild build-for-testing -project AtomyxDriver.xcodeproj -scheme AtomyxDriver

Prepare packages

ComputeTargetDependencyGraph
note: Building targets in dependency order
note: Target dependency graph (2 targets)

` + profileMismatchError + `
` + profileMismatchError + `
** TEST BUILD FAILED **
`

const missingTeamStdout = `note: Building targets in dependency order
/Users/dev/atomyx/platforms/ios-agent/AtomyxDriver.xcodeproj: error: Signing for "AtomyxDriverUITests" requires a development team. Select a development team in the Signing & Capabilities editor. (in target 'AtomyxDriverUITests' from project 'AtomyxDriver')
** TEST BUILD FAILED **
`

const profileExpiryWarning = `/Users/dev/atomyx/platforms/ios-agent/AtomyxDriver.xcodeproj: warning: Provisioning profile "iOS Team Provisioning Profile: *" expires in 3 days. (in target 'AtomyxDriverUITests' from project 'AtomyxDriver')`

const swiftCompileStdout = `CompileSwift normal arm64 /Users/dev/atomyx/platforms/ios-agent/Tests/AtomyxDriverAgent.swift
/Users/dev/atomyx/platforms/ios-agent/Tests/AtomyxDriverAgent.swift:42:13: error: cannot find 'missingHelper' in scope
            missingHelper()
            ^~~~~~~~~~~~~
/Users/dev/atomyx/platforms/ios-agent/Tests/Bridge/Router.swift:7:5: error: expected '}' in struct
error: emit-module command failed with exit code 1 (use -v to see invocations)
** TEST BUILD FAILED **

The following build commands failed:
	EmitSwiftModule normal arm64 (in target 'AtomyxDriverUITests' from project 'AtomyxDriver')
(1 failure)
`

func TestXcodebuildErrorLines(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   []string
	}{
		{
			name:   "profile and certificate mismatch is deduplicated",
			output: profileMismatchStdout,
			want:   []string{profileMismatchError},
		},
		{
			name:   "missing team",
			output: missingTeamStdout,
			want: []string{
				`/Users/dev/atomyx/platforms/ios-agent/AtomyxDriver.xcodeproj: error: Signing for "AtomyxDriverUITests" requires a development team. Select a development team in the Signing & Capabilities editor. (in target 'AtomyxDriverUITests' from project 'AtomyxDriver')`,
			},
		},
		{
			name:   "swift compile errors keep their order",
			output: swiftCompileStdout,
			want: []string{
				"/Users/dev/atomyx/platforms/ios-agent/Tests/AtomyxDriverAgent.swift:42:13: error: cannot find 'missingHelper' in scope",
				"/Users/dev/atomyx/platforms/ios-agent/Tests/Bridge/Router.swift:7:5: error: expected '}' in struct",
				"error: emit-module command failed with exit code 1 (use -v to see invocations)",
			},
		},
		{
			name:   "no error line",
			output: "Build settings from command line:\n    SDKROOT = iphoneos\n** TEST BUILD FAILED **\n",
			want:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quoteXcodebuildErrorLines(xcodebuildErrorDiagnostics(tt.output)); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("quoted error lines = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestXcodebuildErrorLines_CapsCountAndLength(t *testing.T) {
	var b strings.Builder
	for i := 0; i < xcodebuildErrorLineLimit+3; i++ {
		fmt.Fprintf(&b, "File%d.swift:1:1: error: problem %d\n", i, i)
	}
	fmt.Fprintf(&b, "error: %s\n", strings.Repeat("x", xcodebuildErrorLineMaxChars))
	if got := quoteXcodebuildErrorLines(xcodebuildErrorDiagnostics(b.String())); len(got) != xcodebuildErrorLineLimit {
		t.Fatalf("len = %d, want %d", len(got), xcodebuildErrorLineLimit)
	}

	long := quoteXcodebuildErrorLines(xcodebuildErrorDiagnostics("error: " + strings.Repeat("x", xcodebuildErrorLineMaxChars)))
	if len(long) != 1 || len(long[0]) != xcodebuildErrorLineMaxChars+len("...") {
		t.Fatalf("long line = %q, want it cut at %d bytes", long, xcodebuildErrorLineMaxChars)
	}
}

func TestXcodebuildErrorLines_CutsOnARuneBoundary(t *testing.T) {
	const prefix = "error: "
	tests := []struct {
		name    string
		filler  int
		rune    string
		wantLen int
	}{
		{"two-byte character straddles the cut", xcodebuildErrorLineMaxChars - len(prefix) - 1, "é", xcodebuildErrorLineMaxChars - 1},
		{"three-byte character straddles the cut", xcodebuildErrorLineMaxChars - len(prefix) - 2, "日", xcodebuildErrorLineMaxChars - 2},
		{"four-byte character straddles the cut", xcodebuildErrorLineMaxChars - len(prefix) - 1, "\U0001F600", xcodebuildErrorLineMaxChars - 1},
		{"character ends exactly at the cut", xcodebuildErrorLineMaxChars - len(prefix) - 2, "é", xcodebuildErrorLineMaxChars},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := prefix + strings.Repeat("x", tt.filler) + tt.rune + strings.Repeat("y", 10)
			got := quoteXcodebuildErrorLines(xcodebuildErrorDiagnostics(line))
			if len(got) != 1 {
				t.Fatalf("lines = %q, want one", got)
			}
			body, ok := strings.CutSuffix(got[0], "...")
			if !ok || !utf8.ValidString(got[0]) || len(body) != tt.wantLen {
				t.Fatalf("line = %q (%d bytes before the ellipsis), want valid UTF-8 cut at %d bytes", got[0], len(body), tt.wantLen)
			}
		})
	}
}

func TestXcodebuildErrorText(t *testing.T) {
	tests := map[string]string{
		"/p/Driver.swift:4:2: error: cannot find 'x' in scope": "cannot find 'x' in scope",
		"error: emit-module command failed":                    "emit-module command failed",
		"no marker here":                                       "no marker here",
	}
	for line, want := range tests {
		if got := xcodebuildErrorText(line); got != want {
			t.Errorf("xcodebuildErrorText(%q) = %q, want %q", line, got, want)
		}
	}
}
