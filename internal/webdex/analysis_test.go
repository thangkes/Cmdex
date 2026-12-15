package webdex

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func entry(id int64, scheme, host, path, req, resp string, status int, mime string) *Entry {
	return &Entry{ID: id, Time: time.Now(), Method: strings.Fields(req)[0], Scheme: scheme, Host: host, Path: path,
		Status: status, Mime: mime, Req: []byte(req), Resp: []byte(resp), ReqLen: 0, RespLen: len(resp)}
}

func kinds(list []Issue) map[string]Issue {
	m := map[string]Issue{}
	for _, f := range list {
		m[f.Kind+"|"+f.Detail] = f
	}
	return m
}

func TestChecksPage(t *testing.T) {
	c := NewChecker()
	e := entry(1, "https", "app.test", "/login?token=abc&q=1",
		"GET /login?token=abc&q=1 HTTP/1.1\r\nHost: app.test\r\nOrigin: https://evil.test\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nServer: nginx/1.18.0\r\nSet-Cookie: sid=1; Path=/\r\nSet-Cookie: pref=x; Secure; HttpOnly; SameSite=Lax\r\n"+
			"Access-Control-Allow-Origin: https://evil.test\r\nAccess-Control-Allow-Credentials: true\r\n\r\n<html></html>", 200, "text/html")
	got := kinds(c.Check(e))
	for _, want := range []string{"token-url|token", "version|Server: nginx/1.18.0", "cookie|sid: Secure, HttpOnly, SameSite",
		"cors|reflects Origin + credentials", "no-hsts|", "no-csp|", "no-frame|"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	if _, ok := got["token-url|q"]; ok {
		t.Error("q is not a secret")
	}
	for k := range got {
		if strings.HasPrefix(k, "cookie|pref") {
			t.Error("pref has every flag")
		}
	}
	// the same again only counts
	if again := c.Check(e); len(again) != 0 {
		t.Errorf("seen before: %v", again)
	}
	if l := c.List(); l[0].Level != LevelMedium || l[0].Count != 2 || l[0].Entry != 1 {
		t.Errorf("list: %+v", l[0])
	}
}

func TestChecksSafePage(t *testing.T) {
	e := entry(2, "https", "ok.test", "/",
		"GET / HTTP/1.1\r\nHost: ok.test\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nStrict-Transport-Security: max-age=1\r\nContent-Security-Policy: default-src 'self'; frame-ancestors 'none'\r\nServer: nginx\r\n\r\nx", 200, "text/html")
	if f := NewChecker().Check(e); len(f) != 0 {
		t.Errorf("a careful page: %v", f)
	}
}

func TestChecksRequest(t *testing.T) {
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"1"}`)) + "."
	e := entry(3, "http", "old.test", "/login",
		"POST /login HTTP/1.1\r\nHost: old.test\r\nAuthorization: Bearer "+none+"\r\n\r\nuser=a&password=b", "", 0, "")
	got := kinds(NewChecker().Check(e))
	if _, ok := got["password-http|"]; !ok {
		t.Errorf("password over http: %v", got)
	}
	if _, ok := got["jwt-none|Authorization"]; !ok {
		t.Errorf("alg none: %v", got)
	}
}

func TestCompare(t *testing.T) {
	d, err := Compare("a\nb\nc\nd", "a\nB\nc\nd\ne")
	if err != nil {
		t.Fatal(err)
	}
	var ops []string
	for _, l := range d.Lines {
		ops = append(ops, l.Op+l.Text)
	}
	if got := strings.Join(ops, ","); got != "=a,-b,+B,=c,=d,+e" {
		t.Errorf("diff %s", got)
	}
	if d.Added != 2 || d.Removed != 1 || d.Same {
		t.Errorf("counts %+v", d)
	}
	if s, _ := Compare("x\r\ny", "x\ny"); !s.Same {
		t.Error("line endings are not a difference")
	}
	// too different: shown one after the other, quickly
	var a, b strings.Builder
	for i := 0; i < 5000; i++ {
		a.WriteString("a" + string(rune('0'+i%10)) + "\n")
		b.WriteString("b" + string(rune('0'+i%10)) + "\n")
	}
	start := time.Now()
	r, err := Compare(a.String(), b.String())
	if err != nil || !r.Rough || r.Added != 5000 || r.Removed != 5000 {
		t.Errorf("rough: %v %+v", err, r.Added)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("too slow")
	}
}

func TestDecoder(t *testing.T) {
	cases := []struct{ op, in, out string }{
		{OpBase64Enc, "héllo", "aMOpbGxv"},
		{OpBase64Dec, "aMOpbGxv", "héllo"},
		{OpBase64Dec, "aGk_Pw", "hi??"[:2] + "?" + "?"},
		{OpURLEnc, "a b&c", "a+b%26c"},
		{OpURLDec, "a+b%26c", "a b&c"},
		{OpHTMLEnc, `<a href="x">`, "&lt;a href=&#34;x&#34;&gt;"},
		{OpHTMLDec, "&lt;b&gt;&amp;", "<b>&"},
		{OpHexEnc, "AB", "4142"},
		{OpHexDec, "0x41 42", "AB"},
	}
	for _, c := range cases {
		got, err := Transform(c.op, c.in)
		if c.op == OpBase64Dec && c.in == "aGk_Pw" {
			if err != nil || got.Text != "hi??" {
				t.Errorf("url alphabet: %q %v", got.Text, err)
			}
			continue
		}
		if err != nil || got.Text != c.out {
			t.Errorf("%s(%q) = %q, %v; want %q", c.op, c.in, got.Text, err, c.out)
		}
	}
	if d, _ := Transform(OpBase64Dec, "AAEC"); len(d.Notes) == 0 || d.Notes[0] != "binary" {
		t.Errorf("binary: %+v", d)
	}
	if _, err := Transform(OpHexDec, "zz"); err == nil {
		t.Error("zz is not hex")
	}
	tok := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256"}`)) + "." +
		base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"7","exp":1000}`)) + ".sig"
	d, err := Transform(OpJWT, "Bearer "+tok)
	if err != nil || !strings.Contains(d.Text, `"sub": "7"`) || !strings.Contains(d.Text, "exp = 1970-01-01") {
		t.Fatalf("jwt: %v %s", err, d.Text)
	}
	if n := strings.Join(d.Notes, ","); n != "expired,not-verified" {
		t.Errorf("jwt notes %s", n)
	}
}

func TestHAR(t *testing.T) {
	e := entry(1, "https", "app.test", "/a?token=s3cret&q=1",
		"POST /a?token=s3cret&q=1 HTTP/1.1\r\nHost: app.test\r\nCookie: sid=abc\r\nAuthorization: Bearer xyz\r\nContent-Type: application/json\r\n\r\n{\"x\":1}",
		"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nSet-Cookie: sid=new; Secure\r\n\r\n{\"ok\":true}", 200, "application/json")
	e.Duration = 12 * time.Millisecond
	for _, hide := range []bool{false, true} {
		b, err := BuildHAR([]*Entry{e}, "0.0.0", hide)
		if err != nil {
			t.Fatal(err)
		}
		var v struct {
			Log struct {
				Version string `json:"version"`
				Entries []struct {
					Request struct {
						URL      string `json:"url"`
						PostData struct{ Text string }
					}
					Response struct {
						Status  int
						Content struct{ Text string }
					}
				}
			}
		}
		if err := json.Unmarshal(b, &v); err != nil || v.Log.Version != "1.2" || len(v.Log.Entries) != 1 {
			t.Fatalf("har: %v", err)
		}
		r := v.Log.Entries[0]
		if r.Response.Status != 200 || r.Response.Content.Text != `{"ok":true}` || r.Request.PostData.Text != `{"x":1}` {
			t.Errorf("har entry %+v", r)
		}
		s := string(b)
		for _, secret := range []string{"s3cret", "abc", "xyz", "sid=new"} {
			if strings.Contains(s, secret) == hide {
				t.Errorf("hide=%v: %q present=%v", hide, secret, !hide)
			}
		}
		if hide && !strings.Contains(r.Request.URL, "q=1") {
			t.Errorf("q kept: %s", r.Request.URL)
		}
	}
}
