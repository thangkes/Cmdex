//go:build !windows && !linux

package webdex

import "errors"

// Webdex's browser needs WebView2 (Windows) or WebKitGTK (Linux). On any
// other platform it is unavailable.

type Browser struct{}

func FindWindow(class string) uintptr { return 0 }

func OpenBrowser(parent uintptr, proxyAddr, pin string, onURL func(string), onDetach func(bool)) (*Browser, error) {
	return nil, errors.New("Webdex's browser works on Windows only, for now")
}

func (b *Browser) Navigate(url string)  {}
func (b *Browser) Back()                {}
func (b *Browser) Forward()             {}
func (b *Browser) Reload()              {}
func (b *Browser) ClearSession()        {}
func (b *Browser) Place(x, y, w, h int) {}
func (b *Browser) Detach(on bool)       {}
func (b *Browser) Close()               {}
func CleanProfiles()                    {}
