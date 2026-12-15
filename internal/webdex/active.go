package webdex

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Active checks send a few crafted values per parameter of one request and
// read the answers, looking for a handful of common, high-signal problems:
// an open redirect, a value reflected unescaped (a sign of XSS), and a
// database error brought on by a quote (a sign of SQL injection). They never
// try to exploit anything; they send the least that shows the sign.
//
// Like the Intruder, they only ever send to a host in scope, no faster than
// the rate, and they stop when you ask. Findings go into the same list as the
// passive checks, marked by their own kinds.

// xssProbe is an echo string unlikely to appear by chance, with the three
// characters that must be escaped in HTML. If it comes back whole in an HTML
// body, the value was not escaped.
const xssProbe = "wdx1x<i>'\""

var (
	sqlErrorRe = regexp.MustCompile(`(?i)SQL syntax|mysql_fetch|ORA-\d{5}|PostgreSQL.*ERROR|SQLite3?::|SQLSTATE\[|unclosed quotation mark|Microsoft OLE DB|ODBC SQL Server|Npgsql\.|syntax error at or near|Unclosed quotation`)
	offHostRe  = regexp.MustCompile(`(?i)^(https?:)?//`)
)

var errNoParams = errors.New("the request has no query or form parameters to test")

// Active runs the chosen checks on one request. kinds limits which run (empty
// = all of open-redirect, reflected-xss, sql-error). It calls onFinding for
// each new finding and onProgress after each probe, and returns when done or
// stopped (ctx). Findings are added to chk so they show in the Findings tab.
func (p *Proxy) Active(ctx context.Context, cfg AttackConfig, kinds []string, chk *Checker, onFinding func(Issue), onProgress func(sent, total int)) error {
	scheme, host, err := Target(cfg.Target)
	if err != nil {
		return err
	}
	if !p.InScope(host) {
		return errScopeAttack(host)
	}
	params, err := requestParams(cfg.Raw)
	if err != nil {
		return err
	}
	if len(params) == 0 {
		return errNoParams
	}
	want := func(k string) bool {
		if len(kinds) == 0 {
			return true
		}
		for _, x := range kinds {
			if x == k {
				return true
			}
		}
		return false
	}
	var probes []activeProbe
	for _, pr := range params {
		if want(KindReflectedXSS) {
			probes = append(probes, activeProbe{pr, KindReflectedXSS, xssProbe})
		}
		if want(KindSQLError) {
			probes = append(probes, activeProbe{pr, KindSQLError, pr.value + "'"})
		}
		if want(KindOpenRedirect) && looksRedirect(pr.name) {
			probes = append(probes, activeProbe{pr, KindOpenRedirect, "https://webdex.example.net/"})
		}
	}
	if len(probes) == 0 {
		return errNoParams
	}
	total := len(probes)
	rate := clampRate(cfg.Rate)
	tick := time.NewTicker(time.Second / time.Duration(rate))
	defer tick.Stop()

	host0 := hostname(host)
	for i, pb := range probes {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		raw := setParam(cfg.Raw, pb.pos, pb.value)
		e, err := p.fire(raw, scheme, host, "active")
		if err != nil {
			return err
		}
		e.ID = p.Hist.newID()
		p.add(e)
		if onProgress != nil {
			onProgress(i+1, total)
		}
		if iss, ok := inspect(pb, e, host0); ok {
			iss.Host = hostForURL(scheme, host)
			if stored, isNew := chk.Add(iss, e.ID, e.Path); isNew && onFinding != nil {
				onFinding(stored)
			}
		}
	}
	return nil
}

// ActivePlan reports what Active would do (request count), for confirmation.
func (p *Proxy) ActivePlan(cfg AttackConfig, kinds []string) (AttackPlan, error) {
	_, host, err := Target(cfg.Target)
	if err != nil {
		return AttackPlan{}, err
	}
	if !p.InScope(host) {
		return AttackPlan{}, errScopeAttack(host)
	}
	params, err := requestParams(cfg.Raw)
	if err != nil {
		return AttackPlan{}, err
	}
	want := func(k string) bool {
		if len(kinds) == 0 {
			return true
		}
		for _, x := range kinds {
			if x == k {
				return true
			}
		}
		return false
	}
	n := 0
	for _, pr := range params {
		if want(KindReflectedXSS) {
			n++
		}
		if want(KindSQLError) {
			n++
		}
		if want(KindOpenRedirect) && looksRedirect(pr.name) {
			n++
		}
	}
	if n == 0 {
		return AttackPlan{}, errNoParams
	}
	rate := clampRate(cfg.Rate)
	return AttackPlan{Requests: n, Host: hostForURL("", host), Positions: len(params), Rate: rate, Seconds: (n + rate - 1) / rate}, nil
}

// paramKind says where a parameter sits.
type paramKind int

