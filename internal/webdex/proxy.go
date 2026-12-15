package webdex

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Proxy is the intercepting proxy between Webdex's browser and the web. It
// listens on 127.0.0.1 only. Requests to hosts in scope are recorded (and
// held while Intercept is on); others pass through unrecorded.
type Proxy struct {
	CA   *Authority
	Hist *History

	// OnEntry is told about each new recorded entry; OnHeld about each
	// request held by Intercept. Either may be nil.
	OnEntry func(Summary)
	OnHeld  func(Held)
	// OnRecord sees each recorded entry itself (the passive checks).
	OnRecord func(*Entry)

	ln   net.Listener
	addr string
	tr   *http.Transport

	mu        sync.Mutex
	scope     []string
	intercept bool
	held      map[int64]*held
	conns     map[net.Conn]struct{}
	closed    bool
}

// Held is a request Intercept is holding, as raw text to edit.
type Held struct {
	ID     int64  `json:"id"`
	Time   int64  `json:"time"`
	Method string `json:"method"`
	URL    string `json:"url"`
	Raw    string `json:"raw"`
}

type held struct {
	Held
	done chan decision
}

type decision struct {
	raw  string
	drop bool
}

// MaxForward is the largest body the proxy passes on (it reads bodies whole).
const MaxForward = 64 << 20

// NewProxy makes a proxy signing with ca and recording into hist.
func NewProxy(ca *Authority, hist *History) *Proxy {
	return &Proxy{CA: ca, Hist: hist, held: map[int64]*held{}, conns: map[net.Conn]struct{}{}, tr: newTransport()}
}

func newTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 nil, // straight to the web, whatever the system proxy is
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		DisableCompression:    true, // bodies pass as they are; Webdex decodes them to show
		ForceAttemptHTTP2:     false,
		ExpectContinueTimeout: time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS10}, // old device pages; certificates are still checked
	}
}

// Start listens on a free port of 127.0.0.1 and serves until Close.
func (p *Proxy) Start() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	p.ln, p.addr = ln, ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if !p.track(c, true) {
				c.Close()
				return
			}
			go func() {
				defer p.track(c, false)
				defer c.Close()
				p.serveConn(c)
			}()
		}
	}()
	return p.addr, nil
}

// Addr is where the proxy listens.
func (p *Proxy) Addr() string { return p.addr }

func (p *Proxy) track(c net.Conn, add bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if add {
		if p.closed {
			return false
		}
		p.conns[c] = struct{}{}
	} else {
		delete(p.conns, c)
	}
	return true
}

// Close stops the proxy: held requests are dropped, connections closed.
func (p *Proxy) Close() {
	p.mu.Lock()
	p.closed = true
	for _, h := range p.held {
		close(h.done)
	}
	p.held = map[int64]*held{}
	for c := range p.conns {
		c.Close()
	}
	p.mu.Unlock()
	if p.ln != nil {
		p.ln.Close()
	}
	p.tr.CloseIdleConnections()
}

// ---- scope and intercept ----------------------------------------------------

// SetScope sets the hosts recorded: names, or "*.example.com" for a domain
// and its subdomains. Empty: every host.
func (p *Proxy) SetScope(hosts []string) {
	var clean []string
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h != "" {
			clean = append(clean, h)
		}
	}
	p.mu.Lock()
	p.scope = clean
	p.mu.Unlock()
}

// Scope returns the hosts recorded (empty: all).
func (p *Proxy) Scope() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.scope...)
}

// InScope reports whether requests to host are recorded.
func (p *Proxy) InScope(host string) bool {
	name := hostname(host)
	if Noise(name) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return matchScope(p.scope, name)
}

func matchScope(scope []string, name string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		if s == name {
			return true
		}
		if d, ok := strings.CutPrefix(s, "*."); ok && (name == d || strings.HasSuffix(name, "."+d)) {
			return true
		}
	}
	return false
}

// noise is the browser's own traffic (Edge's services), never recorded.
var noise = []string{"smartscreen.microsoft.com", "config.edge.skype.com", "edge.microsoft.com", "msedge.net",
	"events.data.microsoft.com", "edge.activity.windows.com", "update.googleapis.com", "msftconnecttest.com"}

// Noise reports whether host is the browser's own background traffic.
func Noise(name string) bool {
	for _, n := range noise {
		if name == n || strings.HasSuffix(name, "."+n) {
			return true
		}
	}
	return false
}

// SetIntercept turns holding requests on or off. Off lets every held
// request go on unchanged.
func (p *Proxy) SetIntercept(on bool) {
	p.mu.Lock()
	p.intercept = on
	var release []*held
	if !on {
		for id, h := range p.held {
			release = append(release, h)
			delete(p.held, id)
		}
	}
	p.mu.Unlock()
	for _, h := range release {
		h.done <- decision{raw: h.Raw}
	}
}

