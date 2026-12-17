package app

import (
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

type Sample struct {
	Observation monitor.Observation
	Canvas      document.Selection
	Pending     bool
}

// Sampler combines local readings without using public project labels as
// evidence that a document exists.
type Sampler struct {
	Windows   func() (monitor.Snapshot, error)
	Idle      func() (time.Duration, error)
	Documents document.Resolver
}

func (s *Sampler) Observe() (Sample, error) {
	snapshot, err := s.Windows()
	if err != nil {
		s.Documents.Resolve(monitor.Snapshot{})
		return Sample{}, err
	}
	canvas := s.Documents.Resolve(snapshot)
	obs := monitor.Observation{
		CSPRunning:        snapshot.Running,
		MainMenu:          snapshot.MainMenu,
		CSPForeground:     snapshot.Focus == monitor.FocusPaint,
		HasActiveDocument: canvas.HasCanvas(),
		Inconclusive:      !canvas.HasCanvas() && !canvas.Workspace,
	}
	if obs.CSPForeground && obs.HasActiveDocument {
		obs.IdleDuration, err = s.Idle()
		// Zero on failure must not be interpreted as fresh user input.
		obs.Inconclusive = err != nil
	}
	return Sample{Observation: obs, Canvas: canvas, Pending: s.Documents.Pending()}, nil
}
