package webdex

import (
	"regexp"
	"strings"
	"sync"
)

// A session rule keeps a run going when its token expires. You give a login
// request (sent as written), a pattern that pulls the fresh token from its
// response, and the header to put the token in. During a run, when a response
// says the token expired (a status in On, 401 by default), Webdex sends the
// login request once, reads the new token, updates the header on the requests
// that follow, and retries the one that failed. It is off unless you set it.
//
// Nothing here is automatic across the whole session: it only acts inside an
// Intruder or active run, and only when that run's requests carry the header.

// SessionRule is the configuration (declared, no scripts).
type SessionRule struct {
	On      bool   `json:"on"`
	Login   string `json:"login"`   // the raw login/refresh request
	Target  string `json:"target"`  // where to send it (http(s)://host)
	Pattern string `json:"pattern"` // RE2 with group 1 = the token, matched on the login response
	Header  string `json:"header"`  // the header to set on later requests, e.g. "Authorization"
	Prefix  string `json:"prefix"`  // put before the token, e.g. "Bearer "
}

// session holds the compiled rule and the current token.
type session struct {
	mu    sync.Mutex
	rule  SessionRule
	re    *regexp.Regexp
	token string
}

// setRule validates and stores a session rule.
func (s *session) setRule(r SessionRule) error {
	r.Header = strings.TrimSpace(r.Header)
	var re *regexp.Regexp
	if r.On {
		if strings.TrimSpace(r.Login) == "" || r.Target == "" {
			return errSession("give the login request and its target")
		}
		if r.Header == "" {
			return errSession("name the header to update (e.g. Authorization)")
		}
		var err error
		re, err = regexp.Compile(r.Pattern)
		if err != nil {
			return errSession("the token pattern is not valid: " + err.Error())
		}
		if re.NumSubexp() < 1 {
			return errSession("the token pattern needs a group (…) around the token")
		}
	}
	s.mu.Lock()
	s.rule, s.re, s.token = r, re, ""
	s.mu.Unlock()
	return nil
}

func (s *session) get() (SessionRule, *regexp.Regexp, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rule, s.re, s.token
}

// expired reports whether a response status means the token should be renewed.
func (r SessionRule) expired(status int) bool {
	if status == 401 {
		return true
	}
	for _, s := range r.statuses() {
		if s == status {
			return true
		}
	}
	return false
}

func (r SessionRule) statuses() []int { return nil } // only 401 for now; room to grow

// applyToken sets the configured header on a raw request to the current token.
func applyHeader(raw, header, value string) string {
	line, head, body := splitRaw(raw)
	var kept []string
	for _, l := range strings.Split(head, "\n") {
		if l == "" {
			continue
		}
		if k, _, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), header) {
			continue // drop the old one
		}
		kept = append(kept, l)
	}
	kept = append(kept, header+": "+value)
	return joinRaw(line, strings.Join(kept, "\n"), body)
}

// refresh runs the login request once and stores the token it yields. It
// returns the token, or "" and an error. The caller holds no lock.
func (p *Proxy) refresh() (string, error) {
	rule, re, _ := p.sess.get()
	scheme, host, err := Target(rule.Target)
	if err != nil {
		return "", err
	}
	if !p.InScope(host) {
		return "", errScopeAttack(host)
	}
	e, err := p.fire(rule.Login, scheme, host, "refresh")
	if err != nil {
		return "", err
	}
	e.ID = p.Hist.newID()
	p.add(e)
	head, body := split(e.Resp)
	text, _ := asText(body, headerOf(head, "Content-Encoding"))
	m := re.FindStringSubmatch(head + text)
	if len(m) < 2 || m[1] == "" {
		return "", errSession("the login response did not contain a token")
	}
	p.sess.mu.Lock()
	p.sess.token = m[1]
	p.sess.mu.Unlock()
	return m[1], nil
}

// withSession applies the current token to raw (if a rule is on and set) and,
// after send returns, renews the token and asks the caller to retry once if
// the response looks expired. retried guards against a second renewal.
func (p *Proxy) sessionHeader(raw string) string {
	rule, _, token := p.sess.get()
	if !rule.On || token == "" {
		return raw
	}
	return applyHeader(raw, rule.Header, rule.Prefix+token)
}

// fireSession sends raw with the current token applied; if the answer looks
// expired and a rule is on, it renews the token once and retries. It returns
// the recorded entry (not yet given an ID or added — the caller does that, as
// fire does), and whether the token was renewed on this call.
func (p *Proxy) fireSession(raw, scheme, host, note string) (*Entry, bool, error) {
	rule, _, _ := p.sess.get()
	e, err := p.fire(p.sessionHeader(raw), scheme, host, note)
	if err != nil || !rule.On {
		return e, false, err
	}
	if !rule.expired(e.Status) {
		return e, false, nil
	}
	// the token looks expired: record this attempt, renew, retry once
	e.ID = p.Hist.newID()
	e.Note = note + " · token expired, refreshing"
	p.add(e)
	if _, rerr := p.refresh(); rerr != nil {
		e2, _ := p.fire(raw, scheme, host, note+" · refresh failed: "+rerr.Error())
		return e2, true, nil
	}
	e2, err := p.fire(p.sessionHeader(raw), scheme, host, note+" · after refresh")
	return e2, true, err
}

type simpleErr struct{ s string }

func (e *simpleErr) Error() string { return e.s }

func errSession(s string) error { return &simpleErr{s} }
