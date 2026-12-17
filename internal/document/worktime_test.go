package document

import "testing"

func TestWorkTimeRequiresConsistentLabeledReadings(t *testing.T) {
	const pair = "Work time: 28h11m\r\nWork time: 28 h 11 m"
	for _, tc := range []struct{ lines, want string }{
		{pair, "28h 11m"},
		{pair + "\nUnreadable", "28h 11m"},
		{"Work time: 28h10m\nWork time: 28 h 10 m", "28h 10m"},
		{"Work time: 0 m\nWork time: 0h 0m", "0m"},
		{"Work time: 9 m\nWork time: 9m", "9m"},
		{"Work time: 103h 2m\nWORK TIME : 103 h 02 m", "103h 02m"},
		{pair + "\nWork time: 28h 12m", ""},
		{"Work time: 28h11m", ""},
		{"28h11m\n28h11m", ""},
		{"Work time: 28h60m\nWork time: 28h60m", ""},
		{"Work time: 2Bh11m\nWork time: 2Bh11m", ""},
		{"Work time: 28h\nWork time: 28h", ""},
		{"Work time: 28h 11m 2s\nWork time: 28h 11m 2s", ""},
		{"", ""},
	} {
		got := parseWorkTime(tc.lines)
		if !got.Enabled || got.Known != (tc.want != "") || got.String() != tc.want {
			t.Errorf("%q: got %q, want %q", tc.lines, got.String(), tc.want)
		}
	}
}