// Intercepting reports whether requests are held.
func (p *Proxy) Intercepting() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.intercept
}

// HeldList returns the requests being held, oldest first.
func (p *Proxy) HeldList() []Held {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Held, 0, len(p.held))
	for _, h := range p.held {
		out = append(out, h.Held)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Release lets a held request go, as raw (edited or not), or drops it.
func (p *Proxy) Release(id int64, raw string, drop bool) error {
	p.mu.Lock()
	h := p.held[id]
	delete(p.held, id)
	p.mu.Unlock()
	if h == nil {
		return errors.New("that request is no longer held")
	}
	h.done <- decision{raw: raw, drop: drop}
	return nil
}

// hold waits for the user's decision on a request.
func (p *Proxy) hold(id int64, method, url, raw string) (decision, bool) {
	p.mu.Lock()
	if !p.intercept || p.closed {
		p.mu.Unlock()
		return decision{raw: raw}, true
	}
	h := &held{Held: Held{ID: id, Time: time.Now().UnixMilli(), Method: method, URL: url, Raw: raw}, done: make(chan decision, 1)}
	p.held[id] = h
	p.mu.Unlock()
	if p.OnHeld != nil {
		p.OnHeld(h.Held)
	}
	d, ok := <-h.done
	return d, ok
}

// ---- serving ----------------------------------------------------------------

func (p *Proxy) serveConn(c net.Conn) {
	br := bufio.NewReader(c)
	for {
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		if req.Method == http.MethodConnect {
			p.serveTLS(c, br, req.Host)
			return
		}
		if req.URL.Host == "" || p.isSelf(req.URL.Host) {
			writeError(c, http.StatusBadRequest, "This is Webdex's proxy: it only passes requests on.")
			return
		}
		if !p.exchange(c, br, req, "http", req.URL.Host) {
			return
		}
	}
}

func (p *Proxy) isSelf(host string) bool {
	h, port, _ := net.SplitHostPort(host)
	_, myPort, _ := net.SplitHostPort(p.addr)
	return port == myPort && (h == "127.0.0.1" || h == "localhost" || h == "::1")
}

// serveTLS answers a CONNECT: it speaks TLS to the browser with a
// certificate for the host, then reads the requests inside.
func (p *Proxy) serveTLS(c net.Conn, br *bufio.Reader, host string) {
	if _, port, err := net.SplitHostPort(host); err != nil || port == "" {
		host = net.JoinHostPort(host, "443")
	}
	if p.isSelf(host) {
		writeError(c, http.StatusBadRequest, "This is Webdex's proxy.")
		return
	}
	io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
	name := hostname(host)
	tc := tls.Server(&bufConn{Conn: c, r: br}, &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
		GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if h.ServerName != "" {
				return p.CA.For(h.ServerName)
			}
			return p.CA.For(name)
		},
	})
	tc.SetDeadline(time.Now().Add(20 * time.Second))
	if err := tc.Handshake(); err != nil {
		return
	}
	tc.SetDeadline(time.Time{})
	tbr := bufio.NewReader(tc)
	for {
		req, err := http.ReadRequest(tbr)
		if err != nil {
			return
		}
		if !p.exchange(tc, tbr, req, "https", host) {
			return
		}
	}
}

// bufConn reads what the CONNECT's reader already holds first.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufConn) Read(p []byte) (int, error) { return b.r.Read(p) }

