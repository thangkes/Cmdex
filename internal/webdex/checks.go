package webdex

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Passive checks read what was recorded and send nothing. Each finding is
// kept once per host (and cookie, parameter or header), with how many
// requests showed it and the first one that did.

// Issue levels.
const (
	LevelInfo   = "info"
	LevelLow    = "low"
	LevelMedium = "medium"
)

// Issue kinds (the page has a title and an explanation for each).
const (
	KindCookie       = "cookie"        // Set-Cookie without Secure / HttpOnly / SameSite
	KindNoHSTS       = "no-hsts"       // https page without Strict-Transport-Security
	KindNoCSP        = "no-csp"        // page without Content-Security-Policy
	KindNoFrame      = "no-frame"      // page that any site may frame
	KindCORS         = "cors"          // CORS that lets other sites read with credentials
	KindVersion      = "version"       // Server, X-Powered-By… with a version
	KindTokenURL     = "token-url"     // a credential in the address
	KindPasswordHTTP = "password-http" // a password sent without TLS
	KindJWTNone      = "jwt-none"      // a JWT signed with "none"
	KindIDOR         = "idor"          // an authenticated request names a resource by a direct numeric id

	// Active-check kinds (findings from the active tests, not passive traffic).
	KindOpenRedirect = "open-redirect" // a parameter sends a redirect off-site
	KindReflectedXSS = "reflected-xss" // a parameter is reflected unescaped in HTML
	KindSQLError     = "sql-error"     // a crafted value makes a database error appear
)

// Issue is one finding.
type Issue struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	Level  string `json:"level"`
	Host   string `json:"host"`
	Path   string `json:"path"`   // of the first request that showed it
	Entry  int64  `json:"entry"`  // that request
	Detail string `json:"detail"` // which cookie, header, parameter… (never a secret's value)
	Count  int    `json:"count"`
}

// Checker keeps the findings of one session, in memory only.
type Checker struct {
	mu    sync.Mutex
	byKey map[string]*Issue
	list  []*Issue
}

// NewChecker returns an empty checker.
func NewChecker() *Checker { return &Checker{byKey: map[string]*Issue{}} }

// MaxIssues is the most findings kept.
const MaxIssues = 2000

// Check reads e and returns the findings it adds (not those seen before).
func (c *Checker) Check(e *Entry) []Issue {
	var added []Issue
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range findings(e) {
		key := f.Kind + "\x00" + f.Host + "\x00" + f.Detail
		if old := c.byKey[key]; old != nil {
			old.Count++
			continue
		}
		if len(c.list) >= MaxIssues {
			continue
		}
		f.ID, f.Count, f.Entry, f.Path = len(c.list)+1, 1, e.ID, e.Path
		n := f
		c.byKey[key] = &n
		c.list = append(c.list, &n)
		added = append(added, n)
	}
	return added
}

// List returns the findings, most serious first.
func (c *Checker) List() []Issue {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Issue, 0, len(c.list))
	for _, f := range c.list {
		out = append(out, *f)
	}
	rank := map[string]int{LevelMedium: 0, LevelLow: 1, LevelInfo: 2}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Level] < rank[out[j].Level] })
	return out
}

// Add records a finding from an active test (not from passive traffic), the
// same way Check does: once per host+detail, with the entry that showed it.
// It returns the finding as stored, and whether it was new.
func (c *Checker) Add(f Issue, entry int64, path string) (Issue, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := f.Kind + "\x00" + f.Host + "\x00" + f.Detail
	if old := c.byKey[key]; old != nil {
		old.Count++
		return *old, false
	}
	if len(c.list) >= MaxIssues {
		return Issue{}, false
	}
	f.ID, f.Count, f.Entry, f.Path = len(c.list)+1, 1, entry, path
	n := f
	c.byKey[key] = &n
	c.list = append(c.list, &n)
	return n, true
}

// Clear forgets every finding.
func (c *Checker) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byKey, c.list = map[string]*Issue{}, nil
}

