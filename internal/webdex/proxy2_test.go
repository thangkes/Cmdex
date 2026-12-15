package webdex

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTrustDeviceCertificate(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "device page") }))
	defer ts.Close()
	p, c := testSetup(t, nil) // the proxy does not know the test server's authority: like a self-signed device
	var mu sync.Mutex
	var probs []CertProblem
	p.OnCert = func(cp CertProblem) { mu.Lock(); probs = append(probs, cp); mu.Unlock() }
	get := func() (int, string) {
		resp, err := c.Get(ts.URL + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	code, body := get()
	if code != http.StatusBadGateway || !strings.Contains(body, "Trust this device") {
		t.Fatalf("refused: %d %s", code, body)
	}
	get() // the same certificate again: no second notice
	mu.Lock()
	if len(probs) != 1 {
		t.Fatalf("notices %d", len(probs))
	}
	prob := probs[0]
	mu.Unlock()
	host := strings.TrimPrefix(ts.URL, "https://")
	if prob.Host != host || prob.Fingerprint != Fingerprint(ts.Certificate().Raw) {
		t.Fatalf("problem %+v", prob)
	}
	if err := p.TrustCert(host, "00"+prob.Fingerprint[2:]); err != nil {
		t.Fatal(err)
	}
	if code, _ := get(); code != http.StatusBadGateway {
		t.Fatal("another fingerprint must not be trusted")
	}
	if err := p.TrustCert(host, strings.ToUpper(prob.Fingerprint)); err != nil {
		t.Fatal(err)
	}
	if code, body := get(); code != 200 || body != "device page" {
		t.Fatalf("trusted: %d %s", code, body)
	}
	p.Untrust(host)
	if code, _ := get(); code != http.StatusBadGateway {
		t.Fatal("untrusted again")
	}
	if _, err := NormalizeFingerprint("abc"); err == nil {
		t.Fatal("short fingerprint")
	}
}

func TestRules(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("X-Seen-Role", r.Header.Get("X-Role"))
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Server", "nginx/1.2")
		z := gzip.NewWriter(w)
		io.WriteString(z, "<p>role=user</p>")
		z.Close()
	}))
	defer ts.Close()
	p, c := testSetup(t, ts)
	if err := p.SetRules([]Rule{{On: true, Where: RuleReqHead, Match: "", Replace: "X-Role: admin"},
		{On: true, Where: RuleRespBody, Match: `role=(\w+)`, Replace: "role=[$1]", Regex: true},
		{On: true, Where: RuleRespHead, Match: "Server: nginx/1.2", Replace: ""},
		{On: false, Where: RuleRespBody, Match: "p>", Replace: "x>"}}); err != nil {
		t.Fatal(err)
	}
	resp, err := c.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "<p>role=[user]</p>" || resp.Header.Get("X-Seen-Role") != "admin" || resp.Header.Get("Server") != "" {
		t.Fatalf("ruled: %q %v", b, resp.Header)
	}
	s := p.Hist.List()[0]
	if !strings.Contains(s.Note, "rule") || !s.Edited {
		t.Fatalf("note %+v", s)
	}
	for _, bad := range [][]Rule{{{On: true, Where: "nowhere", Match: "a"}}, {{On: true, Where: RuleReqBody, Match: ""}},
		{{On: true, Where: RuleReqHead, Match: "(", Regex: true}}, {{On: true, Where: RuleReqHead, Match: "a", Replace: "x\r\nEvil: 1"}}} {
		if err := p.SetRules(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestStreamLargeResponse(t *testing.T) {
	big := bytes.Repeat([]byte("0123456789abcdef"), (StreamAbove+5<<20)/16)
	for _, sized := range []bool{true, false} {
		ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			if !sized {
				w.(http.Flusher).Flush() // unknown length: chunked
			}
			w.Write(big)
		}))
		p, c := testSetup(t, ts)
		resp, err := c.Get(ts.URL + "/big.bin")
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		ts.Close()
		if !bytes.Equal(got, big) {
			t.Fatalf("sized=%v: got %d bytes, want %d", sized, len(got), len(big))
		}
		var e *Entry
		for i := 0; i < 50 && e == nil; i++ { // recorded once the stream ends
			if l := p.Hist.List(); len(l) == 1 {
				e = p.Hist.Get(l[0].ID)
			} else {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if e == nil || !strings.Contains(e.Note, "streamed") || e.RespLen < len(big) {
			t.Fatalf("sized=%v: entry %+v", sized, e)
		}
		if _, body := split(e.Resp); len(body) != MaxBody {
			t.Fatalf("kept %d", len(body))
		}
	}
}

// wsServer answers a WebSocket upgrade and echoes text frames back in
// upper case (unmasked, as servers send).
func wsServer(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-WebSocket-Extensions") != "" {
			t.Error("compression should have been removed")
		}
		h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		conn, brw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+
			base64.StdEncoding.EncodeToString(h[:])+"\r\n\r\n")
		for {
			op, msg, err := readFrame(brw.Reader)
			if err != nil || op == 8 {
				return
			}
			conn.Write(frame(op, []byte(strings.ToUpper(string(msg))), false))
		}
	}))
}