var hopHeaders = []string{"Connection", "Keep-Alive", "Proxy-Connection", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

func removeHop(h http.Header, keepUpgrade bool) {
	if c := h.Get("Connection"); c != "" && !keepUpgrade {
		for _, f := range strings.Split(c, ",") {
			if f = strings.TrimSpace(f); f != "" {
				h.Del(f)
			}
		}
	}
	for _, k := range hopHeaders {
		if keepUpgrade && (k == "Connection" || k == "Upgrade") {
			continue
		}
		h.Del(k)
	}
}

func isUpgrade(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") && r.Header.Get("Upgrade") != ""
}

// exchange passes one request on and its response back, recording both
// when the host is in scope. It reports whether the connection goes on.
func (p *Proxy) exchange(w net.Conn, br *bufio.Reader, req *http.Request, scheme, host string) bool {
	start := time.Now()
	body, err := io.ReadAll(io.LimitReader(req.Body, MaxForward+1))
	req.Body.Close()
	if err != nil {
		return false
	}
	if len(body) > MaxForward {
		writeError(w, http.StatusRequestEntityTooLarge, "Webdex passes bodies up to 64 MB.")
		return false
	}
	ws := isUpgrade(req)
	removeHop(req.Header, ws)
	if req.Header.Get("Accept-Encoding") != "" {
		req.Header.Set("Accept-Encoding", "gzip, deflate") // encodings Webdex can show
	}
	req.URL.Scheme, req.URL.Host = scheme, host
	if req.Host == "" {
		req.Host = host
	}
	record := p.InScope(host)
	e := &Entry{Time: start, Method: req.Method, Scheme: scheme, Host: hostForURL(scheme, host), Path: req.URL.RequestURI()}
	if record {
		e.ID = p.Hist.newID()
	}
	raw := dumpRequest(req, body)
	if record && !ws {
		d, ok := p.hold(e.ID, req.Method, e.URL(), string(raw))
		if !ok || d.drop {
			e.Note, e.Req, e.ReqLen = "dropped", keep(raw), len(body)
			p.add(e)
			writeError(w, http.StatusBadGateway, "Webdex dropped this request (Intercept).")
			return false
		}
		if d.raw != string(raw) {
			nreq, nbody, err := ParseRaw(d.raw, scheme, host)
			if err != nil {
				e.Note, e.Req, e.ReqLen = "edit not valid: "+err.Error(), keep(raw), len(body)
				p.add(e)
				writeError(w, http.StatusBadRequest, "Webdex could not read the edited request: "+err.Error())
				return false
			}
			req, body = nreq, nbody
			e.Method, e.Path, e.Note = req.Method, req.URL.RequestURI(), "edited"
			raw = dumpRequest(req, body)
		}
	}
	e.Req, e.ReqLen = keep(raw), len(body)
	if ws {
		return p.tunnel(w, br, req, scheme, host, e, record)
	}
	resp, rbody, err := p.send(req, body)
	e.Duration = time.Since(start)
	if err != nil {
		e.Note = "error: " + err.Error()
		if record {
			p.add(e)
		}
		writeError(w, http.StatusBadGateway, upstreamHelp(host, err))
		return false
	}
	e.Status, e.Mime, e.RespLen = resp.StatusCode, mediaType(resp.Header), len(rbody)
	e.Resp = keep(dumpResponse(resp, rbody))
	if record {
		p.add(e)
	}
	keepAlive := !req.Close && !resp.Close
	resp.Close = !keepAlive
	resp.Request = req
	if err := resp.Write(w); err != nil {
		return false
	}
	return keepAlive
}

func (p *Proxy) add(e *Entry) {
	if e.ID == 0 {
		return
	}
	p.Hist.add(e)
	if p.OnRecord != nil {
		p.OnRecord(e)
	}
	if p.OnEntry != nil {
		p.OnEntry(e.Summary())
	}
}

// send passes req on and reads its response whole.
func (p *Proxy) send(req *http.Request, body []byte) (*http.Response, []byte, error) {
	req.RequestURI = ""
	if len(body) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(body))
	} else {
		req.Body = http.NoBody
	}
	req.ContentLength = int64(len(body))
	req.TransferEncoding = nil
	req.Header.Del("Content-Length")
	resp, err := p.tr.RoundTrip(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	rbody, err := io.ReadAll(io.LimitReader(resp.Body, MaxForward+1))
	if err != nil {
		return nil, nil, err
	}
	if len(rbody) > MaxForward {
		return nil, nil, errors.New("the response is larger than 64 MB")
	}
	removeHop(resp.Header, false)
	resp.Body = io.NopCloser(bytes.NewReader(rbody))
	resp.ContentLength = int64(len(rbody))
	resp.TransferEncoding = nil
	resp.Header.Del("Content-Length")
	return resp, rbody, nil
}

// Repeat sends a request written by hand (Repeater) to scheme://host and
// records it, whatever the scope.
func (p *Proxy) Repeat(raw, scheme, host string) (*Entry, error) {
	req, body, err := ParseRaw(raw, scheme, host)
	if err != nil {
		return nil, err
	}
	if p.isSelf(host) {
		return nil, errors.New("that is Webdex's own proxy")
	}
	if len(body) > MaxForward {
		return nil, errors.New("Webdex sends bodies up to 64 MB")
	}
	removeHop(req.Header, false)
	start := time.Now()
	e := &Entry{ID: p.Hist.newID(), Time: start, Method: req.Method, Scheme: scheme, Host: hostForURL(scheme, host),
		Path: req.URL.RequestURI(), Note: "repeater"}
	raw2 := dumpRequest(req, body)
	e.Req, e.ReqLen = keep(raw2), len(body)
	resp, rbody, err := p.send(req, body)
	e.Duration = time.Since(start)
	if err != nil {
		e.Note = "repeater · error: " + err.Error()
		p.add(e)
		return e, nil
	}
	e.Status, e.Mime, e.RespLen = resp.StatusCode, mediaType(resp.Header), len(rbody)
	e.Resp = keep(dumpResponse(resp, rbody))
	p.add(e)
	return e, nil
}

