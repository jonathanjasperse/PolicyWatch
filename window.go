package main

import (
	"context"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// The window opens at wantWidth × wantHeight when the screen has room for it,
// and smaller when it does not, so it never runs past the edges of a small or
// highly scaled screen. Sizes are logical pixels on Windows and points on a
// Mac, as Wails takes them: Windows multiplies them by the display scaling,
// so 1360 × 880 at 150% needs 2040 × 1320 real pixels.
const (
	wantWidth, wantHeight = 1360, 880
	minWidth, minHeight   = 900, 560
	// screenMargin is the space left between a window that fills the screen
	// and the screen's edges.
	screenMargin = 16
)

// fitSize returns the window's size and least size for a screen with room
// for a roomW × roomH window. A room of 0 is unknown and limits nothing.
func fitSize(roomW, roomH int) (w, h, minW, minH int) {
	w, h, minW, minH = wantWidth, wantHeight, minWidth, minHeight
	if roomW > 0 {
		w, minW = min(w, roomW), min(minW, roomW)
	}
	if roomH > 0 {
		h, minH = min(h, roomH), min(minH, roomH)
	}
	return w, h, minW, minH
}

// fitWindow shrinks and centres the window when it is bigger than the screen
// it opened on, which happens when that is not the screen screenRoom measured.
func (a *App) fitWindow(ctx context.Context) {
	if !wruntime.WindowIsNormal(ctx) {
		return // maximised, minimised or full screen: the system has placed it
	}
	roomW, roomH := windowRoom(ctx)
	if roomW <= 0 || roomH <= 0 {
		return
	}
	w, h := wruntime.WindowGetSize(ctx)
	if w <= roomW && h <= roomH {
		return
	}
	fw, fh, minW, minH := fitSize(roomW, roomH)
	wruntime.WindowSetMinSize(ctx, minW, minH)
	wruntime.WindowSetSize(ctx, min(w, fw), min(h, fh))
	wruntime.WindowCenter(ctx)
}

// domReady runs each time the page loads; the window is fitted the first time.
func (a *App) domReady(ctx context.Context) {
	a.fitOnce.Do(func() { go a.fitWindow(ctx) })
}
