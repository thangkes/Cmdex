package app

import (
	"os"
	"os/user"
	"strings"

	"github.com/thangkes/cmdex/internal/filter"
	"github.com/thangkes/cmdex/internal/mask"
	"github.com/thangkes/cmdex/internal/viewer"
)

// The "Filter a file" window (cmdex --filter): a second Cmdex process, like
// the notes and Webdex windows. It masks a text file the user drags in, the
// same way the terminal log is masked, and shows the result next to the
// original. The original stays in that process and in memory; only the
// masked text can be saved. The window never opens the database.
//
// The window asks Cmdex for one thing only: the masking configuration
// (categories, the user's rules, this computer's host and account), once at
// start. It changes nothing in Cmdex.

var filterCalls = map[string]bool{"FilterConfig": true}

// OpenFilter opens the file-filter window, or brings it to the front.
func (a *App) OpenFilter() error {
	a.filterMu.Lock()
	defer a.filterMu.Unlock()
	if a.filterWin != nil {
		if a.filterWin.ready {
			a.filterWin.send(viewer.Msg{T: "focus"})
		}
		return nil
	}
	c, err := startChild("filter", 1<<20, a.filterMsg, a.filterEnd)
	if err != nil {
		return err
	}
	a.filterWin = c
	a.emit("filter:state", true)
	return nil
}

func (a *App) filterMsg(c *childProc, m viewer.Msg) {
	switch m.T {
	case "ready":
		a.filterMu.Lock()
		c.ready = true
		a.filterMu.Unlock()
		c.send(a.helloMsg(false))
	case "call":
		go func() {
			res, err := a.callMethod(filterCalls, m.Method, m.Args)
			r := viewer.Msg{T: "result", ID: m.ID, Result: res}
			if err != nil {
				r.Result, r.Err = nil, err.Error()
			}
			c.send(r)
		}()
	}
}

func (a *App) filterEnd(c *childProc) {
	a.filterMu.Lock()
	if a.filterWin == c {
		a.filterWin = nil
	}
	started := c.ready
	a.filterMu.Unlock()
	a.emit("filter:state", false, !started)
}

// FilterConfig is the masking configuration the filter window loads once: the
// built-in categories (and whether each is on), the user's rules, and this
// computer's host name and account. The window masks with these; it never
// changes them.
func (a *App) FilterConfig() filter.Config {
	cfg := filter.Config{Known: map[string][]string{}}
	settings := a.MaskSettings()
	for _, c := range settings.Cats {
		cfg.Cats = append(cfg.Cats, filter.Category{Cat: c.Cat, On: c.On})
	}
	cfg.Rules = settings.Rules
	if h, err := os.Hostname(); err == nil {
		cfg.Known[mask.Host] = []string{h}
	}
	if u, err := user.Current(); err == nil {
		name := u.Username[strings.LastIndexAny(u.Username, `\/`)+1:]
		cfg.Known[mask.User] = []string{name}
	}
	return cfg
}

// closeFilter closes the window (shutdown).
func (a *App) closeFilter() {
	a.filterMu.Lock()
	c := a.filterWin
	a.filterMu.Unlock()
	if c != nil {
		c.in.Close()
		c.kill()
	}
}