var (
	secretParam = regexp.MustCompile(`(?i)^(access_?token|id_?token|refresh_?token|token|auth|api_?key|apikey|key|secret|client_?secret|password|passwd|pwd|pass|session|sessionid|sid|jsessionid|phpsessid|jwt|signature|sig)$`)
	jwtLike     = regexp.MustCompile(`^eyJ[A-Za-z0-9_-]{5,}\.eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*$`)
	hasDigit    = regexp.MustCompile(`\d`)
	passwordIn  = regexp.MustCompile(`(?i)(^|&|")(password|passwd|pwd|pass)("\s*:|=)`)

	// a direct numeric id in a path segment, e.g. /users/12, /invoice/4821.
	// Four or more digits, or a short segment that is only digits; this keeps
	// out version numbers (v1, /2024/) and random-looking long hex ids.
	idPathSeg = regexp.MustCompile(`/(\d{4,}|\d{1,3})(?:/|$)`)
	// an id-like query parameter: a name ending in id (id, userId, order_id…)
	// or exactly "id", whose value is only digits.
	idParamName = regexp.MustCompile(`(?i)(^|_)(id)$`)
)

func findings(e *Entry) []Issue {
	var out []Issue
	add := func(kind, level, detail string) {
		out = append(out, Issue{Kind: kind, Level: level, Host: e.Host, Detail: detail})
	}
	reqHead, reqBody := split(e.Req)
	reqH := headersOf(reqHead)

	// the request: credentials in the address, passwords without TLS, JWT "none"
	if u, err := url.Parse(e.Path); err == nil {
		names := map[string]bool{}
		for k, vs := range u.Query() {
			for _, v := range vs {
				if v != "" && (secretParam.MatchString(k) || jwtLike.MatchString(v)) && !names[k] {
					names[k] = true
					add(KindTokenURL, LevelMedium, k)
				}
			}
		}
	}
	if e.Scheme == "http" && len(reqBody) > 0 && passwordIn.Match(reqBody) {
		add(KindPasswordHTTP, LevelMedium, "")
	}
	if a := reqH.Get("Authorization"); a != "" {
		if tok, ok := strings.CutPrefix(a, "Bearer "); ok && jwtAlgNone(strings.TrimSpace(tok)) {
			add(KindJWTNone, LevelMedium, "Authorization")
		}
	}

	// IDOR: an authenticated GET that names a resource by a direct numeric id.
	// This is a passive hint — nothing is sent. The detail is the endpoint with
	// the id blanked, so each endpoint is flagged once however many ids it saw.
	if method := methodOf(reqHead); method == "GET" || method == "" {
		authed := reqH.Get("Cookie") != "" || reqH.Get("Authorization") != ""
		if authed {
			if spot := idorSpot(e.Path); spot != "" {
				add(KindIDOR, LevelLow, spot)
			}
		}
	}

	if e.Status == 0 {
		return out
	}
	respHead, _ := split(e.Resp)
	h := headersOf(respHead)

	for _, line := range h.Values("Set-Cookie") {
		if f := cookieFlags(line, e.Scheme == "https"); f != "" {
			add(KindCookie, cookieLevel(f), f)
		}
	}
	for _, name := range []string{"Server", "X-Powered-By", "X-AspNet-Version", "X-AspNetMvc-Version", "X-Generator"} {
		if v := h.Get(name); v != "" && hasDigit.MatchString(v) {
			add(KindVersion, LevelInfo, name+": "+clip(v, 80))
		}
	}
	if acao := strings.TrimSpace(h.Get("Access-Control-Allow-Origin")); acao != "" {
		creds := strings.EqualFold(strings.TrimSpace(h.Get("Access-Control-Allow-Credentials")), "true")
		origin := reqH.Get("Origin")
		switch {
		case acao == "null":
			add(KindCORS, LevelMedium, "Access-Control-Allow-Origin: null")
		case creds && acao == "*":
			add(KindCORS, LevelLow, "Access-Control-Allow-Origin: * + credentials")
		case creds && origin != "" && acao == origin && !sameSite(origin, e.Host):
			add(KindCORS, LevelMedium, "reflects Origin + credentials")
		}
	}
	if e.Status >= 200 && e.Status < 300 && strings.Contains(e.Mime, "html") {
		csp := h.Get("Content-Security-Policy")
		if e.Scheme == "https" && h.Get("Strict-Transport-Security") == "" {
			add(KindNoHSTS, LevelLow, "")
		}
		if csp == "" {
			add(KindNoCSP, LevelInfo, "")
		}
		if h.Get("X-Frame-Options") == "" && !strings.Contains(strings.ToLower(csp), "frame-ancestors") {
			add(KindNoFrame, LevelLow, "")
		}
	}
	return out
}

