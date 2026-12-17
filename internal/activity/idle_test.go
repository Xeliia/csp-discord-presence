package activity

import (
	"math"
	"testing"
	"time"
)

func TestCalcIdleDuration(t *testing.T) {
	tests := []struct {
		name      string
		now       uint32
		lastInput uint32
		want      time.Duration
	}{
		{
			name:      "normal elapsed time",
			now:       15_000,
			lastInput: 10_250,
			want:      4750 * time.Millisecond,
		},
		{
			name:      "zero elapsed",
			now:       42,
			lastInput: 42,
			want:      0,
		},
		{
			name:      "uint32 wraparound across MaxUint32",
			now:       500,
			lastInput: math.MaxUint32 - 999,
			want:      1500 * time.Millisecond,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := calcIdleDuration(tc.now, tc.lastInput); got != tc.want {
				t.Fatalf("calcIdleDuration(%d, %d) = %v, want %v", tc.now, tc.lastInput, got, tc.want)
			}
		})
	}
}
