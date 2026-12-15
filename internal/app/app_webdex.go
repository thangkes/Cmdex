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
// It may ask Cmdex for three things only: paste a line into the terminal
// (the user reads it and presses Enter), add lines to a "Webdex" tab of the
// masked log (neither is written to disk), and read the payloads: the
// library's commands the user marked as payloads (category "Payloads" or
// tag "payload"), nothing else of the library.

var webdexCalls = map[string]bool{"WebdexPaste": true, "WebdexLog": true, "WebdexPayloads": true}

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

// Payload is a library command marked as a payload, for Webdex to insert.
type Payload struct {
	Name     string   `json:"name"`
	Text     string   `json:"text"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
}

// MaxPayloads is the most payloads Webdex is given.
const MaxPayloads = 2000

// IsPayload reports whether a command is marked as a payload.
func IsPayload(c store.Command) bool {
	if k := strings.ToLower(strings.TrimSpace(c.Category)); k == "payload" || k == "payloads" {
		return true
	}
	for _, t := range c.Tags {
		if k := strings.ToLower(strings.TrimSpace(t)); k == "payload" || k == "payloads" {
			return true
		}
	}
	return false
}

// WebdexPayloads lists the commands marked as payloads.
func (a *App) WebdexPayloads() ([]Payload, error) {
	if a.store == nil {
		return nil, errors.New("the library is locked")
	}
	all, err := a.store.Commands()
	if err != nil {
		return nil, err
	}
	out := []Payload{}
	for _, c := range all {
		if IsPayload(c) && len(out) < MaxPayloads {
			out = append(out, Payload{Name: c.Name, Text: c.Template, Category: c.Category, Tags: c.Tags})
		}
	}
	return out, nil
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
