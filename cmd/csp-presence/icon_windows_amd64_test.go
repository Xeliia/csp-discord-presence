package main

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/windows"
)

// Verify the resource that Go linked, including each referenced image.
func TestWindowsIcon(t *testing.T) {
	group, err := windows.FindResource(0, windows.ResourceID(1), windows.RT_GROUP_ICON)
	if err != nil {
		t.Fatal(err)
	}
	data, err := windows.LoadResourceData(0, group)
	if err != nil || len(data) < 6 {
		t.Fatal("missing icon directory", err)
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	if len(data) < 6+n*14 {
		t.Fatal("truncated icon directory")
	}
	sizes := map[int]bool{}
	for i := 0; i < n; i++ {
		entry := data[6+i*14:]
		size := int(entry[0])
		if size == 0 {
			size = 256
		}
		id := binary.LittleEndian.Uint16(entry[12:])
		if _, err := windows.FindResource(0, windows.ResourceID(id), windows.RT_ICON); err != nil {
			t.Fatal(size, err)
		}
		sizes[size] = true
	}
	t.Log("icon sizes", sizes)
	for _, size := range []int{16, 32, 48, 64, 256} {
		if !sizes[size] {
			t.Errorf("missing %d px icon", size)
		}
	}
}
