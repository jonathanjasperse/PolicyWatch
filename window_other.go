//go:build !windows

package main

import (
	"context"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// windowClass is only used on Windows.
const windowClass = ""

// screenRoom is not known before the window opens; on a Mac the window opens
// at full size and windowRoom fits it once it is open.
func screenRoom() (int, int) { return 0, 0 }

// On a Mac a screen's size includes the menu bar and the Dock, which the
// window should not go under, so room is left for them.
const (
	macSideRoom   = 80  // a Dock on the side of the screen, and a margin
	macTopAndDock = 110 // the menu bar, a Dock at the bottom, and a margin
)

// windowRoom is the room on the screen the window is on.
func windowRoom(ctx context.Context) (int, int) {
	screens, err := wruntime.ScreenGetAll(ctx)
	if err != nil || len(screens) == 0 {
		return 0, 0
	}
	s := screens[0]
	for _, c := range screens {
		if c.IsCurrent {
			s = c
			break
		}
		if c.IsPrimary {
			s = c
		}
	}
	return s.Size.Width - macSideRoom, s.Size.Height - macTopAndDock
}
