package monitor

import "time"

// ActivityState represents the canonical high-level state of Clip Studio Paint.
type ActivityState string

const (
	// StateUnknown is an inconclusive sample, not an empty workspace.
	StateUnknown      ActivityState = ""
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
	Inconclusive      bool
	HasActiveDocument bool
	IdleDuration      time.Duration
}

// EvaluateState derives the canonical ActivityState from a single Observation.
// Precedence: CSPClosed > CSPWorkspace > Background > Idle > Drawing.
func EvaluateState(obs Observation, idleThreshold time.Duration) ActivityState {
	if !obs.CSPRunning {
		return StateCSPClosed
	}
	if obs.Inconclusive {
		return StateUnknown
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
