package monitor

import "testing"

func TestLauncherRequiresMainWindow(t *testing.T) {
	hub := Window{PID: 12, ClassName: "5704E805-3428-4095-8D0D-77ED48B10F70", Title: "CLIP STUDIO"}
	helper := hub
	helper.ClassName += "-helper"
	procs := map[uint32]string{12: "CLIPStudio.exe"}
	for _, wins := range [][]Window{nil, {helper}} {
		if s := studioSnapshot(procs, wins, 99); s.MainMenu || s.Running || len(s.Windows) > 0 {
			t.Fatal("hidden launcher", s)
		}
	}
	check := func(menu, paint bool, pid uint32) {
		t.Helper()
		s := studioSnapshot(procs, []Window{hub, helper}, pid)
		if s.MainMenu != menu || s.Running != paint || len(s.Windows) != 0 {
			t.Fatal("wrong window classification", s)
		}
	}
	check(true, false, 99)
	hub.Minimized = true
	check(false, false, 99)
	hub.Minimized = false
	procs[22] = "CLIPStudioPaint.exe"
	check(false, true, 22)
	check(false, true, 99)
	hub.Foreground = true
	check(true, true, 12)
	check(false, true, 0)
}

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
