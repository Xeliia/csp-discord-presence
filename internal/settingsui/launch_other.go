//go:build !windows

package settingsui

import "errors"

func launchAppWindow(string) error {
	return errors.New("desktop Settings window launcher is supported on Windows only")
}
