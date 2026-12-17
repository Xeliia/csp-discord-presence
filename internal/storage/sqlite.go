// Package storage persists drawing sessions for the single-instance watcher.
package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type Store struct {
	db   *sql.DB
	path string
}

type Project struct {
	Key, Name     string
	Width, Height int
}

type Session struct {
	ID         int64
	PriorTotal time.Duration
}

const schemaV1 = `
CREATE TABLE projects (
    id INTEGER PRIMARY KEY,
    document_key TEXT NOT NULL UNIQUE,
    document_name TEXT NOT NULL,
    canvas_width INTEGER,
    canvas_height INTEGER,
    total_active_ns INTEGER NOT NULL DEFAULT 0 CHECK(total_active_ns >= 0),
    total_active_seconds INTEGER GENERATED ALWAYS AS (total_active_ns / 1000000000),
    created_at TEXT NOT NULL,
    last_active_at TEXT NOT NULL
);
CREATE TABLE sessions (
    id INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id),
    started_at TEXT NOT NULL,
    checkpoint_at TEXT NOT NULL,
    ended_at TEXT,
    active_ns INTEGER NOT NULL DEFAULT 0 CHECK(active_ns >= 0),
    active_seconds INTEGER GENERATED ALWAYS AS (active_ns / 1000000000)
);
CREATE INDEX idx_sessions_project_id ON sessions(project_id);
CREATE INDEX idx_sessions_open ON sessions(ended_at) WHERE ended_at IS NULL;
PRAGMA user_version = 1;`

// ForWatcher defers opening SQLite until the first tracked canvas.
// A leftover WAL can contain a crashed session. Recover it immediately. Open
// also checks for unfinished rows every time tracking starts, even without a WAL.
func ForWatcher(path string) (*Store, error) {
	if _, err := os.Stat(path + "-wal"); os.IsNotExist(err) {
		return &Store{path: path}, nil
	}
	s, err := Open(path)
	if Retryable(err) {
		// A writer can still be holding the WAL during startup. Begin will
		// retry initialization before opening the next session.
		return &Store{path: path}, nil
	}
	return s, err
}

// Retryable recognizes extended result codes by their SQLite primary code.
func Retryable(err error) bool {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return false
	}
	switch e.Code() & 0xff {
	case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED, sqlite3.SQLITE_FULL:
		return true
	}
	return false
}

func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if err := s.connect(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) connect() error {
	if s.db != nil {
		return nil
	}
	db, err := sql.Open("sqlite", s.path)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if err := initialize(db); err != nil {
		db.Close()
		return err
	}
	s.db = db
	return nil
}

// Close releases SQLite's connection and cache. Begin reconnects when Paint
// returns. Store operations run serially on the watcher loop.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func initialize(db *sql.DB) error {
	if _, err := db.Exec("PRAGMA busy_timeout = 250; PRAGMA foreign_keys = ON"); err != nil {
		return err
	}
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode = WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return errors.New("SQLite WAL mode unavailable")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err := tx.Exec(schemaV1); err != nil {
			return err
		}
	case 1:
	default:
		return fmt.Errorf("unsupported history schema version %d", version)
	}
	// The prior watcher exited before closing. Its last committed checkpoint
	// already includes the corresponding project credit.
	if _, err := tx.Exec("UPDATE sessions SET ended_at = checkpoint_at WHERE ended_at IS NULL"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Begin(p Project, at time.Time) (Session, error) {
	if err := s.connect(); err != nil {
		return Session{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	stamp := at.UTC().Format(time.RFC3339Nano)
	var projectID int64
	var session Session
	err = tx.QueryRow(`
        INSERT INTO projects(document_key, document_name, canvas_width, canvas_height, created_at, last_active_at)
        VALUES (?, ?, NULLIF(?, 0), NULLIF(?, 0), ?, ?)
        ON CONFLICT(document_key) DO UPDATE SET
            document_name = excluded.document_name,
            canvas_width = COALESCE(excluded.canvas_width, projects.canvas_width),
            canvas_height = COALESCE(excluded.canvas_height, projects.canvas_height),
            last_active_at = excluded.last_active_at
        RETURNING id, total_active_ns`, p.Key, p.Name, p.Width, p.Height, stamp, stamp).Scan(&projectID, &session.PriorTotal)
	if err != nil {
		return Session{}, err
	}
	err = tx.QueryRow("INSERT INTO sessions(project_id, started_at, checkpoint_at) VALUES (?, ?, ?) RETURNING id",
		projectID, stamp, stamp).Scan(&session.ID)
	if err != nil {
		return Session{}, err
	}
	return session, tx.Commit()
}

// Save uses the absolute elapsed duration so retrying a checkpoint cannot
// double-credit time. Both the session and its project advance atomically.
func (s *Store) Save(id int64, elapsed time.Duration, at time.Time, finish bool) error {
	if s.db == nil {
		return sql.ErrConnDone
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var projectID int64
	var previous time.Duration
	err = tx.QueryRow("SELECT project_id, active_ns FROM sessions WHERE id = ? AND ended_at IS NULL", id).Scan(&projectID, &previous)
	if err != nil {
		return err
	}
	if elapsed < previous {
		return errors.New("drawing duration decreased")
	}
	stamp := at.UTC().Format(time.RFC3339Nano)
	var end any
	if finish {
		end = stamp
	}
	if _, err := tx.Exec("UPDATE sessions SET active_ns = ?, checkpoint_at = ?, ended_at = ? WHERE id = ?", elapsed, stamp, end, id); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE projects SET total_active_ns = total_active_ns + ?, last_active_at = ? WHERE id = ?", elapsed-previous, stamp, projectID); err != nil {
		return err
	}
	return tx.Commit()
}
