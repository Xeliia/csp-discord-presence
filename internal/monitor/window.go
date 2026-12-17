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
	Running bool
	Focus   Focus
	Windows []Window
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
