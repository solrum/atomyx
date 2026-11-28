package diag

import "testing"

func TestMaskTail(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"abcd", "****"},
		{"ABCDE12345", "****2345"},
		{"  ABCDE12345\n", "****2345"},
		{"00001111-0002222233334444", "****4444"},
	}
	for _, tc := range cases {
		if got := MaskTail(tc.in); got != tc.want {
			t.Errorf("MaskTail(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
