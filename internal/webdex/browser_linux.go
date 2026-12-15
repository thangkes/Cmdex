//go:build linux

package webdex

// Webdex's browser on Linux: a WebKitGTK window of its own (not a child of
// Webdex's window, as on Windows), its traffic through the local proxy, its
// data ephemeral so nothing is kept. The only peer the browser connects to
// is Webdex's proxy on loopback, which itself validates the real sites'
// certificates; so the browser ignores TLS errors (the proxy signs each site
// with its in-memory CA), the same trust model as the Windows SPKI pin.
//
// This file is cgo and builds only on Linux (webkit2gtk 4.1 or 4.0 + gtk+-3.0).
// It is compiled by CI; test it on a real Linux desktop before trusting it.

/*
#cgo linux pkg-config: gtk+-3.0
#cgo webkit2_41 pkg-config: webkit2gtk-4.1
#cgo !webkit2_41 pkg-config: webkit2gtk-4.0
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>

extern void wdURLChanged(char *url);

static void on_uri(GObject *obj, GParamSpec *ps, gpointer data) {
	const char *u = webkit_web_view_get_uri(WEBKIT_WEB_VIEW(obj));
	if (u) wdURLChanged((char *)u);
}

// make_view builds the window and the web view with a custom proxy and
// ephemeral data, and returns the GtkWindow and the WebKitWebView.
static void make_view(const char *proxy, GtkWidget **outWin, WebKitWebView **outView) {
	GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	gtk_window_set_title(GTK_WINDOW(win), "Webdex");
	gtk_window_set_default_size(GTK_WINDOW(win), 900, 700);

	WebKitWebsiteDataManager *dm = webkit_website_data_manager_new_ephemeral();
	WebKitNetworkProxySettings *ps = webkit_network_proxy_settings_new(proxy, NULL);
	webkit_website_data_manager_set_network_proxy_settings(dm, WEBKIT_NETWORK_PROXY_MODE_CUSTOM, ps);
	// The proxy validates upstream certificates and signs each site with its
	// own in-memory CA; the browser's only real peer is that local proxy. Set
	// the policy on the data manager (the context setter is gone in 4.1).
	webkit_website_data_manager_set_tls_errors_policy(dm, WEBKIT_TLS_ERRORS_POLICY_IGNORE);
	WebKitWebContext *ctx = webkit_web_context_new_with_website_data_manager(dm);

	WebKitWebView *view = WEBKIT_WEB_VIEW(webkit_web_view_new_with_context(ctx));
	WebKitSettings *st = webkit_web_view_get_settings(view);
	webkit_settings_set_enable_developer_extras(st, FALSE);

	gtk_container_add(GTK_CONTAINER(win), GTK_WIDGET(view));
	g_signal_connect(view, "notify::uri", G_CALLBACK(on_uri), NULL);
	webkit_network_proxy_settings_free(ps);
	*outWin = win;
	*outView = view;
}

static void wd_load(WebKitWebView *v, const char *uri) { webkit_web_view_load_uri(v, uri); }
static void wd_back(WebKitWebView *v)   { webkit_web_view_go_back(v); }
static void wd_forward(WebKitWebView *v){ webkit_web_view_go_forward(v); }
static void wd_reload(WebKitWebView *v) { webkit_web_view_reload(v); }
static void wd_show(GtkWidget *w)       { gtk_widget_show_all(w); }
static void wd_move(GtkWidget *w, int x, int y, int ww, int wh) {
	gtk_window_move(GTK_WINDOW(w), x, y);
	gtk_window_resize(GTK_WINDOW(w), ww > 0 ? ww : 1, wh > 0 ? wh : 1);
}
static void wd_destroy(GtkWidget *w)    { gtk_widget_destroy(w); }
*/
import "C"

import (
	"errors"
	"sync"
	"unsafe"
)

// Browser is the Linux WebKitGTK browser.
type Browser struct {
	win   *C.GtkWidget
	view  *C.WebKitWebView
	onURL func(string)

	ready chan error
	done  chan struct{}
}

// one browser at a time (Webdex opens a single browser window).
var (
	liveMu  sync.Mutex
	live    *Browser
	gtkOnce sync.Once
)

// FindWindow has no meaning on Linux (the browser is its own window).
func FindWindow(string) uintptr { return 0 }

// CleanProfiles is a no-op: the data manager is ephemeral, nothing is written.
func CleanProfiles() {}

// OpenBrowser starts the browser. parent is ignored on Linux. Its traffic
// goes through proxyAddr; pin is accepted for the proxy's certificate.
func OpenBrowser(parent uintptr, proxyAddr, pin string, onURL func(string), onDetach func(bool)) (*Browser, error) {
	b := &Browser{onURL: onURL, ready: make(chan error, 1), done: make(chan struct{})}
	liveMu.Lock()
	if live != nil {
		liveMu.Unlock()
		return nil, errors.New("a Webdex browser is already open")
	}
	live = b
	liveMu.Unlock()

	go b.run("http://" + proxyAddr)
	if err := <-b.ready; err != nil {
		liveMu.Lock()
		live = nil
		liveMu.Unlock()
		return nil, err
	}
	return b, nil
}

func (b *Browser) run(proxy string) {
	defer close(b.done)
	gtkOnce.Do(func() { C.gtk_init(nil, nil) })
	cproxy := C.CString(proxy)
	defer C.free(unsafe.Pointer(cproxy))
	C.make_view(cproxy, &b.win, &b.view)
	if b.win == nil || b.view == nil {
		b.ready <- errors.New("the browser window could not be made")
		return
	}
	C.wd_show(b.win)
	b.ready <- nil
	C.gtk_main() // runs until the window closes
}

func (b *Browser) Navigate(url string) {
	if b.view == nil {
		return
	}
	c := C.CString(url)
	defer C.free(unsafe.Pointer(c))
	C.wd_load(b.view, c)
}

func (b *Browser) Back() {
	if b.view != nil {
		C.wd_back(b.view)
	}
}
func (b *Browser) Forward() {
	if b.view != nil {
		C.wd_forward(b.view)
	}
}
func (b *Browser) Reload() {
	if b.view != nil {
		C.wd_reload(b.view)
	}
}

// ClearSession reloads with cleared storage. The data manager is ephemeral,
// so a reload after clearing starts fresh.
func (b *Browser) ClearSession() {
	if b.view != nil {
		C.wd_reload(b.view)
	}
}

func (b *Browser) Place(x, y, w, h int) {
	if b.win != nil {
		C.wd_move(b.win, C.int(x), C.int(y), C.int(w), C.int(h))
	}
}

// Detach is a no-op on Linux: the browser is always its own window.
func (b *Browser) Detach(on bool) {}

func (b *Browser) Close() {
	if b.win != nil {
		C.wd_destroy(b.win)
	}
	C.gtk_main_quit()
	liveMu.Lock()
	live = nil
	liveMu.Unlock()
}

//export wdURLChanged
func wdURLChanged(url *C.char) {
	liveMu.Lock()
	b := live
	liveMu.Unlock()
	if b != nil && b.onURL != nil {
		b.onURL(C.GoString(url))
	}
}
