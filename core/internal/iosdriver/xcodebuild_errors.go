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

// xcodebuildErrorLines returns the distinct error diagnostics in
// xcodebuild output, in the order they first appear, trimmed of
// surrounding whitespace and capped at xcodebuildErrorLineLimit lines
// of at most xcodebuildErrorLineMaxChars bytes each, cut on a UTF-8
// character boundary. It returns nil
// when the output holds no error diagnostic.
func xcodebuildErrorLines(output string) []string {
	var lines []string
	seen := make(map[string]bool)
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.Contains(line, xcodebuildErrorMarker) || seen[line] {
			continue
		}
		seen[line] = true
		if len(line) > xcodebuildErrorLineMaxChars {
			line = truncateUTF8(line, xcodebuildErrorLineMaxChars) + "..."
		}
		lines = append(lines, line)
		if len(lines) == xcodebuildErrorLineLimit {
			break
		}
	}
	return lines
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
