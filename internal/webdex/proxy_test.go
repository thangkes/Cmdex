package webdex

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// testSetup starts a proxy and a client that trusts its authority. The
// proxy's upstream trusts the test server's certificate.
func testSetup(t *testing.T, ts *httptest.Server) (*Proxy, *http.Client) {
	t.Helper()
	ca, err := NewAuthority()
	if err != nil {
		t.Fatal(err)
	}
	p := NewProxy(ca, NewHistory())
	if ts != nil && ts.TLS != nil {
		p.tr.TLSClientConfig = ts.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	}
	addr, err := p.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	pu, _ := url.Parse("http://" + addr)
	c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(pu),
		TLSClientConfig: &tls.Config{RootCAs: ca.Pool()}}}
	return p, c
}

func TestProxyRecordsHTTPS(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "sid=abc")
		io.WriteString(w, `{"ok":true}`)
	}))
	defer ts.Close()
	p, c := testSetup(t, ts)
	resp, err := c.Post(ts.URL+"/api/login?x=1", "application/json", strings.NewReader(`{"user":"a"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != `{"ok":true}` {
		t.Fatalf("body %q", body)
	}
	list := p.Hist.List()
	if len(list) != 1 {
		t.Fatalf("%d entries", len(list))
	}
	s := list[0]
	if s.Method != "POST" || s.Scheme != "https" || s.Path != "/api/login?x=1" || s.Status != 200 || s.Mime != "application/json" || s.Resource != "data" {
		t.Fatalf("summary %+v", s)
	}
	d := p.Hist.Get(s.ID).Detail()
	if !strings.Contains(d.Request, `{"user":"a"}`) || !strings.Contains(d.Response, "Set-Cookie: sid=abc") || d.RespBody != `{"ok":true}` {
		t.Fatalf("detail %+v", d)
	}
}

func TestProxyScope(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hi") }))
	defer ts.Close()
	p, c := testSetup(t, ts)
	p.SetScope([]string{"*.example.com"})
	resp, err := c.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if n := len(p.Hist.List()); n != 0 {
		t.Fatalf("out of scope recorded: %d", n)
	}
	p.SetScope([]string{"127.0.0.1"})
	resp, _ = c.Get(ts.URL + "/")
	resp.Body.Close()
	if n := len(p.Hist.List()); n != 1 {
		t.Fatalf("in scope not recorded: %d", n)
	}
	if !matchScope([]string{"*.example.com"}, "example.com") || !matchScope([]string{"*.example.com"}, "a.b.example.com") || matchScope([]string{"*.example.com"}, "badexample.com") {
		t.Fatal("scope match")
	}
	if p.InScope("smartscreen.microsoft.com:443") {
		t.Fatal("browser noise recorded")
	}
}

func TestProxyIntercept(t *testing.T) {
	got := make(chan string, 4)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- r.Method + " " + r.URL.Path + " " + string(b)
		io.WriteString(w, "done")
	}))
	defer ts.Close()
	p, c := testSetup(t, ts)
	heldc := make(chan Held, 4)
	p.OnHeld = func(h Held) { heldc <- h }
	p.SetIntercept(true)

	// edited: the path and body change on the way
	res := make(chan string, 1)
	go func() {
		resp, err := c.Post(ts.URL+"/a", "text/plain", strings.NewReader("one"))
		if err != nil {
			res <- "err " + err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		res <- string(b)
	}()
	h := <-heldc
	if len(p.HeldList()) != 1 {
		t.Fatal("not held")
	}
	edited := strings.Replace(strings.Replace(h.Raw, "POST /a", "PUT /b", 1), "\r\n\r\none", "\r\n\r\ntwo-two", 1)
	if err := p.Release(h.ID, edited, false); err != nil {
		t.Fatal(err)
	}
	if s := <-got; s != "PUT /b two-two" {
		t.Fatalf("server got %q", s)
	}
	if r := <-res; r != "done" {
		t.Fatalf("client got %q", r)
	}

	// dropped: the server never sees it
	go func() {
		resp, err := c.Get(ts.URL + "/c")
		if err == nil {
			resp.Body.Close()
		}
		res <- "x"
	}()
	h = <-heldc
	p.Release(h.ID, "", true)
	<-res
	select {
	case s := <-got:
		t.Fatalf("dropped request arrived: %q", s)
	case <-time.After(200 * time.Millisecond):
	}

	// turning Intercept off lets a held request go unchanged
	go func() {
		resp, err := c.Get(ts.URL + "/d")
		if err == nil {
			resp.Body.Close()
		}
		res <- "x"
	}()
	<-heldc
	p.SetIntercept(false)
	if s := <-got; s != "GET /d " {
		t.Fatalf("released %q", s)
	}
	<-res
	var notes []string
	for _, s := range p.Hist.List() {
		notes = append(notes, s.Note)
	}
	if strings.Join(notes, ",") != "edited,dropped," {
		t.Fatalf("notes %v", notes)
	}
}

func TestProxyGzipShown(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<p>plain</p>")
	}))
	defer ts.Close()
	p, c := testSetup(t, ts)
	resp, err := c.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	d := p.Hist.Get(p.Hist.List()[0].ID).Detail()
	if d.RespBody != "<p>plain</p>" || d.Resource != "page" {
		t.Fatalf("%+v", d)
	}
}

func TestProxyRefusesItself(t *testing.T) {
	p, c := testSetup(t, nil)
	resp, err := c.Get("http://" + p.Addr() + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestRepeat(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		io.WriteString(w, r.Method+" "+r.URL.Path+" "+string(b))
	}))
	defer ts.Close()
	p, _ := testSetup(t, ts)
	u, _ := url.Parse(ts.URL)
	e, err := p.Repeat("POST /r HTTP/1.1\nHost: "+u.Host+"\n\nbody", "http", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Detail(); d.RespBody != "POST /r body" || d.Note != "repeater" || d.Status != 200 {
		t.Fatalf("%+v", d)
	}
	if _, err := p.Repeat("GET / HTTP/1.1\nHost: x\n\n", "http", p.Addr()); err == nil {
		t.Fatal("repeat to itself")
	}
	sc, host, err := Target("https://Example.com")
	if err != nil || sc != "https" || host != "Example.com:443" {
		t.Fatal(sc, host, err)
	}
	if _, _, err := Target("file:///c:/x"); err == nil {
		t.Fatal("file target")
	}
	if _, err := NormalizeURL("javascript:alert(1)"); err == nil {
		t.Fatal("javascript url")
	}
	if u, _ := NormalizeURL("lab.local/a"); u != "https://lab.local/a" {
		t.Fatal(u)
	}
}

func TestParseRaw(t *testing.T) {
	req, body, err := ParseRaw("POST /x?y=1 HTTP/1.1\nHost: h.test\nContent-Length: 999\nX-A: b\n\nhello", "https", "h.test:443")
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "POST" || req.URL.String() != "https://h.test:443/x?y=1" || string(body) != "hello" || req.Header.Get("X-A") != "b" {
		t.Fatalf("%v %q", req.URL, body)
	}
	if _, _, err := ParseRaw("", "http", "h"); err == nil {
		t.Fatal("empty accepted")
	}
}

func TestHistoryLimits(t *testing.T) {
	h := NewHistory()
	h.MaxKeep = 3
	for i := 0; i < 5; i++ {
		h.add(&Entry{ID: h.newID(), Req: []byte("x")})
	}
	l := h.List()
	if len(l) != 3 || l[0].ID != 3 {
		t.Fatalf("%+v", l)
	}
	if h.Get(1) != nil || h.Get(5) == nil {
		t.Fatal("get")
	}
}
