package monitor

// Focus separates a known switch to another app from an unavailable foreground
// handle (for example, while Windows changes desktops).
type Focus uint8

const (
	FocusUnknown Focus = iota
	FocusPaint
	FocusOther
)

type Snapshot struct {
	Running  bool // Paint process only, independent of Clip Studio Start.
	MainMenu bool
	Focus    Focus
	Windows  []Window
}

// The launcher can keep its process and several helper windows alive when
// the main menu is gone. Never pass any launcher windows to document OCR.
func studioSnapshot(processes map[uint32]string, windows []Window, foregroundPID uint32) Snapshot {
	var s Snapshot
	for _, exe := range processes {
		if ProcessRole(exe) != "hub" {
			s.Running = true
		}
	}
	if foregroundPID != 0 {
		s.Focus = FocusOther
		if exe, ok := processes[foregroundPID]; ok && ProcessRole(exe) != "hub" {
			s.Focus = FocusPaint
		}
	}
	for _, w := range windows {
		if ProcessRole(processes[w.PID]) == "hub" {
			if w.Parent == 0 && !w.Minimized && (!s.Running || (w.Foreground && foregroundPID == w.PID)) &&
				(w.Title == "CLIP STUDIO" || w.Title == "CLIP STUDIO START") &&
				w.ClassName == "5704E805-3428-4095-8D0D-77ED48B10F70" {
				s.MainMenu = true
			}
			continue
		}
		s.Windows = append(s.Windows, w)
	}
	return s
}

// Window records metadata from a visible window in a CSP process.
type Window struct {
	HWND       uintptr
	PID        uint32
	Parent     uintptr
	ClassName  string
	Title      string
	Foreground bool
	Minimized  bool
}
