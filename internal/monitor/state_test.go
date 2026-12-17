package monitor

import (
	"testing"
	"time"
)

func TestEvaluateState(t *testing.T) {
	threshold := 5 * time.Minute

	tests := []struct {
		name string
		obs  Observation
		want ActivityState
	}{
		{
			name: "unreadable canvas is not a confirmed workspace",
			obs:  Observation{CSPRunning: true, Inconclusive: true},
			want: StateUnknown,
		},
		{
			name: "csp closed takes precedence over everything",
			obs: Observation{
				CSPRunning:        false,
				Inconclusive:      true,
				CSPForeground:     true,
				HasActiveDocument: true,
				IdleDuration:      0,
			},
			want: StateCSPClosed,
		},
		{
			name: "running without document is workspace",
			obs: Observation{
				CSPRunning:        true,
				CSPForeground:     true,
				HasActiveDocument: false,
				IdleDuration:      0,
			},
			want: StateCSPWorkspace,
		},
		{
			name: "document open while another app is foreground is background, not idle",
			obs: Observation{
				CSPRunning:        true,
				CSPForeground:     false,
				HasActiveDocument: true,
				IdleDuration:      10 * time.Minute,
			},
			want: StateBackground,
		},
		{
			name: "foreground document under threshold is drawing",
			obs: Observation{
				CSPRunning:        true,
				CSPForeground:     true,
				HasActiveDocument: true,
				IdleDuration:      4*time.Minute + 59*time.Second,
			},
			want: StateDrawing,
		},
		{
			name: "foreground document at or past threshold is idle",
			obs: Observation{
				CSPRunning:        true,
				CSPForeground:     true,
				HasActiveDocument: true,
				IdleDuration:      5 * time.Minute,
			},
			want: StateIdle,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateState(tc.obs, threshold)
			if got != tc.want {
				t.Fatalf("EvaluateState(%+v) = %q, want %q", tc.obs, got, tc.want)
			}
		})
	}
}
