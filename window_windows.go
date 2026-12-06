//go:build windows

package main

import (
	"context"
	"os"
	"syscall"
	"unsafe"
)

// windowClass names the window's class, so windowRoom can find the window.
const windowClass = "PolicyWatchWindow"

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	shcore                       = syscall.NewLazyDLL("shcore.dll")
	procMonitorFromPoint         = user32.NewProc("MonitorFromPoint")
	procMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procFindWindowExW            = user32.NewProc("FindWindowExW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetDpiForMonitor         = shcore.NewProc("GetDpiForMonitor")
)

const (
	monitorDefaultToNearest = 2
	monitorDefaultToPrimary = 1
	mdtEffectiveDPI         = 0
)

type rect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

// screenRoom is the room for the window on the main screen, where Windows
// opens it: the screen less the taskbar.
func screenRoom() (int, int) {
	// MonitorFromPoint takes a POINT by value, which on 64-bit Windows is one
	// register; (0, 0) is always on the main screen.
	mon, _, _ := procMonitorFromPoint.Call(0, monitorDefaultToPrimary)
	return workRoom(mon)
}

// windowRoom is the room on the screen the window is on.
func windowRoom(context.Context) (int, int) {
	hwnd := ourWindow()
	if hwnd == 0 {
		return 0, 0
	}
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	return workRoom(mon)
}

// workRoom is a screen's work area, the part the taskbar leaves, less
// screenMargin, in logical pixels. Windows gives the work area in real pixels
// to a program that handles display scaling itself, as Wails's does, and in
// logical pixels to one that does not; GetDpiForMonitor gives 96 to the
// latter, so dividing by it is right either way.
func workRoom(mon uintptr) (int, int) {
	if mon == 0 {
		return 0, 0
	}
	mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return 0, 0
	}
	var dpiX, dpiY uint32
	if procGetDpiForMonitor.Find() != nil {
		return 0, 0
	}
	if hr, _, _ := procGetDpiForMonitor.Call(mon, mdtEffectiveDPI, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); hr != 0 || dpiX == 0 || dpiY == 0 {
		return 0, 0
	}
	w := int(mi.work.right-mi.work.left) * 96 / int(dpiX)
	h := int(mi.work.bottom-mi.work.top) * 96 / int(dpiY)
	return w - screenMargin, h - screenMargin
}

// ourWindow finds this program's main window.
func ourWindow() uintptr {
	class, err := syscall.UTF16PtrFromString(windowClass)
	if err != nil {
		return 0
	}
	pid := uint32(os.Getpid())
	var hwnd uintptr
	for {
		hwnd, _, _ = procFindWindowExW.Call(0, hwnd, uintptr(unsafe.Pointer(class)), 0)
		if hwnd == 0 {
			return 0
		}
		var owner uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&owner)))
		if owner == pid {
			return hwnd
		}
	}
}
