package webdex

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The commands are run for real (when bash/curl or PowerShell are there),
// and the server checks what arrived is the request written.
func TestAsCommandRuns(t *testing.T) {
	body := "{\"a\":\"it's $HOME `x` \\\"q\\\" ü\",\n\"b\":\t1}"
	got := make(chan string, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- r.Method + "|" + r.URL.RequestURI() + "|" + r.Header.Get("Content-Type") + "|" + r.Header.Get("X-Test") + "|" + r.Header.Get("Cookie") + "|" + string(b)
		io.WriteString(w, "ok")
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	raw := "PUT /p/a%20b?x=1&y='2' HTTP/1.1\r\nHost: " + u.Host + "\r\nContent-Type: application/json\r\nX-Test: it's \"fine\"\r\nCookie: sid=abc; t=1\r\nAccept-Encoding: gzip\r\n\r\n" + body
	want := "PUT|/p/a%20b?x=1&y='2'|application/json|it's \"fine\"|sid=abc; t=1|" + body

	run := func(name string, cmd *exec.Cmd) {
		t.Helper()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		select {
		case s := <-got:
			if s != want {
				t.Fatalf("%s sent\n%q\nwant\n%q", name, s, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: nothing arrived", name)
		}
	}
	c, err := AsCommand(raw, "http", u.Host, FormatCurl)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Secrets, ",") != "sid=abc; t=1,t=1" {
		t.Fatalf("secrets %q", c.Secrets)
	}
	if _, err := exec.LookPath("bash"); err == nil && runtime.GOOS != "windows" {
		// (Git Bash on Windows reads its arguments in the ANSI code page)
		run("curl", exec.Command("bash", "-c", c.Line+" >/dev/null"))
	} else if err == nil && gitBash() {
		a, _ := AsCommand(strings.ReplaceAll(raw, "ü", "u"), "http", u.Host, FormatCurl)
		want0 := want
		want = strings.ReplaceAll(want, "ü", "u")
		run("curl", exec.Command("bash", "-c", a.Line+" >/dev/null"))
		want = want0
	}
	if runtime.GOOS == "windows" {
		p, err := AsCommand(raw, "http", u.Host, FormatPowerShell)
		if err != nil {
			t.Fatal(err)
		}
		run("powershell", exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", p.Line+" | Out-Null"))
	}
}

func TestAsCommandRefuses(t *testing.T) {
	if _, err := AsCommand("POST / HTTP/1.1\nHost: h\n\n\x00\x01bin", "http", "h", FormatCurl); err == nil {
		t.Fatal("binary body accepted")
	}
	if _, err := AsCommand("GET / HTTP/1.1\nHost: h\nX-A: a\u202eb\n\n", "http", "h", FormatCurl); err == nil {
		t.Fatal("hidden character accepted")
	}
	c, err := AsCommand("GET / HTTP/1.1\nHost: h\nAuthorization: Bearer tok\n\n", "https", "h:443", FormatCurl)
	if err != nil || c.Line != "curl -sS -i 'https://h/' -H 'Authorization: Bearer tok'" || strings.Join(c.Secrets, ",") != "Bearer tok,tok" {
		t.Fatalf("%q %v %v", c.Line, c.Secrets, err)
	}
}

// gitBash reports whether "bash" is Git Bash: on Windows it may be WSL's,
// which runs in a Linux VM that cannot reach the test server.
func gitBash() bool {
	out, err := exec.Command("bash", "-c", "uname -s").Output()
	s := strings.ToUpper(string(out))
	return err == nil && (strings.HasPrefix(s, "MINGW") || strings.HasPrefix(s, "MSYS"))
}
