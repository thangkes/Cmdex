//go:build !windows

package app

// OwnTaskbarButton: on Linux the window's own program name and icon (set
// where the window is created) keep it apart from Cmdex's.
func OwnTaskbarButton(string, []byte) {}
