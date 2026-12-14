//go:build windows

package webdex

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// The browser is a second WebView2, separate from the one showing Webdex's
// own page: its own temporary profile, its traffic through the proxy, web
// messages off (pages cannot reach Webdex), and only the proxy's key
// accepted beyond the usual certificates. It runs on a thread of its own,
// in a window that is a child of Webdex's window (or, detached, a window
// of its own).

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	ole32             = windows.NewLazySystemDLL("ole32.dll")
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pShowWindow       = user32.NewProc("ShowWindow")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslate        = user32.NewProc("TranslateMessage")
	pDispatch         = user32.NewProc("DispatchMessageW")
	pPostMessage      = user32.NewProc("PostMessageW")
	pPostQuit         = user32.NewProc("PostQuitMessage")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pSetParent        = user32.NewProc("SetParent")
	pSetWindowLong    = user32.NewProc("SetWindowLongPtrW")
	pSetTimer         = user32.NewProc("SetTimer")
	pFindWindowEx     = user32.NewProc("FindWindowExW")
	pGetWindowThread  = user32.NewProc("GetWindowThreadProcessId")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	browserClassOnce  sync.Once
	browserClassName  = "CmdexWebdexBrowser"
	browserWnd        sync.Map // hwnd -> *Browser
	browserWndProcPtr = windows.NewCallback(browserWndProc)
)

const (
	wmDestroy          = 0x0002
	wmSize             = 0x0005
	wmClose            = 0x0010
	wmTimer            = 0x0113
	wmApp              = 0x8000
	wsExNoParentNotify = 0x00000004
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsClipSibs         = 0x04000000
	wsClipKids         = 0x02000000
	wsOverlap          = 0x00CF0000   // WS_OVERLAPPEDWINDOW
	gwlStyle           = ^uintptr(15) // -16
	swpNoZ             = 0x0004
	swpNoAct           = 0x0010
	swpFrame           = 0x0020
	swpShow            = 0x0040
	swpHide            = 0x0080
	hwndTop            = 0
	swShow             = 5
	swHide             = 0
)

// Browser is Webdex's browser window.
type Browser struct {
	parent   uintptr
	hwnd     uintptr
	view     *edge.Chromium
	profile  string
	detached bool
	jobs     chan func()
	url      string
	onURL    func(string)
	onDetach func(bool)
	done     chan struct{}
	ready    chan error
}

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type winMsg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	pt             struct{ x, y int32 }
}

// FindWindow returns this process's top-level window of class (Webdex's
// window), or 0.
func FindWindow(class string) uintptr {
	cls, _ := windows.UTF16PtrFromString(class)
	pid := uint32(os.Getpid())
	var h uintptr
	for {
		h, _, _ = pFindWindowEx.Call(0, h, uintptr(unsafe.Pointer(cls)), 0)
		if h == 0 {
			return 0
		}
		var p uint32
		pGetWindowThread.Call(h, uintptr(unsafe.Pointer(&p)))
		if p == pid {
			return h
		}
	}
}

// OpenBrowser starts the browser inside parent, its traffic through the
// proxy at proxyAddr, trusting the key pin. onURL is told the address shown;
// onDetach when the window is detached or put back.
func OpenBrowser(parent uintptr, proxyAddr, pin string, onURL func(string), onDetach func(bool)) (*Browser, error) {
	if parent == 0 {
		return nil, errors.New("Webdex's window was not found")
	}
	dir, err := os.MkdirTemp("", "cmdex-webdex-")
	if err != nil {
		return nil, err
	}
	b := &Browser{parent: parent, profile: dir, jobs: make(chan func(), 64), onURL: onURL, onDetach: onDetach,
		done: make(chan struct{}), ready: make(chan error, 1)}
	go b.run(proxyAddr, pin)
	if err := <-b.ready; err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return b, nil
}

