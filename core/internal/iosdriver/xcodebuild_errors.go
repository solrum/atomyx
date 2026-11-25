package iosdriver

import (
	"strings"
	"unicode/utf8"
)

// Bounds on the error lines a build failure message quotes, so a
// failure that repeats one error per target or prints a very long
// diagnostic still yields a message a caller can read at a glance.
const (
	xcodebuildErrorLineLimit    = 5
	xcodebuildErrorLineMaxChars = 400
)

// xcodebuildErrorMarker is the token xcodebuild puts on every error
// diagnostic, either after a source or project path
// ("<path>: error: ...") or at the start of the line ("error: ...").
const xcodebuildErrorMarker = "error:"

// xcodebuildErrorDiagnostics returns every distinct error diagnostic in
// xcodebuild output, in the order they first appear, trimmed of
// surrounding whitespace and otherwise whole, so a classifier sees a
// marker however late it appears. It returns nil when the output holds
// no error diagnostic.
func xcodebuildErrorDiagnostics(output string) []string {
	var lines []string
	seen := make(map[string]bool)
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.Contains(line, xcodebuildErrorMarker) || seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, line)
	}
	return lines
}

// quoteXcodebuildErrorLines returns the diagnostics a message quotes:
// the first xcodebuildErrorLineLimit of them, each cut by
// quoteXcodebuildErrorLine.
func quoteXcodebuildErrorLines(diagnostics []string) []string {
	if len(diagnostics) > xcodebuildErrorLineLimit {
		diagnostics = diagnostics[:xcodebuildErrorLineLimit]
	}
	var quoted []string
	for _, line := range diagnostics {
		quoted = append(quoted, quoteXcodebuildErrorLine(line))
	}
	return quoted
}

// quoteXcodebuildErrorLine cuts line to at most
// xcodebuildErrorLineMaxChars bytes on a UTF-8 character boundary and
// marks a cut with an ellipsis.
func quoteXcodebuildErrorLine(line string) string {
	if len(line) <= xcodebuildErrorLineMaxChars {
		return line
	}
	return truncateUTF8(line, xcodebuildErrorLineMaxChars) + "..."
}

// truncateUTF8 returns the longest prefix of s that is at most maxBytes
// long and does not split a multi-byte UTF-8 character.
func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// xcodebuildErrorText returns the diagnostic text of one error line,
// without the path and the marker xcodebuild prefixes it with.
func xcodebuildErrorText(line string) string {
	if i := strings.Index(line, xcodebuildErrorMarker); i >= 0 {
		return strings.TrimSpace(line[i+len(xcodebuildErrorMarker):])
	}
	return line
}
