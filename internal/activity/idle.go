package activity

import "time"

// calcIdleDuration computes elapsed idle time from two 32-bit Windows
// GetTickCount values, handling 49.7-day uint32 wraparound cleanly.
func calcIdleDuration(nowTick32, lastInputTick32 uint32) time.Duration {
	diffMs := nowTick32 - lastInputTick32
	return time.Duration(diffMs) * time.Millisecond
}