func (b *Browser) run(proxyAddr, pin string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(b.done)
	pCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	inst, _, _ := pGetModuleHandle.Call(0)
	cls, _ := windows.UTF16PtrFromString(browserClassName)
	browserClassOnce.Do(func() {
		cur, _, _ := pLoadCursor.Call(0, 32512) // IDC_ARROW
		wc := wndClassEx{wndProc: browserWndProcPtr, instance: inst, className: cls, cursor: cur, background: 0}
		wc.size = uint32(unsafe.Sizeof(wc))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	})
	title, _ := windows.UTF16PtrFromString("Webdex")
	// no WM_PARENTNOTIFY: it is sent to Webdex's thread and waits for it,
	// which deadlocks when that thread is waiting for the browser to close
	h, _, err := pCreateWindowEx.Call(wsExNoParentNotify, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
		wsChild|wsClipSibs|wsClipKids, 0, 0, 10, 10, b.parent, 0, inst, 0)
	if h == 0 {
		b.ready <- fmt.Errorf("the browser window could not be made: %v", err)
		return
	}
	b.hwnd = h
	browserWnd.Store(h, b)
	defer browserWnd.Delete(h)

	v := edge.NewChromium()
	v.DataPath = b.profile
	v.AdditionalBrowserArgs = []string{
		"--proxy-server=http://" + proxyAddr,
		"--proxy-bypass-list=<-loopback>", // localhost too goes through Webdex
		"--ignore-certificate-errors-spki-list=" + pin,
		"--disable-features=msSmartScreenProtection,msEdgeEnhancedSecurityMode",
		"--no-first-run",
	}
	failed := make(chan error, 1)
	v.SetErrorCallback(func(err error) { failed <- err }) // the library ends the process after this
	if !v.Embed(h) {
		b.ready <- errors.New("the browser could not start")
		return
	}
	select {
	case err := <-failed:
		b.ready <- err
		return
	default:
	}
	b.view = v
	if s, err := v.GetSettings(); err == nil {
		s.PutIsWebMessageEnabled(false) // pages cannot post to Webdex
		s.PutAreDevToolsEnabled(true)   // F12 on the page tested is part of testing
		s.PutAreHostObjectsAllowed(false)
		s.PutIsStatusBarEnabled(true)
	}
	v.PutIsPasswordAutosaveEnabled(false)
	v.PutIsGeneralAutofillEnabled(false)
	v.Resize()
	pSetTimer.Call(h, 1, 400, 0) // follows the address (pages change it without navigating)
	b.ready <- nil

	var m winMsg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func browserWndProc(h uintptr, m uint32, w, l uintptr) uintptr {
	v, _ := browserWnd.Load(h)
	b, _ := v.(*Browser)
	switch {
	case b == nil:
	case m == wmApp:
		for {
			select {
			case f := <-b.jobs:
				f()
				continue
			default:
			}
			break
		}
		return 0
	case m == wmSize:
		if b.view != nil {
			b.view.Resize()
		}
	case m == wmTimer:
		b.followURL()
		return 0
	case m == wmClose && b.detached:
		b.attach() // closing the detached window puts it back
		return 0
	case m == wmDestroy:
		pPostQuit.Call(0)
	}
	r, _, _ := pDefWindowProc.Call(h, uintptr(m), w, l)
	return r
}

func (b *Browser) webview() *edge.ICoreWebView2 {
	if b.view == nil || b.view.GetController() == nil {
		return nil
	}
	wv, err := b.view.GetController().GetCoreWebView2()
	if err != nil {
		return nil
	}
	return wv
}

func (b *Browser) followURL() {
	wv := b.webview()
	if wv == nil {
		return
	}
	if u, err := wv.GetSource(); err == nil && u != b.url {
		b.url = u
		if b.onURL != nil {
			go b.onURL(u)
		}
	}
}

// do runs f on the browser's thread.
func (b *Browser) do(f func()) {
	select {
	case <-b.done:
		return
	default:
	}
	select {
	case b.jobs <- f:
		pPostMessage.Call(b.hwnd, wmApp, 0, 0)
	default: // full: the window is not answering
	}
}

// Navigate opens url.
func (b *Browser) Navigate(url string) {
	b.do(func() {
		if wv := b.webview(); wv != nil {
			wv.Navigate(url)
		}
	})
}

// Script runs a fixed script in the page (back, forward, reload).
func (b *Browser) script(js string) {
	b.do(func() {
		if wv := b.webview(); wv != nil {
			wv.ExecuteScript(js, nil)
		}
	})
}

func (b *Browser) Back()    { b.script("history.back()") }
func (b *Browser) Forward() { b.script("history.forward()") }
func (b *Browser) Reload()  { b.script("location.reload()") }

// ClearSession deletes the cookies of every site and the page's storage,
// then reloads.
func (b *Browser) ClearSession() {
	b.do(func() {
		if cm, err := b.view.GetCookieManager(); err == nil {
			cm.DeleteAllCookies()
		}
		if wv := b.webview(); wv != nil {
			wv.ExecuteScript("try{localStorage.clear();sessionStorage.clear()}catch(e){};location.reload()", nil)
		}
	})
}

// Place puts the browser at x, y, w, h (pixels, in Webdex's window); zero
// size hides it. A detached browser ignores it.
func (b *Browser) Place(x, y, w, h int) {
	b.do(func() {
		if b.detached {
			return
		}
		if w <= 0 || h <= 0 {
			pShowWindow.Call(b.hwnd, swHide)
			return
		}
		pSetWindowPos.Call(b.hwnd, hwndTop, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoAct|swpShow)
		if b.view != nil {
			b.view.Resize()
			if c := b.view.GetController(); c != nil {
				c.PutIsVisible(true) // made in a hidden window, it starts hidden
			}
			b.view.NotifyParentWindowPositionChanged()
		}
	})
}

// Detach moves the browser to a window of its own, or back.
func (b *Browser) Detach(on bool) {
	b.do(func() {
		if on == b.detached {
			if on {
				pSetForeground.Call(b.hwnd)
			}
			return
		}
		if on {
			pSetParent.Call(b.hwnd, 0)
			pSetWindowLong.Call(b.hwnd, gwlStyle, wsOverlap|wsVisible|wsClipKids)
			pSetWindowPos.Call(b.hwnd, hwndTop, 120, 80, 1100, 800, swpFrame|swpShow)
			b.detached = true
			if b.view != nil {
				b.view.Resize()
			}
			pSetForeground.Call(b.hwnd)
			if b.onDetach != nil {
				go b.onDetach(true)
			}
			return
		}
		b.attach()
	})
}

// attach puts a detached browser back in Webdex's window (hidden until
// Webdex places it).
func (b *Browser) attach() {
	pShowWindow.Call(b.hwnd, swHide)
	pSetWindowLong.Call(b.hwnd, gwlStyle, wsChild|wsClipSibs|wsClipKids)
	pSetParent.Call(b.hwnd, b.parent)
	pSetWindowPos.Call(b.hwnd, hwndTop, 0, 0, 0, 0, swpFrame|swpNoAct)
	b.detached = false
	if b.onDetach != nil {
		go b.onDetach(false)
	}
}

// Close ends the browser and deletes its profile (cookies, cache, history).
func (b *Browser) Close() {
	b.do(func() {
		if b.view != nil {
			b.view.ShuttingDown()
		}
		pDestroyWindow.Call(b.hwnd)
	})
	select {
	case <-b.done:
	case <-time.After(5 * time.Second): // never hang Webdex's closing
	}
	// the browser's own processes let go of the profile shortly after
	for i := 0; i < 40; i++ {
		if os.RemoveAll(b.profile) == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// CleanProfiles deletes the profiles a Webdex that did not close normally
// left behind (those in use cannot be deleted and stay).
func CleanProfiles() {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), "cmdex-webdex-*"))
	for _, d := range old {
		os.RemoveAll(d)
	}
}
