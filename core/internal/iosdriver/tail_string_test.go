package iosdriver

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTailString_StartsOnARuneBoundary(t *testing.T) {
	const n = 8
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"shorter than the limit", "abc", "abc"},
		{"ascii longer than the limit", strings.Repeat("a", 4) + "12345678", "12345678"},
		{"two-byte character straddles the start", "aaaa" + "é" + "1234567", "1234567"},
		{"three-byte character straddles the start", "aaaa" + "日" + "123456", "123456"},
		{"four-byte character straddles the start", "aaaa" + "\U0001F600" + "1234567", "1234567"},
		{"character starts exactly at the start", "aaaa" + "é" + "123456", "é123456"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tailString(tt.in, n)
			if got != tt.want || !utf8.ValidString(got) || len(got) > n {
				t.Fatalf("tailString(%q, %d) = %q, want %q", tt.in, n, got, tt.want)
			}
		})
	}
}
