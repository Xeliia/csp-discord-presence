package monitor

import "testing"

func TestProcessRole(t *testing.T) {
	tests := []struct {
		exe  string
		want string
	}{
		{"CLIPStudioPaint.exe", "paint"},
		{"CLIPStudio.exe", "hub"},
		{"clipstudiopaint.exe", "paint"},
		{"CLIPStudioUpdater.exe", ""},
		{"OtherCLIPStudioPaint.exe", ""},
		{"", ""},
	}

	for _, tc := range tests {
		if got := ProcessRole(tc.exe); got != tc.want {
			t.Errorf("ProcessRole(%q) = %q, want %q", tc.exe, got, tc.want)
		}
	}
}