const (
	inQuery paramKind = iota
	inForm
)

type param struct {
	name  string
	value string // its current (decoded) value
	kind  paramKind
}

type activeProbe struct {
	pos   param
	kind  string
	value string
}

// requestParams lists the query parameters (from the request line) and, for
// a form body, the body parameters.
func requestParams(raw string) ([]param, error) {
	line, head, body := splitRaw(raw)
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return nil, errors.New("the first line is not a request line")
	}
	var out []param
	if q := queryOf(fields[1]); q != "" {
		for _, p := range parsePairs(q) {
			out = append(out, param{name: p[0], value: p[1], kind: inQuery})
		}
	}
	if isForm(head) {
		for _, p := range parsePairs(strings.TrimRight(body, "\r\n")) {
			out = append(out, param{name: p[0], value: p[1], kind: inForm})
		}
	}
	return out, nil
}

// setParam returns raw with the named parameter's value replaced by v,
// encoded for where it sits. Only the first match in that place is changed.
func setParam(raw string, pr param, v string) string {
	line, head, body := splitRaw(raw)
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return raw
	}
	enc := url.QueryEscape(v)
	if pr.kind == inQuery {
		path, q, ok := strings.Cut(fields[1], "?")
		if !ok {
			return raw
		}
		fields[1] = path + "?" + replacePair(q, pr.name, enc)
		return joinRaw(strings.Join(fields, " "), head, body)
	}
	return joinRaw(line, head, replacePair(strings.TrimRight(body, "\r\n"), pr.name, enc))
}

// splitRaw cuts raw into its first line, the rest of the head, and the body.
func splitRaw(raw string) (line, head, body string) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	headPart, body, _ := strings.Cut(text, "\n\n")
	line, rest, _ := strings.Cut(headPart, "\n")
	return line, rest, body
}

func joinRaw(line, head, body string) string {
	s := line
	if head != "" {
		s += "\n" + head
	}
	return s + "\n\n" + body
}

func queryOf(target string) string {
	_, q, _ := strings.Cut(target, "?")
	return q
}

func isForm(head string) bool {
	return strings.Contains(strings.ToLower(headerOf("x\n"+head+"\n\n", "Content-Type")), "application/x-www-form-urlencoded")
}

// parsePairs splits a&b=c into name/value pairs, values URL-decoded.
func parsePairs(s string) [][2]string {
	var out [][2]string
	for _, part := range strings.Split(s, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		dv, err := url.QueryUnescape(v)
		if err != nil {
			dv = v
		}
		out = append(out, [2]string{k, dv})
	}
	return out
}

// replacePair replaces the first value of name in a &-joined string.
func replacePair(s, name, enc string) string {
	parts := strings.Split(s, "&")
	for i, part := range parts {
		k, _, _ := strings.Cut(part, "=")
		if k == name {
			parts[i] = name + "=" + enc
			break
		}
	}
	return strings.Join(parts, "&")
}

// inspect decides whether a probe's response shows the problem.
func inspect(pb activeProbe, e *Entry, host string) (Issue, bool) {
	head, body := split(e.Resp)
	switch pb.kind {
	case KindReflectedXSS:
		text, bin := asText(body, headerOf(head, "Content-Encoding"))
		if !bin && strings.Contains(strings.ToLower(mediaTypeOf(head)), "html") && strings.Contains(text, xssProbe) {
			return Issue{Kind: KindReflectedXSS, Level: LevelMedium, Detail: pb.pos.name}, true
		}
	case KindSQLError:
		text, bin := asText(body, headerOf(head, "Content-Encoding"))
		if !bin && sqlErrorRe.MatchString(text) {
			return Issue{Kind: KindSQLError, Level: LevelMedium, Detail: pb.pos.name}, true
		}
	case KindOpenRedirect:
		if e.Status >= 300 && e.Status < 400 {
			loc := headerOf(head, "Location")
			if offHostRe.MatchString(loc) && !sameHost(loc, host) {
				return Issue{Kind: KindOpenRedirect, Level: LevelMedium, Detail: pb.pos.name}, true
			}
		}
	}
	return Issue{}, false
}

// mediaTypeOf reads the Content-Type value of a raw head (first line + headers).
func mediaTypeOf(head string) string {
	ct := headerOf(head, "Content-Type")
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.TrimSpace(ct)
}

func looksRedirect(name string) bool {
	switch strings.ToLower(name) {
	case "redirect", "redirect_uri", "redirecturl", "url", "next", "return", "returnurl", "returnto", "goto", "dest", "destination", "continue":
		return true
	}
	return false
}

func sameHost(loc, host string) bool {
	u, err := url.Parse(loc)
	if err != nil {
		return true // cannot tell: do not report
	}
	return u.Host == "" || strings.EqualFold(hostname(u.Host), host)
}
