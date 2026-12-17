package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSelectedHistoryEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s := openTest(t, path)
	now := time.Unix(1700000000, 0)
	a := Project{Key: "name:sketch", Name: "Sketch"}
	b := Project{Key: "local:poster", Name: "poster"}
	c := Project{Key: "local:client", Name: "client"}
	for i, p := range []Project{a, a, b} {
		session, err := s.Begin(p, now)
		if err != nil {
			t.Fatal(err)
		}
		elapsed := time.Duration(i+1) * 1500 * time.Millisecond
		now = now.Add(elapsed)
		if err := s.Save(session.ID, elapsed, now, true); err != nil {
			t.Fatal(err)
		}
	}
	check := func(n int, totals map[string]int64) {
		t.Helper()
		var count, projects int
		if err := s.db.QueryRow("SELECT COUNT(*),(SELECT COUNT(*) FROM projects) FROM sessions").Scan(&count, &projects); err != nil || count != n || projects != len(totals) {
			t.Fatal(count, projects, err)
		}
		for key, want := range totals {
			var got int64
			if err := s.db.QueryRow("SELECT total_active_ns/1000000 FROM projects WHERE document_key=?", key).Scan(&got); err != nil || got != want {
				t.Fatal(key, got, want, err)
			}
		}
	}
	selected := []int64{2}
	preview, err := ReviewHistory(path, selected, b, "")
	if err != nil || preview.Applied || preview.Token == "" || len(preview.Rows) != 1 {
		t.Fatal(preview, err)
	}
	check(3, map[string]int64{a.Key: 4500, b.Key: 4500})
	for _, ids := range [][]int64{{2, 2}, {1}, {55}, nil} {
		if _, err := ReviewHistory(path, ids, b, preview.Token); err == nil {
			t.Fatal("accepted selection", ids)
		}
	}
	if _, err := ReviewHistory(path, selected, c, preview.Token); err == nil {
		t.Fatal("accepted changed destination")
	}
	if _, err := ReviewHistory(path, selected, Project{}, preview.Token); err == nil {
		t.Fatal("used move token for deletion")
	}
	applied, err := ReviewHistory(path, selected, b, preview.Token)
	if err != nil || !applied.Applied {
		t.Fatal(applied, err)
	}
	if _, err := ReviewHistory(path, selected, b, preview.Token); err == nil {
		t.Fatal("accepted stale preview")
	}
	check(3, map[string]int64{a.Key: 1500, b.Key: 7500})
	apply := func(ids []int64, p Project) {
		t.Helper()
		view, err := ReviewHistory(path, ids, p, "")
		if err != nil {
			t.Fatal(err)
		}
		applied, err := ReviewHistory(path, ids, p, view.Token)
		if err != nil || !applied.Applied {
			t.Fatal(applied, err)
		}
	}
	apply([]int64{1, 3}, c)
	check(3, map[string]int64{b.Key: 3000, c.Key: 6000})
	apply([]int64{1, 2}, Project{})
	check(1, map[string]int64{c.Key: 4500})
	list, err := ReviewHistory(path, nil, Project{}, "")
	if err != nil || len(list.Rows) != 1 || list.Rows[0].ID != 3 {
		t.Fatal(list, err)
	}
}

func TestHistoryEditsAreAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s := openTest(t, path)
	at := time.Now()
	for i := 0; i < 3; i++ {
		session, err := s.Begin(Project{Key: "name:a", Name: "A"}, at)
		if err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			if err := s.Save(session.ID, time.Second, at.Add(time.Second), true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := ReviewHistory(path, []int64{3}, Project{}, ""); err == nil {
		t.Fatal("selected open row")
	}
	if _, err := s.db.Exec("CREATE TRIGGER abort_second BEFORE DELETE ON sessions WHEN OLD.id=2 BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	ids := []int64{1, 2}
	view, err := ReviewHistory(path, ids, Project{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReviewHistory(path, ids, Project{}, view.Token); err == nil {
		t.Fatal("expected failed delete")
	}
	list, err := ReviewHistory(path, nil, Project{}, "")
	if err != nil || len(list.Rows) != 2 {
		t.Fatal("partial delete", list, err)
	}
}
