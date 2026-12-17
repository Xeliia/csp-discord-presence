package monitor

import "time"

// ActivityState represents the canonical high-level state of Clip Studio Paint.
type ActivityState string

const (
	// StateUnknown is an inconclusive sample, not an empty workspace.
	StateUnknown      ActivityState = ""
	StateCSPClosed    ActivityState = "CSPClosed"
	StateMainMenu     ActivityState = "MainMenu"
	StateCSPWorkspace ActivityState = "CSPWorkspace"
	StateDrawing      ActivityState = "Drawing"
	StateIdle         ActivityState = "Idle"
	StateBackground   ActivityState = "Background"
)

// Observation captures raw, point-in-time readings from OS/window detectors.
type Observation struct {
	CSPRunning        bool
	MainMenu          bool
	CSPForeground     bool
	Inconclusive      bool
	HasActiveDocument bool
	IdleDuration      time.Duration
}

// EvaluateState derives the canonical ActivityState from a single Observation.
// MainMenu represents Clip Studio Start and never credits a drawing.
func EvaluateState(obs Observation, idleThreshold time.Duration) ActivityState {
	if obs.MainMenu && !obs.CSPForeground {
		return StateMainMenu
	}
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
