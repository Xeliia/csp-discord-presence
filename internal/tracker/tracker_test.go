package tracker

import (
	"strings"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

func TestProjectIdentity(t *testing.T) {
	tr := new(Tracker)
	for _, name := range []string{"", " Illustration ", "Illustration1", "untitled-3", "Canvas 42", "C:/private.clip"} {
		if got := tr.project(document.Result{Name: name}); got.Key != "" {
			t.Fatal(got)
		}
	}
	tr.TrackUnsaved = true
	if got := tr.project(document.Result{Name: "Illustration1"}); !strings.HasPrefix(got.Key, "temp:") {
		t.Fatal(got)
	}
	doc := document.Result{Name: "  海 ART  ", Source: "caption", Width: 12, Height: 34}
	want := storage.Project{Name: "海 ART", Key: "name:海 art", Width: 12, Height: 34}
	if got := tr.project(doc); got != want {
		t.Fatal(got)
	}
	doc.Source = "ocr"
	want.Width, want.Height = 0, 0
	if got := tr.project(doc); got != want {
		t.Fatal(got)
	}
}

func TestContinuous(t *testing.T) {
	now := time.Now()
	if Continuous(time.Time{}, now, 2*time.Second) {
		t.Fatal("missing previous tick")
	}
	for delta, want := range map[time.Duration]bool{
		-time.Second: false, 2 * time.Second: true, 6 * time.Second: true,
		6*time.Second + time.Nanosecond: false, time.Hour: false,
	} {
		if Continuous(now, now.Add(delta), 2*time.Second) != want {
			t.Fatal(delta)
		}
	}
}

type checkpoint struct {
	id      int64
	elapsed time.Duration
	at      time.Time
	finish  bool
}
type recordingStore struct {
	sessions int64
	saves    []checkpoint
}

func (s *recordingStore) Begin(_ storage.Project, _ time.Time) (storage.Session, error) {
	s.sessions++
	return storage.Session{ID: s.sessions, PriorTotal: time.Hour}, nil
}
func (s *recordingStore) Save(id int64, elapsed time.Duration, at time.Time, finish bool) error {
	s.saves = append(s.saves, checkpoint{id, elapsed, at, finish})
	return nil
}

func TestDrawingCheckpoints(t *testing.T) {
	s := new(recordingStore)
	tr := Tracker{History: s}
	start := time.Now()
	doc := document.Result{Name: "Sketch"}
	for d := time.Duration(0); d <= 62*time.Second; d += 2 * time.Second {
		total, err := tr.Record(start.Add(d), doc, d == 0)
		if err != nil || total != time.Hour+d {
			t.Fatal(total, err)
		}
	}
	if len(s.saves) != 1 || s.saves[0] != (checkpoint{1, time.Minute, start.Add(time.Minute), false}) {
		t.Fatal(s.saves)
	}
	if total, err := tr.Record(start.Add(time.Hour), doc, true); err != nil || total != time.Hour {
		t.Fatal(total, err)
	}
	if len(s.saves) != 2 || s.saves[1] != (checkpoint{1, 62 * time.Second, start.Add(62 * time.Second), true}) {
		t.Fatal(s.saves)
	}
	if err := tr.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := tr.Stop(); err != nil || len(s.saves) != 3 || !s.saves[2].finish {
		t.Fatal(s.saves, err)
	}
}
