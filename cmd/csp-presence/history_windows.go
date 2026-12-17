package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

func historyPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "CSPPresence", "history.db"), nil
}

// A separate random key keeps a copied database from being a dictionary of
// known canvas names. Anyone with both files could still guess names.
func historyKey(create bool) ([]byte, error) {
	path, err := historyPath()
	if err != nil {
		return nil, err
	}
	path = filepath.Join(filepath.Dir(path), "history.key")
	key, err := os.ReadFile(path)
	if create && os.IsNotExist(err) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		_, err = f.Write(key)
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return key, nil
	}
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("invalid history.key, restore the original key to resume private history")
	}
	return key, nil
}

func manageHistory(out io.Writer, o options) error {
	path, err := historyPath()
	if err != nil {
		return err
	}
	if _, err = os.Stat(path); os.IsNotExist(err) {
		return errors.New("no local history yet")
	}
	var ids []int64
	if o.sessions != "" {
		for _, item := range strings.Split(o.sessions, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
			if err != nil || id <= 0 {
				return errors.New("use comma-separated positive session IDs")
			}
			ids = append(ids, id)
		}
	}
	var target storage.Project
	if o.history == "move" {
		if o.Tracking.Private {
			o.identity.PrivateKey, err = historyKey(false)
			if err != nil {
				return err
			}
		}
		target, err = o.identity.Local(o.to)
		if err != nil {
			return err
		}
	}
	result, err := storage.ReviewHistory(path, ids, target, o.confirm)
	if err != nil {
		return err
	}
	if result.Applied {
		fmt.Fprintf(out, "Applied %s to %d session(s).\n", o.history, len(result.Rows))
		return nil
	}
	projectTotals := make(map[int64]time.Duration)
	if o.history == "list" {
		for _, row := range result.Rows {
			projectTotals[row.ProjectID] += row.Elapsed
		}
		fmt.Fprintln(out, "Session   Project   Start (local)       Duration     Project total   Label")
	} else {
		fmt.Fprintln(out, "Session   Project   Start (local)       Duration     Label")
	}
	var total time.Duration
	for _, row := range result.Rows {
		start, err := time.Parse(time.RFC3339Nano, row.Started)
		if err != nil {
			return err
		}
		label := row.Name
		if o.Tracking.Private {
			label = "(hidden)"
		}
		fmt.Fprintf(out, "%-9d %-9d %-19s %-12s ", row.ID, row.ProjectID, start.Local().Format("2006-01-02 15:04"), row.Elapsed.Round(time.Second))
		if o.history == "list" {
			fmt.Fprintf(out, "%-15s ", projectTotals[row.ProjectID].Round(time.Second))
		}
		fmt.Fprintf(out, "%q\n", label)
		total += row.Elapsed
	}
	if result.Token != "" {
		action := "Delete"
		if o.history == "move" {
			action = fmt.Sprintf("Move to %q,", target.Name)
		}
		fmt.Fprintf(out, "%s %d session(s), %v total. No changes made.\n", action, len(result.Rows), total.Round(time.Second))
		fmt.Fprintf(out, "To apply, repeat this command with -confirm %s\n", result.Token)
	}
	return nil
}
