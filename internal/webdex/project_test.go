package webdex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectRoundTrip(t *testing.T) {
	ca, _ := NewAuthority()
	p := NewProxy(ca, NewHistory())
	e := entry(7, "https", "app.test", "/a", "GET /a HTTP/1.1\r\nHost: app.test\r\nCookie: sid=1\r\n\r\n", "HTTP/1.1 200 OK\r\n\r\nhi", 200, "text/plain")
	e.Duration = 15 * time.Millisecond
	e.Socket = true
	e.addFrame(Frame{Out: true, Op: "text", Len: 5, Text: "hello"})
	p.Hist.add(e)
	p.SetScope([]string{"*.app.test"})
	if err := p.SetRules([]Rule{{On: true, Where: RuleReqHead, Replace: "X-A: 1"}}); err != nil {
		t.Fatal(err)
	}
	fp := strings.Repeat("ab", 32)
	if err := p.TrustCert("192.168.1.1:443", fp); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ui := json.RawMessage(`{"reps":[{"raw":"GET / HTTP/1.1"}]}`)
	for _, pw := range []string{"", "correct horse"} {
		path := filepath.Join(dir, "p"+pw+".webdex")
		if err := SaveProjectTo(p, path, pw, ui, "test"); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if (pw != "") == strings.Contains(string(data), "app.test") {
			t.Fatalf("sealed=%v but host readable=%v", pw != "", !(pw != ""))
		}
		if pw != "" {
			if _, err := readProject(path, ""); err != ErrProjectPassword {
				t.Fatalf("no password: %v", err)
			}
			if _, err := readProject(path, "wrong password"); err == nil {
				t.Fatal("wrong password opened it")
			}
		}
		f, err := readProject(path, pw)
		if err != nil {
			t.Fatal(err)
		}
		q := NewProxy(ca, NewHistory())
		loadProject(q, f)
		got := q.Hist.Get(7)
		if got == nil || string(got.Resp) != string(e.Resp) || got.Duration != e.Duration || !got.Socket {
			t.Fatalf("entry %+v", got)
		}
		if fr, n := got.Frames(); n != 1 || fr[0].Text != "hello" {
			t.Fatalf("frames %v", fr)
		}
		if q.Scope()[0] != "*.app.test" || len(q.Rules()) != 1 || q.Trusted()["192.168.1.1:443"] != fp || string(f.UI) != string(ui) {
			t.Fatalf("state %v %v %v %s", q.Scope(), q.Rules(), q.Trusted(), f.UI)
		}
		if id := q.Hist.newID(); id != 8 {
			t.Fatalf("next id %d", id)
		}
	}
	bad := filepath.Join(dir, "bad.webdex")
	os.WriteFile(bad, []byte(`{"format":"cmdex-backup","version":2}`), 0o600)
	if _, err := readProject(bad, ""); err == nil {
		t.Fatal("a backup is not a project")
	}
}
