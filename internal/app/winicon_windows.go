//go:build windows

package app

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procSetAppID      = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procIconFromBits  = user32.NewProc("CreateIconFromResourceEx")
	procSendMessage   = user32.NewProc("SendMessageW")
	procGetSysMetrics = user32.NewProc("GetSystemMetrics")
)

const (
	wmSetIcon  = 0x0080
	iconSmall  = 0
	iconBig    = 1
	smCxIcon   = 11
	smCxSmIcon = 49
)

// OwnTaskbarButton gives this process's windows a taskbar button of their
// own, with the icon png (a PNG image), instead of being grouped under
// Cmdex's. It must run before the first window is created; the icon is
// set once the window shows.
func OwnTaskbarButton(appID string, png []byte) {
	if p, err := windows.UTF16PtrFromString(appID); err == nil {
		procSetAppID.Call(uintptr(unsafe.Pointer(p)))
	}
	if len(png) == 0 {
		return
	}
	go func() {
		for i := 0; i < 40; i++ {
			if setOwnIcon(png) {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
}

// setOwnIcon sets the big and small icons of the visible windows; it
// reports whether there was one.
func setOwnIcon(png []byte) bool {
	icon := func(metric uintptr) uintptr {
		px, _, _ := procGetSysMetrics.Call(metric)
		h, _, _ := procIconFromBits.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, px, px, 0)
		return h
	}
	done := false
	for _, h := range ownWindows() {
		if !visible(h) {
			continue
		}
		if big := icon(smCxIcon); big != 0 {
			procSendMessage.Call(uintptr(h), wmSetIcon, iconBig, big)
		}
		if small := icon(smCxSmIcon); small != 0 {
			procSendMessage.Call(uintptr(h), wmSetIcon, iconSmall, small)
		}
		done = true
	}
	return done
}
