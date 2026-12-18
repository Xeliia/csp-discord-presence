package monitor

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	sessionOnce sync.Once
	sessionID   uint32
	sessionErr  error
)

func currentSessionID() (uint32, error) {
	sessionOnce.Do(func() {
		sessionErr = windows.ProcessIdToSessionId(uint32(os.Getpid()), &sessionID)
		if sessionErr != nil {
			sessionErr = fmt.Errorf("current session: %w", sessionErr)
		}
	})
	return sessionID, sessionErr
}

// CSPProcesses returns Paint and hub processes in the caller's Windows session.
func CSPProcesses() (map[uint32]string, error) {
	return processesMatching([]string{"CLIPStudioPaint.exe", "CLIPStudio.exe"}, "")
}

func equalFoldASCII(b []byte, target string) bool {
	if len(b) != len(target) {
		return false
	}
	for i, c := range b {
		t := target[i]
		if t > 127 {
			return strings.EqualFold(string(b), target)
		}
		if c == t {
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if t >= 'A' && t <= 'Z' {
			t += 'a' - 'A'
		}
		if c != t {
			return false
		}
	}
	return true
}

func matchesName(raw *[windows.MAX_PATH]uint16, names []string) bool {
	return matchesNameExtra(raw, names, "")
}

// Tool Help returns a fixed UTF-16 buffer for every process. Most names are
// ASCII. Compare those on the stack and keep Unicode case folding for others.
func matchesNameExtra(raw *[windows.MAX_PATH]uint16, names []string, extra string) bool {
	var buf [windows.MAX_PATH]byte
	name := buf[:0]
	for _, ch := range raw {
		if ch == 0 {
			break
		}
		if ch > 127 {
			decoded := windows.UTF16ToString(raw[:])
			for _, target := range names {
				if strings.EqualFold(decoded, target) {
					return true
				}
			}
			return extra != "" && strings.EqualFold(decoded, extra)
		}
		name = append(name, byte(ch))
	}
	for _, target := range names {
		if equalFoldASCII(name, target) {
			return true
		}
	}
	return extra != "" && equalFoldASCII(name, extra)
}

func processesMatching(names []string, extra string) (map[uint32]string, error) {
	session, err := currentSessionID()
	if err != nil {
		return nil, err
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var matches map[uint32]string
	err = windows.Process32First(snap, &entry)
	for err == nil {
		if matchesNameExtra(&entry.ExeFile, names, extra) {
			var sid uint32
			e := windows.ProcessIdToSessionId(entry.ProcessID, &sid)
			// A process can exit between the snapshot and the session check.
			if e == nil && sid == session {
				if matches == nil {
					matches = make(map[uint32]string, 2)
				}
				matches[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
			} else if e != nil && e != windows.ERROR_INVALID_PARAMETER {
				return nil, fmt.Errorf("process session: %w", e)
			}
		}
		err = windows.Process32Next(snap, &entry)
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return nil, fmt.Errorf("enumerating processes: %w", err)
	}
	return matches, nil
}

// PaintRunning checks process presence only, including while tracking is paused.
func PaintRunning(names []string) (bool, error) {
	processes, err := processesMatching(names, "")
	return len(processes) > 0, err
}

// PaintWindows scans Paint and Start in one snapshot. Only Paint windows can
// reach the document detector, even when the launcher has focus.
func PaintWindows(names []string) (Snapshot, error) {
	processes, err := processesMatching(names, "CLIPStudio.exe")
	if err != nil {
		return Snapshot{}, err
	}
	if len(processes) == 0 {
		return Snapshot{}, nil
	}
	h, pid := ForegroundInfo()
	wins, err := VisibleWindows(processes, h, false)
	if err != nil {
		return Snapshot{}, err
	}
	if current, owner := ForegroundInfo(); current != h || owner != pid {
		return studioSnapshot(processes, wins, 0), nil
	}
	return studioSnapshot(processes, wins, pid), nil
}
