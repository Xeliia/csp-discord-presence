package storage

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestCheckpoints(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "history.db"))
	for pragma, want := range map[string]string{"journal_mode": "wal", "foreign_keys": "1", "user_version": "1"} {
		var got string
		if err := s.db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: %q, %v", pragma, got, err)
		}
	}
	at := time.Now()
	project := Project{"name:art", "Art", 123, 456}
	first, err := s.Begin(project, at)
	if err != nil || first.PriorTotal != 0 {
		t.Fatal(first, err)
	}
	for _, d := range []time.Duration{time.Minute, time.Minute, 61 * time.Second} {
		if err := s.Save(first.ID, d, at.Add(d), false); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Save(first.ID, time.Second, at, false); err == nil {
		t.Fatal("accepted regressing checkpoint")
	}
	elapsed := 61500 * time.Millisecond
	if err := s.Save(first.ID, elapsed, at.Add(elapsed), true); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(first.ID, 2*time.Minute, at.Add(2*time.Minute), true); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("closed session changed", err)
	}
	project.Width, project.Height = 0, 0
	second, err := s.Begin(project, at.Add(time.Hour))
	if err != nil || second.PriorTotal != elapsed {
		t.Fatal(second, err)
	}
	end := at.Add(time.Hour + 500*time.Millisecond)
	if err := s.Save(second.ID, 500*time.Millisecond, end, true); err != nil {
		t.Fatal(err)
	}
	var total, width int
	var last string
	err = s.db.QueryRow("SELECT total_active_seconds, canvas_width, last_active_at FROM projects").Scan(&total, &width, &last)
	if err != nil || total != 62 || width != 123 || last != end.UTC().Format(time.RFC3339Nano) {
		t.Fatal(total, width, last, err)
	}
}

func TestCheckpointRollback(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "history.db"))
	at := time.Now()
	session, err := s.Begin(Project{Key: "name:test", Name: "Test"}, at)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec("CREATE TRIGGER fail BEFORE UPDATE ON projects BEGIN SELECT RAISE(ABORT, 'write failed'); END")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Save(session.ID, time.Minute, at.Add(time.Minute), true); err == nil {
		t.Fatal("expected failure")
	}
	var active int
	err = s.db.QueryRow("SELECT active_seconds FROM sessions WHERE ended_at IS NULL").Scan(&active)
	if err != nil || active != 0 {
		t.Fatal("partial save", active, err)
	}
}

func TestFullDatabaseRollsBackAndRecovers(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "history.db"))
	// Limit this disposable database only. Never fill the host volume.
	if _, err := s.db.Exec("PRAGMA max_page_count=1"); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	_, err := s.Begin(Project{Key: "name:test", Name: string(make([]byte, 128*1024))}, at)
	if !Retryable(err) {
		t.Fatal("expected SQLITE_FULL", err)
	}
	if _, err := s.db.Exec("PRAGMA max_page_count=1000"); err != nil {
		t.Fatal(err)
	}
	session, err := s.Begin(Project{Key: "name:test", Name: "Test"}, at)
	if err != nil || session.PriorTotal != 0 {
		t.Fatal(session, err)
	}
	if err := s.Save(session.ID, time.Second, at.Add(time.Second), true); err != nil {
		t.Fatal(err)
	}
}

func TestCrashRecovery(t *testing.T) {
	at := time.Unix(1700000000, 0)
	checkpoint := at.Add(time.Minute)
	p := Project{Key: "name:test", Name: "Test"}
	if path := os.Getenv("CSP_TEST_CRASH_HISTORY"); path != "" {
		s := openTest(t, path)
		session, err := s.Begin(p, at)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Save(session.ID, time.Minute, checkpoint, false); err != nil {
			t.Fatal(err)
		}
		os.Exit(23) // Simulate abrupt exit without closing the session or DB.
	}
	path := filepath.Join(t.TempDir(), "history.db")
	child := exec.Command(os.Args[0], "-test.run=^TestCrashRecovery$")
	child.Env = append(os.Environ(), "CSP_TEST_CRASH_HISTORY="+path)
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("child: %v %s", err, output)
	}
	s, err := ForWatcher(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.db == nil {
		t.Fatal("leftover WAL did not trigger recovery at startup")
	}
	var integrity, end string
	if err := s.db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatal(integrity, err)
	}
	if err := s.db.QueryRow("SELECT ended_at FROM sessions").Scan(&end); err != nil || end != checkpoint.UTC().Format(time.RFC3339Nano) {
		t.Fatal(end, err)
	}
	resumed, err := s.Begin(p, at.Add(24*time.Hour))
	if err != nil || resumed.PriorTotal != time.Minute {
		t.Fatal(resumed, err)
	}
}

func TestDormantHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	p := Project{Key: "name:a", Name: "A"}
	at := time.Now()
	for launch := 0; launch < 2; launch++ {
		s, err := ForWatcher(path)
		if err != nil {
			t.Fatal(err)
		}
		if s.db != nil {
			t.Fatal("opened SQLite before drawing")
		}
		for i := 0; i < 2; i++ {
			session, err := s.Begin(p, at)
			if err != nil || session.PriorTotal != time.Duration(launch*2+i)*time.Second {
				t.Fatal(session, err)
			}
			at = at.Add(time.Second)
			if err := s.Save(session.ID, time.Second, at, true); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil || s.db != nil {
				t.Fatal("close", err)
			}
		}
	}
}

func TestFutureSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s := openTest(t, path)
	if _, err := s.db.Exec("PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if store, err := Open(path); err == nil {
		store.Close()
		t.Fatal("accepted newer schema")
	}
}
