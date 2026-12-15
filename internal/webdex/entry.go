package webdex

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Entry is one request and its response, as they went over the wire.
type Entry struct {
	ID       int64
	Time     time.Time
	Method   string
	Scheme   string // http or https
	Host     string // host[:port], as the request named it
	Path     string // path and query
	Status   int    // 0: no response (dropped, failed)
	Mime     string // the response's media type
	Req      []byte // the request as sent: head and body
	Resp     []byte // the response as received
	ReqLen   int    // full body sizes (Req and Resp keep at most MaxBody)
	RespLen  int
	Duration time.Duration
	Note     string // edited, dropped, rule, streamed, error…
	Socket   bool   // a WebSocket: its frames are recorded as they go

	fmu        sync.Mutex
	frames     []Frame
	frameBytes int
	frameCount int
}

// MaxBody is the most of one body an entry keeps; what is sent is never cut.
const MaxBody = 2 << 20

// StreamAbove: larger response bodies are passed on as they arrive, and
// only their first MaxBody bytes are kept.
const StreamAbove = 16 << 20

// Summary is an entry's row in the history.
type Summary struct {
	ID       int64  `json:"id"`
	Time     int64  `json:"time"` // ms
	Method   string `json:"method"`
	Scheme   string `json:"scheme"`
	Host     string `json:"host"`
	Path     string `json:"path"`
	Status   int    `json:"status"`
	Mime     string `json:"mime"`
	Size     int    `json:"size"`
	Ms       int64  `json:"ms"`
	Note     string `json:"note,omitempty"`
	Socket   bool   `json:"socket,omitempty"`
	Edited   bool   `json:"edited,omitempty"`
	Resource string `json:"resource"` // page, script, style, image, font, data, other
}

// Summary describes e for the history table.
func (e *Entry) Summary() Summary {
	return Summary{ID: e.ID, Time: e.Time.UnixMilli(), Method: e.Method, Scheme: e.Scheme, Host: e.Host, Path: e.Path,
		Status: e.Status, Mime: e.Mime, Size: e.RespLen, Ms: e.Duration.Milliseconds(), Note: e.Note, Socket: e.Socket,
		Edited: strings.Contains(e.Note, "edited") || strings.Contains(e.Note, "rule"), Resource: resource(e.Mime, e.Path)}
}

// URL is the entry's full address.
func (e *Entry) URL() string { return e.Scheme + "://" + e.Host + e.Path }

func resource(mt, path string) string {
	p := strings.ToLower(path)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	switch {
	case strings.HasPrefix(mt, "image/") || hasExt(p, ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp", ".avif", ".bmp"):
		return "image"
	case strings.Contains(mt, "css") || hasExt(p, ".css"):
		return "style"
	case strings.HasPrefix(mt, "font/") || strings.Contains(mt, "font") || hasExt(p, ".woff", ".woff2", ".ttf", ".otf", ".eot"):
		return "font"
	case strings.Contains(mt, "javascript") || hasExt(p, ".js", ".mjs", ".map"):
		return "script"
	case strings.Contains(mt, "html"):
		return "page"
	case strings.Contains(mt, "json") || strings.Contains(mt, "xml") || strings.Contains(mt, "form"):
		return "data"
	}
	return "other"
}

func hasExt(p string, exts ...string) bool {
	for _, x := range exts {
		if strings.HasSuffix(p, x) {
			return true
		}
	}
	return false
}

// Detail is an entry made readable: heads as text, bodies decoded
// (gzip, deflate) and shown as text when they are text.
type Detail struct {
	Summary
	URL         string `json:"url"`
	Request     string `json:"request"`
	Response    string `json:"response"`
	ReqBody     string `json:"reqBody"`  // the body alone (for pretty printing)
	RespBody    string `json:"respBody"` //
	ReqBinary   bool   `json:"reqBinary"`
	RespBinary  bool   `json:"respBinary"`
	RespType    string `json:"respType"`
	ReqTrimmed  bool   `json:"reqTrimmed"`
	RespTrimmed bool   `json:"respTrimmed"`
}

// Detail describes e for the request and response panes.
func (e *Entry) Detail() Detail {
	d := Detail{Summary: e.Summary(), URL: e.URL(), RespType: e.Mime}
	head, body := split(e.Req)
	d.ReqBody, d.ReqBinary = asText(body, headerOf(head, "Content-Encoding"))
	d.Request = head + d.ReqBody
	d.ReqTrimmed = e.ReqLen > len(body)
	head, body = split(e.Resp)
	d.RespBody, d.RespBinary = asText(body, headerOf(head, "Content-Encoding"))
	d.Response = head + d.RespBody
	d.RespTrimmed = e.RespLen > len(body)
	return d
}

// split cuts a raw message into its head (with the blank line) and body.
func split(raw []byte) (string, []byte) {
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		return string(raw[:i+4]), raw[i+4:]
	}
	return string(raw), nil
}

func headerOf(head, name string) string {
	r := bufio.NewReader(strings.NewReader(head))
	r.ReadString('\n') // the first line
	for {
		line, err := r.ReadString('\n')
		k, v, ok := strings.Cut(strings.TrimRight(line, "\r\n"), ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
		if err != nil || strings.TrimSpace(line) == "" {
			return ""
		}
	}
}

// asText decodes body and returns it as text, or a note when it is binary.
func asText(body []byte, encoding string) (string, bool) {
	if len(body) == 0 {
		return "", false
	}
	if dec, err := decode(body, encoding); err == nil {
		body = dec
	}
	if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return "", true
	}
	return string(body), false
}

func decode(body []byte, encoding string) ([]byte, error) {
	var r io.Reader
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return body, nil
	case "gzip", "x-gzip":
		z, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		r = z
	case "deflate":
		r = flate.NewReader(bytes.NewReader(body))
	default:
		return body, nil
	}
	return io.ReadAll(io.LimitReader(r, 4*MaxBody))
}

func mediaType(h http.Header) string {
	mt, _, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(strings.Split(h.Get("Content-Type"), ";")[0]))
	}
	return mt
}

// History keeps the entries of one session, in memory only.
type History struct {
	mu      sync.Mutex
	next    int64
	list    []*Entry
	bytes   int
	MaxKeep int // entries kept (oldest dropped first)
	MaxSize int // bytes kept
}

// NewHistory keeps up to 5000 entries and 300 MB.
func NewHistory() *History { return &History{MaxKeep: 5000, MaxSize: 300 << 20} }

func (h *History) newID() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	return h.next
}

// add keeps e, dropping the oldest entries past the limits.
func (h *History) add(e *Entry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.list = append(h.list, e)
	h.bytes += len(e.Req) + len(e.Resp)
	for len(h.list) > 1 && (len(h.list) > h.MaxKeep || h.bytes > h.MaxSize) {
		h.bytes -= len(h.list[0].Req) + len(h.list[0].Resp)
		h.list[0] = nil
		h.list = h.list[1:]
	}
}

// Get returns an entry, or nil once it is gone.
func (h *History) Get(id int64) *Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.list) - 1; i >= 0; i-- {
		if h.list[i].ID == id {
			return h.list[i]
		}
	}
	return nil
}

// List returns the summaries, oldest first.
func (h *History) List() []Summary {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Summary, 0, len(h.list))
	for _, e := range h.list {
		out = append(out, e.Summary())
	}
	return out
}

// Clear forgets every entry.
func (h *History) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.list, h.bytes = nil, 0
}
