package monitor

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestConfiguredProcessNames(t *testing.T) {
	names := []string{"ClipStudioPaint.exe", "猫App.exe"}
	for exe, want := range map[string]bool{
		"CLIPStudioPaint.exe": true, "猫APP.EXE": true, "ClipStudio.exe": false,
		"OtherClipStudioPaint.exe": false, "CLIPStudioPaint.exe.bak": false,
	} {
		var raw [windows.MAX_PATH]uint16
		copy(raw[:], windows.StringToUTF16(exe))
		if got := matchesName(&raw, names); got != want {
			t.Error(exe, got)
		}
	}
}

func BenchmarkProcessName(b *testing.B) {
	names := []string{"CLIPStudioPaint.exe"}
	var raw [windows.MAX_PATH]uint16
	copy(raw[:], windows.StringToUTF16("UnrelatedApplication.exe"))
	b.Run("decode", func(b *testing.B) {
		for b.Loop() {
			strings.EqualFold(windows.UTF16ToString(raw[:]), names[0])
		}
	})
	b.Run("compare", func(b *testing.B) {
		for b.Loop() {
			matchesName(&raw, names)
		}
	})
}
