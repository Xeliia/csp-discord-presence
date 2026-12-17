package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// A review covers the exact closed sessions selected for a move or deletion.
type HistoryRow struct {
	ID, ProjectID             int64
	Name, Key, Started, Ended string
	Elapsed                   time.Duration
}
type Review struct {
	Rows    []HistoryRow
	Token   string
	Applied bool
}

// ReviewHistory lists all sessions when ids is empty. With explicit IDs, a
// non-empty destination moves them and a zero destination deletes them.
// Preview and apply each take one SQLite snapshot. Stale previews cannot apply.
func ReviewHistory(path string, ids []int64, destination Project, confirm string) (Review, error) {
	if _, err := os.Stat(path); err != nil {
		return Review{}, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return Review{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		return Review{}, err
	}
	tx, err := db.Begin()
	if err != nil {
		return Review{}, err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return Review{}, err
	}
	if version != 1 {
		return Review{}, fmt.Errorf("unsupported history schema version %d", version)
	}
	query := `SELECT s.id,p.id,p.document_name,p.document_key,s.started_at,s.ended_at,s.active_ns
             FROM sessions s JOIN projects p ON s.project_id=p.id WHERE s.ended_at IS NOT NULL`
	var args []any
	if len(ids) > 0 {
		query += " AND s.id IN (" + strings.Repeat("?,", len(ids)-1) + "?)"
		for _, id := range ids {
			args = append(args, id)
		}
	} else if confirm != "" || destination.Key != "" {
		return Review{}, errors.New("select individual sessions before editing")
	}
	rows, err := tx.Query(query+" ORDER BY s.id", args...)
	if err != nil {
		return Review{}, err
	}
	defer rows.Close()
	var review Review
	affected := map[int64]bool{}
	for rows.Next() {
		var r HistoryRow
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Name, &r.Key, &r.Started, &r.Ended, &r.Elapsed); err != nil {
			return Review{}, err
		}
		review.Rows = append(review.Rows, r)
		affected[r.ProjectID] = true
	}
	if err := rows.Err(); err != nil {
		return Review{}, err
	}
	if len(ids) == 0 {
		return review, nil
	}
	if len(ids) != len(review.Rows) {
		return Review{}, errors.New("select existing, distinct, closed session IDs")
	}
	data, err := json.Marshal(struct {
		Rows []HistoryRow
		To   Project
	}{review.Rows, destination})
	if err != nil {
		return Review{}, err
	}
	hash := sha256.Sum256(data)
	review.Token = fmt.Sprintf("%x", hash[:8])
	if confirm == "" {
		return review, nil
	}
	if confirm != review.Token {
		return Review{}, errors.New("selection or destination changed, preview again")
	}

	var target int64
	if destination.Key != "" {
		first := review.Rows[0]
		_, err = tx.Exec(`INSERT INTO projects(document_key,document_name,created_at,last_active_at)
            VALUES(?,?,?,?) ON CONFLICT(document_key) DO NOTHING`, destination.Key, destination.Name, first.Started, first.Ended)
		if err != nil {
			return Review{}, err
		}
		if err = tx.QueryRow("SELECT id FROM projects WHERE document_key=?", destination.Key).Scan(&target); err != nil {
			return Review{}, err
		}
		affected[target] = true
	}
	for _, r := range review.Rows {
		if target == 0 {
			_, err = tx.Exec("DELETE FROM sessions WHERE id=?", r.ID)
		} else {
			_, err = tx.Exec("UPDATE sessions SET project_id=? WHERE id=?", target, r.ID)
		}
		if err != nil {
			return Review{}, err
		}
	}
	for id := range affected {
		if _, err = tx.Exec("DELETE FROM projects WHERE id=? AND NOT EXISTS (SELECT 1 FROM sessions WHERE project_id=?)", id, id); err != nil {
			return Review{}, err
		}
		_, err = tx.Exec(`UPDATE projects SET
            total_active_ns=(SELECT sum(active_ns) FROM sessions WHERE project_id=projects.id),
            created_at=(SELECT started_at FROM sessions WHERE project_id=projects.id ORDER BY id LIMIT 1),
            last_active_at=(SELECT checkpoint_at FROM sessions WHERE project_id=projects.id ORDER BY id DESC LIMIT 1)
            WHERE id=?`, id)
		if err != nil {
			return Review{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Review{}, err
	}
	review.Applied = true
	return review, nil
}
