package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	runName = "CSPPresence"
)

// Ordinary watcher launches never inspect or modify login registration.
func manageStartup(o options) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	enable := o.startup == "apply" && o.General.StartWithWindows
	access := uint32(registry.QUERY_VALUE)
	if o.startup != "status" {
		access |= registry.SET_VALUE
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, access)
	if errors.Is(err, registry.ErrNotExist) {
		if !enable {
			fmt.Println("Windows startup is disabled.")
			return nil
		}
		key, _, err = registry.CreateKey(registry.CURRENT_USER, runKey, access)
	}
	if err != nil {
		return err
	}
	defer key.Close()
	message, err := syncStartup(key, exe, o.path, enable, o.startup == "status")
	if err == nil {
		fmt.Println(message)
	}
	return err
}

type loginKey interface {
	GetStringValue(string) (string, uint32, error)
	SetStringValue(string, string) error
	DeleteValue(string) error
}

func syncStartup(key loginKey, exe, path string, enable, status bool) (string, error) {
	existing, _, err := key.GetStringValue(runName)
	exists := err == nil
	if !exists && !errors.Is(err, registry.ErrNotExist) {
		return "", err
	}
	// Windows paths cannot contain quotes. Always quote both absolute paths.
	prefix := `"` + exe + `" -config "`
	if exists && (!strings.HasPrefix(existing, prefix) || !strings.HasSuffix(existing, `"`) || strings.Count(existing, `"`) != 4) {
		return "", errors.New("CSPPresence login entry belongs to another command or installation, leaving it unchanged")
	}
	if status {
		if exists {
			return "Windows startup is enabled for this executable.", nil
		}
		return "Windows startup is disabled.", nil
	}
	if !enable {
		if exists {
			if err := key.DeleteValue(runName); err != nil {
				return "", err
			}
		}
		return "Windows startup is disabled.", nil
	}
	cmd := prefix + path + `"`
	if len(utf16.Encode([]rune(cmd))) > 260 {
		return "", errors.New("login command too long, use shorter paths for the executable or config")
	}
	if existing != cmd {
		if err := key.SetStringValue(runName, cmd); err != nil {
			return "", err
		}
	}
	return "Windows startup is enabled for this executable.", nil
}
