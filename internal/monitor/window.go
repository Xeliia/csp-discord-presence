package monitor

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
