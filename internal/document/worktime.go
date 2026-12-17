package document

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// WorkTime is a direct reading of Paint's Information palette. An enabled
// reader with no current reading must never fall back to the SQLite counter.
type WorkTime struct {
	Enabled bool
	Known   bool
	Minutes int
}

func (v WorkTime) String() string {
	if !v.Known {
		return ""
	}
	if v.Minutes < 60 {
		return fmt.Sprintf("%dm", v.Minutes)
	}
	return fmt.Sprintf("%dh %02dm", v.Minutes/60, v.Minutes%60)
}

var workLine = regexp.MustCompile(`(?i)^work\s+time\s*:\s*(?:([0-9]{1,6})\s*h\s*)?([0-9]{1,2})\s*m$`)

// Each pass must include the label and units. Never repair a suspect digit
// or infer minutes from the application's session clock.
func parseWorkTime(text string) WorkTime {
	unknown := WorkTime{Enabled: true}
	count, minutes := 0, 0
	for _, line := range strings.Split(text, "\n") {
		m := workLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		h, _ := strconv.Atoi(m[1])
		mins, _ := strconv.Atoi(m[2])
		if mins > 59 || count > 0 && minutes != h*60+mins {
			return unknown
		}
		minutes = h*60 + mins
		count++
	}
	if count < 2 {
		return unknown
	}
	return WorkTime{Enabled: true, Known: true, Minutes: minutes}
}
