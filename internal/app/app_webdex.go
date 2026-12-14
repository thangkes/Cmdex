package app

import (
	"errors"
	"strings"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/thangkes/cmdex/internal/store"
	"github.com/thangkes/cmdex/internal/viewer"
)

// Webdex, the web testing window: a second Cmdex process like the notes
// window (cmdex --webdex), with its browser, proxy and history all in that
// process and in memory. It never opens the database and has no key to it.
// It may ask Cmdex for two things only: paste a line into the terminal (the
// user reads it and presses Enter), and add lines to a "Webdex" tab of the
// masked log. Neither is written to disk.

var webdexCalls = map[string]bool{"WebdexPaste": true, "WebdexLog": true}

const webdexLogID = "webdex"

// OpenWebdex opens the Webdex window, or brings it to the front.
func (a *App) OpenWebdex() error {
	a.webdexMu.Lock()
	defer a.webdexMu.Unlock()
	if a.webdexWin != nil {
		if a.webdexWin.ready {
			a.webdexWin.send(viewer.Msg{T: "focus"})
		}
		return nil
	}
	c, err := startChild("webdex", 8<<20, a.webdexMsg, a.webdexEnd)
	if err != nil {
		return err
	}
	a.webdexWin = c
	a.emit("webdex:state", true)
	return nil
}

func (a *App) webdexMsg(c *childProc, m viewer.Msg) {
	switch m.T {
	case "ready":
		a.webdexMu.Lock()
		c.ready = true
		a.webdexMu.Unlock()
		c.send(a.helloMsg(false))
	case "call":
		go func() {
			res, err := a.callMethod(webdexCalls, m.Method, m.Args)
			r := viewer.Msg{T: "result", ID: m.ID, Result: res}
			if err != nil {
				r.Result, r.Err = nil, err.Error()
			}
			c.send(r)
		}()
	}
}

func (a *App) webdexEnd(c *childProc) {
	a.webdexMu.Lock()
	if a.webdexWin == c {
		a.webdexWin = nil
	}
	started := c.ready
	a.webdexMu.Unlock()
	a.LogForget(webdexLogID) // its log goes with it
	a.emit("webdex:state", false, !started)
}

// WebdexPaste puts a request, written as one command, into the terminal
// without pressing Enter. secrets (its cookies and credentials) are hidden
// in the log and in what Cmdex collects.
func (a *App) WebdexPaste(line string, secrets []string) error {
	line = strings.TrimRight(line, "\r\n")
	if line == "" || len(line) > 16<<10 {
		return errors.New("nothing to paste, or too long")
	}
	if err := store.CheckCommandText(line); err != nil {
		return err
	}
	if len(secrets) > 64 {
		secrets = secrets[:64]
	}
	a.emit("webdex:paste", line, secrets)
	if a.ctx != nil { // the terminal comes to the front, to read the line
		wr.WindowUnminimise(a.ctx)
		wr.WindowShow(a.ctx)
	}
	return nil
}

// WebdexLog adds lines to the "Webdex" tab of the masked log, and opens the
// log window.
func (a *App) WebdexLog(lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	m := a.maskState()
	m.mu.Lock()
	_, ok := m.logs[webdexLogID]
	m.mu.Unlock()
	if !ok {
		a.newLog(webdexLogID, "webdex")
	}
	for len(lines) > 0 {
		n := min(len(lines), maxLogBatch)
		if err := a.SessionLog(webdexLogID, lines[:n]); err != nil {
			return err
		}
		lines = lines[n:]
	}
	return a.OpenViewer()
}

// closeWebdex closes the Webdex window (shutdown).
func (a *App) closeWebdex() {
	a.webdexMu.Lock()
	c := a.webdexWin
	a.webdexMu.Unlock()
	if c != nil {
		c.close() // it deletes its browser profile as it ends
	}
}
