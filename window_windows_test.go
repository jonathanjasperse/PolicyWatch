//go:build windows

package main

import "testing"

// The main screen's work area is measured in logical pixels, so it is never
// bigger than the screen at 100% and never tiny.
func TestScreenRoom(t *testing.T) {
	w, h := screenRoom()
	if w < 320 || h < 200 || w > 16384 || h > 16384 {
		t.Fatalf("screenRoom() = %d × %d", w, h)
	}
	t.Logf("room for the window: %d × %d", w, h)
}
