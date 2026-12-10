package app

import (
	"encoding/base64"
	"strings"
	"sync"
	"testing"

	"github.com/thangkes/cmdex/internal/collect"
)

// recConn is a session that records what Cmdex writes to it.
type recConn struct {
	mu  sync.Mutex
	out strings.Builder
}

func (c *recConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.out.Write(p)
}
func (c *recConn) Resize(int, int) error { return nil }
func (c *recConn) Close() error          { return nil }

// No way of entering a password leaves it in the collected commands or in
// the tab's log, whatever kind of session it is.
func TestPasswordsNeverRecorded(t *testing.T) {
	const pw, typed, keypad = "Zq7Secret9x", "Tp4Typed22", "Kp9Keypad33"
	for _, kind := range []string{"local", "ssh", "telnet", "serial"} {
		a := maskApp(t)
		a.coll = &collect.Collector{Store: a.store}
		c := &recConn{}
		a.sessions["s"] = &session{id: "s", name: "dev", kind: kind, conn: c}
		a.newLog("s", kind)
		key := func(s string) {
			if err := a.SessionWrite("s", base64.StdEncoding.EncodeToString([]byte(s))); err != nil {
				t.Fatal(err)
			}
		}

		// 1. ▶ a library command whose secret parameter was filled, then Enter
		if err := a.Run("s", "mytool --target db1 "+pw, 0, []string{pw}); err != nil {
			t.Fatal(err)
		}
		key("\r")
		// 2. the secure keypad answers a Password: prompt
		if err := a.SessionSecret("s", base64.StdEncoding.EncodeToString([]byte(keypad+"\r"))); err != nil {
			t.Fatal(err)
		}
		// 3. a password typed on the keyboard at a prompt, key by key
		for _, r := range typed {
			key(string(r))
		}
		key("\r")
		// 4. ▶ pastes a line, then a password is typed instead of Enter
		a.Run("s", "sudo -k whoami", 0, nil)
		for _, r := range typed {
			key(string(r))
		}
		key("\r")

		if !strings.Contains(c.out.String(), pw) || !strings.Contains(c.out.String(), keypad) {
			t.Fatalf("%s: the session did not get the secrets", kind)
		}
		list, err := a.store.CollectedList("")
		if err != nil {
			t.Fatal(err)
		}
		if len(list) == 0 {
			t.Fatalf("%s: the ▶ command was not collected at all", kind)
		}
		for _, g := range list {
			all := g.Signature
			for _, v := range g.Variants {
				all += "\n" + v.Raw
			}
			for _, s := range []string{pw, typed, keypad} {
				if strings.Contains(all, s) {
					t.Errorf("%s: collected %q contains a password", kind, all)
				}
			}
		}

		// the other side echoes everything (a device that does not hide passwords)
		if err := a.SessionLog("s", []string{"$ mytool --target db1 " + pw, "Password: " + keypad, "ok"}); err != nil {
			t.Fatal(err)
		}
		m := a.maskState()
		m.mu.Lock()
		l := m.logs["s"]
		check := func(when string) {
			for _, s := range l.masked {
				if strings.Contains(s, pw) || strings.Contains(s, keypad) {
					t.Errorf("%s: %s masked log shows a password: %q", kind, when, s)
				}
			}
		}
		check("live")
		a.remask(l) // after new rules, the log is masked again
		check("re-masked")
		m.mu.Unlock()

		a.LogForget("s")
		m.mu.Lock()
		if l.secrets != nil || l.raw != nil {
			t.Errorf("%s: closing the tab kept secrets or the raw log", kind)
		}
		m.mu.Unlock()
	}
}
