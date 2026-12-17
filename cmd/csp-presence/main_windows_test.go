package main

import (
	"log/slog"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDuplicateLaunch(t *testing.T) {
	name, err := windows.UTF16PtrFromString(`Local\CSPPresenceSingleton`)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateMutex(nil, false, name)
	if h != 0 {
		defer windows.CloseHandle(h)
	}
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		t.Fatal(err)
	}
	// An invalid ID would fail immediately if the singleton check let us in.
	if err := run(slog.New(slog.DiscardHandler), "", 0, options{}); err != nil {
		t.Fatalf("duplicate launch: %v", err)
	}
}
