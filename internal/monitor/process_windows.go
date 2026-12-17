package monitor

import (
	"bytes"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CSPProcesses returns Paint and hub processes in the caller's Windows session.
func CSPProcesses() (map[uint32]string, error) {
	return processesMatching([]string{"CLIPStudioPaint.exe", "CLIPStudio.exe"})
}

// Tool Help returns a fixed UTF-16 buffer for every process. Most names are
// ASCII. Compare those on the stack and keep Unicode case folding for others.
func matchesName(raw *[windows.MAX_PATH]uint16, names []string) bool {
	var buf [windows.MAX_PATH]byte
	name := buf[:0]
	for _, ch := range raw {
		if ch == 0 {
			break
		}
		if ch > 127 {
			name = []byte(windows.UTF16ToString(raw[:]))
			break
		}
		name = append(name, byte(ch))
	}
	for _, target := range names {
		if bytes.EqualFold(name, []byte(target)) {
			return true
		}
	}
	return false
}

func processesMatching(names []string) (map[uint32]string, error) {
	var session uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &session); err != nil {
		return nil, fmt.Errorf("current session: %w", err)
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	matches := make(map[uint32]string)
	err = windows.Process32First(snap, &entry)
	for err == nil {
		if matchesName(&entry.ExeFile, names) {
			var sid uint32
			e := windows.ProcessIdToSessionId(entry.ProcessID, &sid)
			// A process can exit between the snapshot and the session check.
			if e == nil && sid == session {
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
	processes, err := processesMatching(names)
	return len(processes) > 0, err
}

// PaintWindows keeps Paint windows available for identity checks after a focus
// change. It never reads the caption of the foreground app outside Paint.
func PaintWindows(names []string) (Snapshot, error) {
	processes, err := processesMatching(names)
	if err != nil {
		return Snapshot{}, err
	}
	if len(processes) == 0 {
		return Snapshot{}, nil
	}
	s := Snapshot{Running: true}
	h, pid := ForegroundInfo()
	if h == 0 || pid == 0 {
		return s, nil
	}
	s.Windows, err = VisibleWindows(processes, h, false)
	if err != nil {
		return Snapshot{}, err
	}
	if current, owner := ForegroundInfo(); current != h || owner != pid {
		return s, nil
	}
	if _, ok := processes[pid]; ok {
		s.Focus = FocusPaint
	} else {
		s.Focus = FocusOther
	}
	return s, nil
}