// headersOf reads the header lines of a message head.
func headersOf(head string) http.Header {
	h := http.Header{}
	r := bufio.NewReader(strings.NewReader(head))
	r.ReadString('\n') // the first line
	for {
		line, err := r.ReadString('\n')
		if k, v, ok := strings.Cut(strings.TrimRight(line, "\r\n"), ":"); ok {
			h.Add(strings.TrimSpace(k), strings.TrimSpace(v))
		}
		if err != nil || strings.TrimSpace(line) == "" {
			return h
		}
	}
}

// methodOf returns the request method from the first line ("" if unknown).
func methodOf(head string) string {
	line, _, _ := strings.Cut(head, "\n")
	m, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	return strings.ToUpper(m)
}

// idorSpot reports whether a path names a resource by a direct numeric id,
// and if so returns the endpoint with the id blanked (so each endpoint is
// flagged once). It returns "" when there is no such id. Nothing is sent.
func idorSpot(rawPath string) string {
	u, err := url.Parse(rawPath)
	if err != nil {
		return ""
	}
	path := u.Path
	// a numeric id in a path segment
	if loc := idPathSeg.FindStringSubmatchIndex(path); loc != nil {
		spot := path[:loc[2]] + "{id}" + path[loc[3]:]
		return clip(spot, 120)
	}
	// an id-like query parameter with a digits-only value
	for k, vs := range u.Query() {
		if !idParamName.MatchString(k) {
			continue
		}
		for _, v := range vs {
			if v != "" && !hasNonDigit(v) {
				return clip(path+"?"+k+"={id}", 120)
			}
		}
	}
	return ""
}

func hasNonDigit(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return true
		}
	}
	return false
}

// cookieFlags names a cookie and the protections it lacks ("" if none).
func cookieFlags(line string, https bool) string {
	parts := strings.Split(line, ";")
	name, _, _ := strings.Cut(strings.TrimSpace(parts[0]), "=")
	var secure, httpOnly, sameSite bool
	for _, p := range parts[1:] {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		switch strings.ToLower(k) {
		case "secure":
			secure = true
		case "httponly":
			httpOnly = true
		case "samesite":
			sameSite = !strings.EqualFold(strings.TrimSpace(v), "none")
		case "max-age":
			if strings.TrimSpace(v) == "0" {
				return "" // deleting the cookie
			}
		}
	}
	var miss []string
	if https && !secure {
		miss = append(miss, "Secure")
	}
	if !httpOnly {
		miss = append(miss, "HttpOnly")
	}
	if !sameSite {
		miss = append(miss, "SameSite")
	}
	if len(miss) == 0 || name == "" {
		return ""
	}
	return clip(name, 60) + ": " + strings.Join(miss, ", ")
}

func cookieLevel(f string) string {
	if strings.Contains(f, "Secure") || strings.Contains(f, "HttpOnly") {
		return LevelLow
	}
	return LevelInfo
}

// sameSite reports whether origin is the request's own host.
func sameSite(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, host)
}

// jwtAlgNone reports whether tok is a JWT whose header says alg "none".
func jwtAlgNone(tok string) bool {
	head, _, ok := strings.Cut(tok, ".")
	if !ok {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(head, "="))
	if err != nil {
		return false
	}
	var h struct {
		Alg string `json:"alg"`
	}
	return json.Unmarshal(b, &h) == nil && strings.EqualFold(h.Alg, "none")
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return fmt.Sprintf("%s…", s[:n])
}
