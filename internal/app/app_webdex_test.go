package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/thangkes/cmdex/internal/store"
	"github.com/thangkes/cmdex/internal/viewer"
)

// Webdex may paste a command and add to the masked log, nothing else: not
// the notes, the library, the settings or the sessions.
func TestWebdexWindowCalls(t *testing.T) {
	a := maskApp(t)
	c, got, send := fakeChild(t, "webdex", a.webdexMsg, a.webdexEnd)
	a.webdexMu.Lock()
	a.webdexWin = c
	a.webdexMu.Unlock()

	send.Send(viewer.Msg{T: "ready"})
	if h := next(t, got, "hello"); h.Protect {
		t.Errorf("Webdex is not screen-protected (screenshots of tests are wanted): %+v", h)
	}
	call := func(id int64, method string, args ...any) viewer.Msg {
		t.Helper()
		var raw []json.RawMessage
		for _, x := range args {
			b, _ := json.Marshal(x)
			raw = append(raw, b)
		}
		send.Send(viewer.Msg{T: "call", ID: id, Method: method, Args: raw})
		r := next(t, got, "result")
		if r.ID != id {
			t.Fatalf("result %d for call %d", r.ID, id)
		}
		return r
	}
	if r := call(1, "WebdexPaste", "curl -sS 'https://lab.test/' -H 'Cookie: sid=abc'", []string{"sid=abc"}); r.Err != "" {
		t.Fatal(r.Err)
	}
	if r := call(2, "WebdexPaste", "curl 'x'\nrm -rf /", []string{}); r.Err == "" {
		t.Error("a line break was pasted")
	}
	if r := call(3, "WebdexPaste", "curl ‮x", []string{}); r.Err == "" {
		t.Error("a hidden character was pasted")
	}
	if r := call(4, "WebdexLog", []string{"GET https://lab.test/", "Authorization: Bearer abc.def.ghi"}); r.Err != "" && !strings.Contains(r.Err, "window") {
		t.Fatal(r.Err)
	}
	m := a.maskState()
	m.mu.Lock()
	l := m.logs[webdexLogID]
	m.mu.Unlock()
	if l == nil || l.label != "Webdex 1" || len(l.raw) != 2 {
		t.Fatalf("log %+v", l)
	}
	// payloads: only the commands marked so
	a.store.SaveCommand(store.Command{Name: "Quote test", Template: "'\"><x>", Category: "Payloads", Platform: "both"})
	a.store.SaveCommand(store.Command{Name: "Tagged", Template: "../../etc/passwd", Category: "Web", Tags: []string{"payload"}, Platform: "both"})
	a.store.SaveCommand(store.Command{Name: "Secret deploy", Template: "deploy --token abc", Category: "Ops", Platform: "both"})
	r := call(6, "WebdexPayloads")
	var pl []Payload
	if r.Err != "" || json.Unmarshal(r.Result, &pl) != nil {
		t.Fatalf("payloads: %s %s", r.Err, r.Result)
	}
	if len(pl) != 2 || strings.Contains(string(r.Result), "deploy") {
		t.Fatalf("payloads %s", r.Result)
	}
	for _, name := range []string{"Notes", "AddNote", "Commands", "SetSetting", "OpenLocal", "Run", "SessionWrite", "ExportBackupFile", "OpenNotes", "webdexMsg"} {
		if r := call(5, name, "x"); r.Err == "" {
			t.Errorf("%s answered Webdex", name)
		}
	}
	// closing Webdex erases its log
	a.webdexEnd(c)
	m.mu.Lock()
	_, still := m.logs[webdexLogID]
	m.mu.Unlock()
	if still {
		t.Error("Webdex's log outlived the window")
	}
}