// tunnel passes a WebSocket on: the upgrade is recorded, the frames are
// only relayed.
func (p *Proxy) tunnel(w net.Conn, br *bufio.Reader, req *http.Request, scheme, host string, e *Entry, record bool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var up net.Conn
	var err error
	if scheme == "https" {
		d := &tls.Dialer{Config: &tls.Config{ServerName: hostname(host), NextProtos: []string{"http/1.1"}, MinVersion: tls.VersionTLS10}}
		up, err = d.DialContext(ctx, "tcp", host)
	} else {
		up, err = (&net.Dialer{}).DialContext(ctx, "tcp", withPort(host, "80"))
	}
	e.Socket = true
	if err != nil {
		e.Note = "error: " + err.Error()
		if record {
			p.add(e)
		}
		writeError(w, http.StatusBadGateway, upstreamHelp(host, err))
		return false
	}
	defer up.Close()
	req.RequestURI = ""
	if err := req.Write(up); err != nil {
		return false
	}
	ubr := bufio.NewReader(up)
	resp, err := http.ReadResponse(ubr, req)
	if err != nil {
		return false
	}
	e.Status, e.Duration = resp.StatusCode, time.Since(e.Time)
	var head bytes.Buffer
	fmt.Fprintf(&head, "HTTP/1.1 %s\r\n", resp.Status)
	resp.Header.Write(&head)
	head.WriteString("\r\n")
	e.Resp = head.Bytes()
	if record {
		p.add(e)
	}
	if _, err := w.Write(head.Bytes()); err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		return false
	}
	done := make(chan struct{}, 2)
	go func() { io.Copy(up, br); done <- struct{}{} }()
	go func() { io.Copy(w, ubr); done <- struct{}{} }()
	<-done
	return false
}

// ---- helpers ----------------------------------------------------------------

func hostname(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

func withPort(host, port string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port)
}

// hostForURL drops the scheme's default port.
func hostForURL(scheme, host string) string {
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		if strings.Contains(h, ":") {
			return "[" + h + "]"
		}
		return h
	}
	return host
}

func keep(b []byte) []byte {
	head, body := split(b)
	if len(body) <= MaxBody {
		return b
	}
	return append([]byte(head), body[:MaxBody]...)
}

// dumpRequest writes a request as it goes on the wire (headers sorted).
func dumpRequest(req *http.Request, body []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\n", req.Method, req.URL.RequestURI())
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	fmt.Fprintf(&b, "Host: %s\r\n", host)
	h := req.Header.Clone()
	h.Del("Host")
	if len(body) > 0 || req.Method == http.MethodPost || req.Method == http.MethodPut || req.Method == http.MethodPatch {
		h.Set("Content-Length", strconv.Itoa(len(body)))
	}
	h.Write(&b)
	b.WriteString("\r\n")
	b.Write(body)
	return b.Bytes()
}

func dumpResponse(resp *http.Response, body []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "HTTP/1.1 %s\r\n", resp.Status)
	h := resp.Header.Clone()
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Write(&b)
	b.WriteString("\r\n")
	b.Write(body)
	return b.Bytes()
}

// ParseRaw reads a request typed or edited by hand (line ends \n or \r\n)
// for scheme://host. Content-Length is set to the body's length.
func ParseRaw(raw, scheme, host string) (*http.Request, []byte, error) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	headText, body, _ := strings.Cut(text, "\n\n")
	lines := strings.Split(strings.TrimLeft(headText, "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return nil, nil, errors.New("the first line is empty")
	}
	var head strings.Builder
	for _, l := range lines {
		if strings.HasPrefix(strings.ToLower(l), "content-length:") {
			continue
		}
		head.WriteString(strings.TrimRight(l, "\r"))
		head.WriteString("\r\n")
	}
	if body != "" {
		fmt.Fprintf(&head, "Content-Length: %d\r\n", len(body))
	}
	head.WriteString("\r\n")
	req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(head.String() + body)))
	if err != nil {
		return nil, nil, err
	}
	b, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, nil, err
	}
	req.URL.Scheme, req.URL.Host = scheme, host
	if req.Host == "" {
		req.Host = host
	}
	return req, b, nil
}

func writeError(w io.Writer, code int, msg string) {
	body := "Webdex: " + msg + "\n"
	fmt.Fprintf(w, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\nCache-Control: no-store\r\n\r\n%s",
		code, http.StatusText(code), len(body), body)
}

func upstreamHelp(host string, err error) string {
	var cert *tls.CertificateVerificationError
	switch {
	case errors.As(err, &cert):
		return "the certificate of " + hostname(host) + " is not trusted (self-signed or expired), so Webdex did not connect. Trusting a device's own certificate comes in a later version."
	default:
		return "could not reach " + hostname(host) + ": " + err.Error()
	}
}
