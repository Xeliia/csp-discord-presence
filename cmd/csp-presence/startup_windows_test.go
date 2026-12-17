package main

import (
	"golang.org/x/sys/windows/registry"
	"strings"
	"testing"
)

type fakeRunKey struct {
	value  string
	writes int
}

func (k *fakeRunKey) GetStringValue(name string) (string, uint32, error) {
	if k.value == "" {
		return "", 0, registry.ErrNotExist
	}
	return k.value, registry.SZ, nil
}
func (k *fakeRunKey) SetStringValue(name, value string) error {
	if name != runName {
		panic(name)
	}
	k.value = value
	k.writes++
	return nil
}
func (k *fakeRunKey) DeleteValue(name string) error { return k.SetStringValue(name, "") }

func TestLoginEntry(t *testing.T) {
	k := new(fakeRunKey)
	exe := `C:\My Apps\watcher.exe`
	path := `C:\My Config\config.toml`
	sync := func(enable, status bool) error {
		_, err := syncStartup(k, exe, path, enable, status)
		return err
	}
	if err := sync(true, false); err != nil || k.value != `"C:\My Apps\watcher.exe" -config "C:\My Config\config.toml"` {
		t.Fatal(k, err)
	}
	if err := sync(true, false); err != nil || k.writes != 1 {
		t.Fatal(k, err)
	}
	if err := sync(false, true); err != nil || k.writes != 1 {
		t.Fatal(k, err)
	}
	if err := sync(false, false); err != nil || k.writes != 2 || k.value != "" {
		t.Fatal(k, err)
	}
	if err := sync(false, false); err != nil || k.writes != 2 {
		t.Fatal(k, err)
	}
	path += strings.Repeat("x", 260)
	if err := sync(true, false); err == nil || k.writes != 2 {
		t.Fatal(k, err)
	}
	k.value = "other"
	if err := sync(false, false); err == nil || k.writes != 2 {
		t.Fatal(k, err)
	}
}
