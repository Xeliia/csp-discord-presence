package monitor

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CSPProcesses returns Paint and hub processes in the caller's Windows session.
func CSPProcesses() (map[uint32]string, error) {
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
		name := windows.UTF16ToString(entry.ExeFile[:])
		if ProcessRole(name) != "" {
			var sid uint32
			e := windows.ProcessIdToSessionId(entry.ProcessID, &sid)
			// A process can exit between the snapshot and the session check.
			if e == nil && sid == session {
				matches[entry.ProcessID] = name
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

// PaintWindows reports process presence separately from available captions.
// A dialog or other program in front cannot identify the active canvas.
func PaintWindows() (bool, []Window, error) {
	processes, err := CSPProcesses()
	if err != nil {
		return false, nil, err
	}
	for pid, name := range processes {
		if ProcessRole(name) != "paint" {
			delete(processes, pid)
		}
	}
	if len(processes) == 0 {
		return false, nil, nil
	}
	h, pid := ForegroundInfo()
	if _, ok := processes[pid]; !ok || h == 0 {
		return true, nil, nil
	}
	wins, err := VisibleWindows(processes, h, false)
	return true, wins, err
}
