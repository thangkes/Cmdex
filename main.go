// Command cmdex is a command library, builder and explainer with built-in
// terminals (local shell, SSH, Telnet, serial) for Windows and Linux.
package main

import (
	"context"

	"embed"
	"io/fs"
	"log"
	"os"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/thangkes/cmdex/internal/app"
	"github.com/thangkes/cmdex/internal/filter"
	"github.com/thangkes/cmdex/internal/viewer"
	"github.com/thangkes/cmdex/internal/webdex"
)

//go:embed all:frontend
var frontend embed.FS

//go:embed build/appicon.png
var icon []byte

//go:embed build/notesicon.png
var notesIcon []byte

//go:embed build/webdexicon.png
var webdexIcon []byte

//go:embed build/filtericon.png
var filterIcon []byte

func main() {
	if w, ok := windowKinds[argOne()]; ok {
		runWindow(w)
		return
	}
	if handled, code := app.CLI(os.Args[1:]); handled {
		os.Exit(code)
	}
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	a := app.New()
	err = wails.Run(&options.App{
		Title:            "Cmdex",
		Width:            1360,
		Height:           860,
		MinWidth:         960,
		MinHeight:        600,
		BackgroundColour: &options.RGBA{R: 14, G: 18, B: 23, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        func(ctx context.Context) { app.Startup(a, ctx) },
		OnShutdown:       func(ctx context.Context) { app.Shutdown(a, ctx) },
		OnDomReady:       func(ctx context.Context) { app.DomReady(a, ctx) },
		Bind:             []any{a},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "cmdex-2c6f1d0e-6b0a-4c55-9f0e-3a4f2a7d9b11",
		},
		// Dropping a file or link on the window must not navigate it: only
		// Cmdex's own page may reach the app's functions.
		DragAndDrop: &options.DragAndDrop{DisableWebViewDrop: true},
		Windows:     &windows.Options{WebviewIsTransparent: false, WindowIsTranslucent: false},
		Linux:       &linux.Options{Icon: icon, ProgramName: "cmdex"},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// window is one of Cmdex's other windows (package viewer).
type window struct {
	page, title   string
	width, height int
	minW, minH    int
	protect       bool // follows Cmdex's screen-capture protection
	// own: a taskbar button of its own (this app ID and icon, the program
	// name on Linux) instead of sharing Cmdex's
	own     string
	icon    []byte
	program string
	// webdex: Webdex's service is bound too (its proxy, browser and
	// history, all in this process)
	webdex bool
	// filter: the file-filter service is bound too (masking in this process)
	filter bool
}

var windowKinds = map[string]window{
	"--viewer": {page: "viewer.html", title: "Cmdex · log", width: 1000, height: 720, minW: 520, minH: 360},
	"--notes":  {page: "notes.html", title: "Cmdex · notes", width: 480, height: 760, minW: 360, minH: 420, protect: true, own: "Cmdex.Notes", icon: notesIcon, program: "cmdex-notes"},
	"--webdex": {page: "webdex.html", title: "Webdex", width: 1400, height: 880, minW: 760, minH: 480, own: "Cmdex.Webdex", icon: webdexIcon, program: "cmdex-webdex", webdex: true},
	"--filter": {page: "filter.html", title: "Cmdex · filter", width: 1100, height: 760, minW: 680, minH: 440, own: "Cmdex.Filter", icon: filterIcon, program: "cmdex-filter", filter: true},
}

// runWindow runs a window Cmdex starts: the same page files with the
// window's own start page, nothing bound but the bridge to the Cmdex that
// started it (which answers what the page may ask).
func runWindow(w window) {
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	var ctx context.Context
	ready := make(chan struct{})
	// shutdown (Webdex: its browser and proxy) runs before Wails quits, off
	// the window's thread: the browser's window belongs to that thread too
	var shutdown func()
	var closing sync.Once
	var closed atomic.Bool
	quit := func() {
		<-ready
		closing.Do(func() {
			if shutdown != nil {
				shutdown()
			}
		})
		closed.Store(true)
		wr.Quit(ctx)
	}
	h := viewer.Hooks{
		Emit: func(name string, data ...any) { wr.EventsEmit(ctx, name, data...) },
		Quit: quit,
		Focus: func() {
			<-ready
			wr.WindowUnminimise(ctx)
			wr.WindowShow(ctx)
			wr.WindowSetAlwaysOnTop(ctx, true) // to the front, then back to normal
			wr.WindowSetAlwaysOnTop(ctx, false)
		},
	}
	if w.protect {
		h.Protect = app.ProtectWindows
	}
	b := viewer.NewBridge(os.Stdout, h)
	winIcon, program := icon, "cmdex"
	if w.own != "" {
		app.OwnTaskbarButton(w.own, w.icon)
		winIcon, program = w.icon, w.program
	}
	bind := []any{b}
	winOpts := &windows.Options{WebviewIsTransparent: false, WindowIsTranslucent: false}
	if w.webdex {
		filters := map[string][]wr.FileFilter{"har": {{DisplayName: "HAR (*.har)", Pattern: "*.har"}},
			"project": {{DisplayName: "Webdex project (*.webdex)", Pattern: "*.webdex"}},
			"report":  {{DisplayName: "Markdown (*.md)", Pattern: "*.md"}}}
		svc := webdex.NewService(func(name string, data ...any) { <-ready; wr.EventsEmit(ctx, name, data...) },
			webdex.Dialogs{
				Save: func(name, kind string) (string, error) {
					return wr.SaveFileDialog(ctx, wr.SaveDialogOptions{DefaultFilename: name, Title: "Webdex", Filters: filters[kind]})
				},
				Open: func(kind string) (string, error) {
					return wr.OpenFileDialog(ctx, wr.OpenDialogOptions{Title: "Webdex", Filters: filters[kind]})
				},
			}, app.Version)
		bind = append(bind, svc)
		winOpts.WindowClassName = webdex.WindowClass // its browser finds the window by it
		shutdown = svc.Shutdown
	}
	if w.filter {
		filters := []wr.FileFilter{{DisplayName: "Text files", Pattern: "*.txt;*.log;*.cfg;*.conf;*.ini;*.json;*.yaml;*.yml;*.xml;*.md;*.csv"}, {DisplayName: "All files", Pattern: "*.*"}}
		svc := filter.NewService(filter.Dialogs{
			Save: func(name string) (string, error) {
				return wr.SaveFileDialog(ctx, wr.SaveDialogOptions{DefaultFilename: name, Title: "Cmdex", Filters: filters})
			},
		})
		bind = append(bind, svc)
	}
	err = wails.Run(&options.App{
		Title:            w.title,
		Width:            w.width,
		Height:           w.height,
		MinWidth:         w.minW,
		MinHeight:        w.minH,
		BackgroundColour: &options.RGBA{R: 14, G: 18, B: 23, A: 255},
		AssetServer:      &assetserver.Options{Assets: startPage{assets, w.page}},
		OnStartup: func(c context.Context) {
			ctx = c
			close(ready)
			go b.Serve(os.Stdin)
		},
		OnBeforeClose: func(context.Context) bool {
			if shutdown == nil || closed.Load() {
				return false
			}
			go quit() // closes the browser first, then the window
			return true
		},
		Bind:        bind,
		DragAndDrop: &options.DragAndDrop{DisableWebViewDrop: true},
		Windows:     winOpts,
		Linux:       &linux.Options{Icon: winIcon, ProgramName: program},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// startPage serves page as index.html.
type startPage struct {
	fs.FS
	page string
}

func (p startPage) Open(name string) (fs.File, error) {
	if name == "index.html" {
		name = p.page
	}
	return p.FS.Open(name)
}

func argOne() string {
	if len(os.Args) == 2 {
		return os.Args[1]
	}
	return ""
}