func frame(op byte, payload []byte, mask bool) []byte {
	b := []byte{0x80 | op}
	n := len(payload)
	m := byte(0)
	if mask {
		m = 0x80
	}
	switch {
	case n < 126:
		b = append(b, m|byte(n))
	case n < 65536:
		b = append(b, m|126, byte(n>>8), byte(n))
	default:
		b = append(b, m|127)
		b = binary.BigEndian.AppendUint64(b, uint64(n))
	}
	p := append([]byte{}, payload...)
	if mask {
		key := []byte{1, 2, 3, 4}
		b = append(b, key...)
		for i := range p {
			p[i] ^= key[i%4]
		}
	}
	return append(b, p...)
}

func readFrame(r *bufio.Reader) (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := int(h[1] & 0x7f)
	if n == 126 {
		var x [2]byte
		io.ReadFull(r, x[:])
		n = int(binary.BigEndian.Uint16(x[:]))
	} else if n == 127 {
		var x [8]byte
		io.ReadFull(r, x[:])
		n = int(binary.BigEndian.Uint64(x[:]))
	}
	var key [4]byte
	if h[1]&0x80 != 0 {
		io.ReadFull(r, key[:])
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return 0, nil, err
	}
	if h[1]&0x80 != 0 {
		for i := range p {
			p[i] ^= key[i%4]
		}
	}
	return h[0] & 0x0f, p, nil
}

func TestWebSocketRecorded(t *testing.T) {
	ts := wsServer(t)
	defer ts.Close()
	p, _ := testSetup(t, nil)
	frames := make(chan int, 10)
	p.OnFrames = func(id int64, n int) { frames <- n }
	conn, err := net.Dial("tcp", p.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	host := strings.TrimPrefix(ts.URL, "http://")
	io.WriteString(conn, "GET "+ts.URL+"/ws HTTP/1.1\r\nHost: "+host+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Extensions: permessage-deflate\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", err, resp)
	}
	long := strings.Repeat("x", 70000)
	for _, msg := range []string{"hello", long} {
		conn.Write(frame(1, []byte(msg), true))
		op, got, err := readFrame(br)
		if err != nil || op != 1 || string(got) != strings.ToUpper(msg) {
			t.Fatalf("echo: %v %d %d", err, op, len(got))
		}
	}
	conn.Write(frame(8, []byte{3, 232}, true))
	select {
	case <-frames:
	case <-time.After(3 * time.Second):
		t.Fatal("no frames notice")
	}
	e := p.Hist.Get(p.Hist.List()[0].ID)
	time.Sleep(400 * time.Millisecond)
	fs, n := e.Frames()
	if !e.Socket || n != 5 || len(fs) != 5 {
		t.Fatalf("frames %d %d", n, len(fs))
	}
	if !fs[0].Out || fs[0].Text != "hello" || fs[1].Out || fs[1].Text != "HELLO" {
		t.Fatalf("first frames %+v %+v", fs[0], fs[1])
	}
	if !fs[2].Cut || fs[2].Len != 70000 || len(fs[2].Text) != FramePreview {
		t.Fatalf("long frame %+v", fs[2].Len)
	}
	if fs[4].Op != "close" || fs[4].Text != "code 1000" {
		t.Fatalf("close %+v", fs[4])
	}
}
