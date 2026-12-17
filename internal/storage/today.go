package storage

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Progress is the absolute duration in the current session, including time
// already checkpointed to SQLite. No canvas labels cross the tray boundary.
type Progress struct {
	ID      int64
	Elapsed time.Duration
}

type Day struct {
	Duration           time.Duration
	Sessions, Projects int
}

// Today reads only timing data, on demand, from a separate read-only connection.
// A missing history is an empty day. Never create a database by opening a menu.
func Today(path string, now time.Time, live Progress) (Day, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Day{}, nil
	} else if err != nil {
		return Day{}, err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Day{}, err
	}
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(absolute), "/"), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return Day{}, err
	}
	defer db.Close()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	// Include the live row even if the latest checkpoint preceded midnight.
	rows, err := db.Query(`SELECT id,project_id,started_at,active_ns FROM sessions
        WHERE checkpoint_at>=? OR id=?`, start.UTC().Format(time.DateOnly), live.ID)
	if err != nil {
		return Day{}, err
	}
	defer rows.Close()
	var d Day
	seen := make(map[int64]bool)
	for rows.Next() {
		var id, project int64
		var stamp string
		var elapsed time.Duration
		if err := rows.Scan(&id, &project, &stamp, &elapsed); err != nil {
			return Day{}, err
		}
		since, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return Day{}, fmt.Errorf("invalid session time: %w", err)
		}
		if id == live.ID {
			elapsed = max(elapsed, live.Elapsed)
		}
		// Each row is one continuous period. Clip using the credited duration
		// so a wall clock jump or an interrupted session cannot add time.
		end := since.Add(elapsed)
		if end.After(now) {
			end = now
		}
		if since.Before(start) {
			since = start
		}
		if end.After(since) {
			d.Duration += end.Sub(since)
			d.Sessions++
			seen[project] = true
		}
	}
	d.Projects = len(seen)
	return d, rows.Err()
}
