package monitor

import "strings"

// The hub is useful during discovery, but it cannot indicate a painting session.
func ProcessRole(exeName string) string {
	switch strings.ToLower(exeName) {
	case "clipstudiopaint.exe":
		return "paint"
	case "clipstudio.exe":
		return "hub"
	default:
		return ""
	}
}
