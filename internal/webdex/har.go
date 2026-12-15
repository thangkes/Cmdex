package webdex

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// HAR 1.2 (http://www.softwareishard.com/blog/har-12-spec/), the format
// browsers' developer tools and other proxies read.

type harLog struct {
	Log struct {
		Version string     `json:"version"`
		Creator harCreator `json:"creator"`
		Entries []harEntry `json:"entries"`
	} `json:"log"`
}

type harCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type harEntry struct {
	Started  string      `json:"startedDateTime"`
	Time     float64     `json:"time"`
	Request  harRequest  `json:"request"`
	Response harResponse `json:"response"`
	Cache    struct{}    `json:"cache"`
	Timings  harTimings  `json:"timings"`
	Comment  string      `json:"comment,omitempty"`
}

type harNV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type harRequest struct {
	Method      string   `json:"method"`
	URL         string   `json:"url"`
	HTTPVersion string   `json:"httpVersion"`
	Cookies     []harNV  `json:"cookies"`
	Headers     []harNV  `json:"headers"`
	Query       []harNV  `json:"queryString"`
	PostData    *harPost `json:"postData,omitempty"`
	HeadersSize int      `json:"headersSize"`
	BodySize    int      `json:"bodySize"`
}

type harPost struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
	Encoding string `json:"encoding,omitempty"`
}

type harResponse struct {
	Status      int        `json:"status"`
	StatusText  string     `json:"statusText"`
	HTTPVersion string     `json:"httpVersion"`
	Cookies     []harNV    `json:"cookies"`
	Headers     []harNV    `json:"headers"`
	Content     harContent `json:"content"`
	RedirectURL string     `json:"redirectURL"`
	HeadersSize int        `json:"headersSize"`
	BodySize    int        `json:"bodySize"`
}

type harContent struct {
	Size     int    `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text,omitempty"`
	Encoding string `json:"encoding,omitempty"`
	Comment  string `json:"comment,omitempty"`
}

type harTimings struct {
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
}

// Hidden replaces credentials in a HAR written with them hidden.
const Hidden = "••••••"

// BuildHAR writes entries as a HAR file. With hide, cookies, credentials
// and tokens (headers, and parameters named like secrets) are replaced by
// Hidden; bodies are kept as they are.
func BuildHAR(entries []*Entry, version string, hide bool) ([]byte, error) {
	var l harLog
	l.Log.Version = "1.2"
	l.Log.Creator = harCreator{Name: "Cmdex Webdex", Version: version}
	l.Log.Entries = []harEntry{}
	for _, e := range entries {
		l.Log.Entries = append(l.Log.Entries, harOf(e, hide))
	}
	return json.MarshalIndent(l, "", "  ")
}

func harOf(e *Entry, hide bool) harEntry {
	ms := float64(e.Duration.Microseconds()) / 1000
	he := harEntry{Started: e.Time.UTC().Format(time.RFC3339Nano), Time: ms, Timings: harTimings{Wait: ms}, Comment: e.Note}

	head, body := split(e.Req)
	first, _, _ := strings.Cut(head, "\r\n")
	proto := "HTTP/1.1"
	if f := strings.Fields(first); len(f) == 3 {
		proto = f[2]
	}
	h := headersOf(head)
	rq := harRequest{Method: e.Method, URL: e.URL(), HTTPVersion: proto, HeadersSize: len(head), BodySize: e.ReqLen,
		Cookies: []harNV{}, Headers: headerList(h, hide), Query: []harNV{}}
	if u, err := url.Parse(e.Path); err == nil {
		if hide {
			rq.URL = e.Scheme + "://" + e.Host + hideQuery(u)
		}
		for k, vs := range u.Query() {
			for _, v := range vs {
				rq.Query = append(rq.Query, harNV{k, hideIf(hide && secretParam.MatchString(k), v)})
			}
		}
	}
	for _, c := range (&http.Request{Header: h}).Cookies() {
		rq.Cookies = append(rq.Cookies, harNV{c.Name, hideIf(hide, c.Value)})
	}
	if len(body) > 0 {
		text, enc := harBody(body, h.Get("Content-Encoding"))
		rq.PostData = &harPost{MimeType: h.Get("Content-Type"), Text: text, Encoding: enc}
	}
	he.Request = rq

	rs := harResponse{Cookies: []harNV{}, Headers: []harNV{}, Content: harContent{MimeType: e.Mime}}
	if e.Status != 0 {
		head, body = split(e.Resp)
		first, _, _ = strings.Cut(head, "\r\n")
		f := strings.SplitN(first, " ", 3)
		rs.HTTPVersion, rs.Status = f[0], e.Status
		if len(f) == 3 {
			rs.StatusText = f[2]
		}
		rh := headersOf(head)
		rs.Headers, rs.HeadersSize, rs.BodySize = headerList(rh, hide), len(head), e.RespLen
		rs.RedirectURL = rh.Get("Location")
		for _, c := range (&http.Response{Header: rh}).Cookies() {
			rs.Cookies = append(rs.Cookies, harNV{c.Name, hideIf(hide, c.Value)})
		}
		rs.Content.Text, rs.Content.Encoding = harBody(body, rh.Get("Content-Encoding"))
		rs.Content.Size = len(body)
		if dec, err := decode(body, rh.Get("Content-Encoding")); err == nil {
			rs.Content.Size = len(dec)
		}
		if e.RespLen > len(body) {
			rs.Content.Comment = "body cut at " + strconv.Itoa(MaxBody) + " bytes"
		}
	}
	he.Response = rs
	return he
}

// headerList lists the headers by name, hiding credentials.
func headerList(h http.Header, hide bool) []harNV {
	out := []harNV{}
	names := make([]string, 0, len(h))
	for k := range h {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		for _, v := range h[k] {
			out = append(out, harNV{k, hideIf(hide && (secretHeaders[http.CanonicalHeaderKey(k)] || strings.EqualFold(k, "Set-Cookie")), v)})
		}
	}
	return out
}

// harBody gives a body as text, or Base64 when it is not text.
func harBody(body []byte, encoding string) (string, string) {
	if len(body) == 0 {
		return "", ""
	}
	if dec, err := decode(body, encoding); err == nil {
		body = dec
	}
	if utf8.Valid(body) {
		return string(body), ""
	}
	return base64.StdEncoding.EncodeToString(body), "base64"
}

func hideIf(hide bool, v string) string {
	if hide && v != "" {
		return Hidden
	}
	return v
}

// hideQuery writes path?query with the values of secret-named parameters hidden.
func hideQuery(u *url.URL) string {
	if u.RawQuery == "" {
		return u.RequestURI()
	}
	parts := strings.Split(u.RawQuery, "&")
	for i, p := range parts {
		k, _, ok := strings.Cut(p, "=")
		if name, err := url.QueryUnescape(k); ok && err == nil && secretParam.MatchString(name) {
			parts[i] = k + "=" + Hidden
		}
	}
	return u.EscapedPath() + "?" + strings.Join(parts, "&")
}
