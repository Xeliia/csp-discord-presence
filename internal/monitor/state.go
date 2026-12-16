package monitor

import "time"

// ActivityState represents the canonical high-level state of Clip Studio Paint.
type ActivityState string

const (
	StateCSPClosed    ActivityState = "CSPClosed"
	StateCSPWorkspace ActivityState = "CSPWorkspace"
	StateDrawing      ActivityState = "Drawing"
	StateIdle         ActivityState = "Idle"
	StateBackground   ActivityState = "Background"
)

// Observation captures raw, point-in-time readings from OS/window detectors.
type Observation struct {
	CSPRunning        bool
	CSPForeground     bool
	HasActiveDocument bool
	IdleDuration      time.Duration
}

// EvaluateState derives the canonical ActivityState from a single Observation.
// Precedence: CSPClosed > CSPWorkspace > Background > Idle > Drawing.
func EvaluateState(obs Observation, idleThreshold time.Duration) ActivityState {
	if !obs.CSPRunning {
		return StateCSPClosed
	}
	if !obs.HasActiveDocument {
		return StateCSPWorkspace
	}
	if !obs.CSPForeground {
		return StateBackground
	}
	if idleThreshold > 0 && obs.IdleDuration >= idleThreshold {
		return StateIdle
	}
	return StateDrawing
}
