package webdex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// WindowClass is the class of Webdex's window, so the browser can find it.
const WindowClass = "CmdexWebdex"

// Service is what Webdex's page calls (bound in the Webdex window only).
// Everything it keeps is in memory and ends with the window.
type Service struct {
	emit    func(name string, data ...any)
	dialogs Dialogs
	version string
	opening string // the project file waiting for its password

	mu      sync.Mutex
	checker *Checker
	ca      *Authority
	hist    *History
	proxy   *Proxy
	browser *Browser
	err     error

	pending []Summary
	flush   *time.Timer
}

// Dialogs are the window's file dialogs. kind is "har" or "project"; each
// returns "" when the user cancels.
type Dialogs struct {
	Save func(name, kind string) (string, error)
	Open func(kind string) (string, error)
}

// NewService makes Webdex's service: emit sends events to its page,
// dialogs choose files, version is written in saved files.
func NewService(emit func(name string, data ...any), dialogs Dialogs, version string) *Service {
	return &Service{emit: emit, dialogs: dialogs, version: version, checker: NewChecker()}
}

// StartInfo tells the page what started.
type StartInfo struct {
	Proxy   string `json:"proxy"`
	Browser bool   `json:"browser"`
	Error   string `json:"error,omitempty"`
}

// Start starts the proxy and the browser (once).
func (s *Service) Start() (StartInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proxy == nil {
		ca, err := NewAuthority()
		if err != nil {
			return StartInfo{}, err
		}
		s.ca, s.hist = ca, NewHistory()
		p := NewProxy(ca, s.hist)
		p.OnEntry = s.queueEntry
		p.OnRecord = func(e *Entry) {
			if found := s.checker.Check(e); len(found) > 0 {
				s.emit("wd:issues", found)
			}
		}
		p.OnHeld = func(h Held) { s.emit("wd:held", h) }
		p.OnCert = func(c CertProblem) { s.emit("wd:cert", c) }
		p.OnFrames = func(id int64, n int) { s.emit("wd:frames", id, n) }
		if _, err := p.Start(); err != nil {
			return StartInfo{}, err
		}
		s.proxy = p
		CleanProfiles()
		b, err := OpenBrowser(FindWindow(WindowClass), p.Addr(), ca.Pin(),
			func(u string) { s.emit("wd:url", u, s.proxy.InScope(hostOf(u))) },
			func(on bool) { s.emit("wd:detach", on) })
		s.browser, s.err = b, err
	}
	info := StartInfo{Proxy: s.proxy.Addr(), Browser: s.browser != nil}
	if s.err != nil {
		info.Error = s.err.Error()
	}
	return info, nil
}

// queueEntry sends new rows to the page in batches (pages make many).
func (s *Service) queueEntry(e Summary) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = append(s.pending, e)
	if s.flush == nil {
		s.flush = time.AfterFunc(150*time.Millisecond, func() {
			s.mu.Lock()
			list := s.pending
			s.pending, s.flush = nil, nil
			s.mu.Unlock()
			s.emit("wd:entries", list)
		})
	}
}

// Shutdown closes the browser (deleting its profile) and the proxy.
func (s *Service) Shutdown() {
	s.mu.Lock()
	b, p := s.browser, s.proxy
	s.browser = nil
	s.mu.Unlock()
	if b != nil {
		b.Close()
	}
	if p != nil {
		p.Close()
	}
	if s.hist != nil {
		s.hist.Clear()
	}
}

func (s *Service) withBrowser(f func(b *Browser)) {
	s.mu.Lock()
	b := s.browser
	s.mu.Unlock()
	if b != nil {
		f(b)
	}
}

func (s *Service) ready() (*Proxy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proxy == nil {
		return nil, errors.New("Webdex has not started")
	}
	return s.proxy, nil
}

// ---- the browser ------------------------------------------------------------

// Navigate opens an address typed in the address bar (https:// when no
// scheme is given). It returns the address opened.
func (s *Service) Navigate(addr string) (string, error) {
	u, err := NormalizeURL(addr)
	if err != nil {
		return "", err
	}
	s.withBrowser(func(b *Browser) { b.Navigate(u) })
	return u, nil
}

// NormalizeURL checks an address: http or https only.
func NormalizeURL(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", errors.New("type an address")
	}
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return "", errors.New("that is not a web address")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("only http:// and https:// addresses open here")
	}
	return u.String(), nil
}

func (s *Service) Back()         { s.withBrowser(func(b *Browser) { b.Back() }) }
func (s *Service) Forward()      { s.withBrowser(func(b *Browser) { b.Forward() }) }
func (s *Service) Reload()       { s.withBrowser(func(b *Browser) { b.Reload() }) }
func (s *Service) ClearSession() { s.withBrowser(func(b *Browser) { b.ClearSession() }) }
func (s *Service) Detach(on bool) {
	s.withBrowser(func(b *Browser) { b.Detach(on) })
}

// Place puts the browser where the page shows its place (pixels).
func (s *Service) Place(x, y, w, h int) {
	s.withBrowser(func(b *Browser) { b.Place(x, y, w, h) })
}

// ---- history, scope, intercept --------------------------------------------

// History lists the recorded requests.
func (s *Service) History() []Summary {
	if p, err := s.ready(); err == nil {
		return p.Hist.List()
	}
	return []Summary{}
}

// Detail shows one request and its response.
func (s *Service) Detail(id int64) (Detail, error) {
	p, err := s.ready()
	if err != nil {
		return Detail{}, err
	}
	e := p.Hist.Get(id)
	if e == nil {
		return Detail{}, errors.New("that request is no longer in the history")
	}
	return e.Detail(), nil
}

// ClearHistory forgets every recorded request, and the findings in them.
func (s *Service) ClearHistory() {
	if p, err := s.ready(); err == nil {
		p.Hist.Clear()
	}
	s.checker.Clear()
}

// ---- analysis: findings, comparer, decoder, HAR ----------------------------

// Issues lists the passive checks' findings, most serious first.
func (s *Service) Issues() []Issue { return s.checker.List() }

// CompareEntries lines up two recorded requests (side "req") or responses
// (side "resp").
func (s *Service) CompareEntries(a, b int64, side string) (Diff, error) {
	p, err := s.ready()
	if err != nil {
		return Diff{}, err
	}
	ea, eb := p.Hist.Get(a), p.Hist.Get(b)
	if ea == nil || eb == nil {
		return Diff{}, errors.New("that request is no longer in the history")
	}
	da, db := ea.Detail(), eb.Detail()
	if side == "resp" {
		return Compare(da.Response, db.Response)
	}
	return Compare(da.Request, db.Request)
}

// CompareText lines up two texts.
func (s *Service) CompareText(a, b string) (Diff, error) { return Compare(a, b) }

// Decode runs one decoder operation.
func (s *Service) Decode(op, text string) (Decoded, error) { return Transform(op, text) }

// ExportHAR saves requests (all of them when ids is empty) as a HAR file,
// with credentials hidden when hide is set. It returns where it was saved
// ("" if the user cancelled).
func (s *Service) ExportHAR(ids []int64, hide bool) (string, error) {
	p, err := s.ready()
	if err != nil {
		return "", err
	}
	if s.dialogs.Save == nil {
		return "", errors.New("saving is not available")
	}
	var list []*Entry
	if len(ids) == 0 {
		for _, sm := range p.Hist.List() {
			if e := p.Hist.Get(sm.ID); e != nil {
				list = append(list, e)
			}
		}
	}
	for _, id := range ids {
		if e := p.Hist.Get(id); e != nil {
			list = append(list, e)
		}
	}
	if len(list) == 0 {
		return "", errors.New("no requests to save")
	}
	data, err := BuildHAR(list, s.version, hide)
	if err != nil {
		return "", err
	}
	path, err := s.dialogs.Save("webdex-"+time.Now().Format("20060102-1504")+".har", "har")
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// Scope lists the hosts recorded (empty: all).
func (s *Service) Scope() []string {
	if p, err := s.ready(); err == nil {
		return p.Scope()
	}
	return []string{}
}

// SetScope sets the hosts recorded.
func (s *Service) SetScope(hosts []string) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if strings.ContainsAny(h, " /:@?#") || len(h) > 253 {
			return fmt.Errorf("%q is not a host name (write example.com or *.example.com)", h)
		}
	}
	p.SetScope(hosts)
	return nil
}

// InScope reports whether the address's host is recorded.
func (s *Service) InScope(addr string) bool {
	p, err := s.ready()
	return err == nil && p.InScope(hostOf(addr))
}

func hostOf(addr string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return ""
	}
	return u.Host
}

// SetIntercept turns holding requests on or off.
func (s *Service) SetIntercept(on bool) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	p.SetIntercept(on)
	return nil
}

// Held lists the requests being held.
func (s *Service) Held() []Held {
	if p, err := s.ready(); err == nil {
		return p.HeldList()
	}
	return []Held{}
}

// Release lets a held request go (raw: as edited), or drops it.
func (s *Service) Release(id int64, raw string, drop bool) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	return p.Release(id, raw, drop)
}

// ---- WebSocket, certificates, rules -----------------------------------------

// FrameList is a WebSocket's recorded messages.
type FrameList struct {
	Frames []Frame `json:"frames"`
	Count  int     `json:"count"` // how many went by (more than kept past the limits)
}

// Frames lists the messages of a recorded WebSocket.
func (s *Service) Frames(id int64) (FrameList, error) {
	p, err := s.ready()
	if err != nil {
		return FrameList{}, err
	}
	e := p.Hist.Get(id)
	if e == nil {
		return FrameList{}, errors.New("that request is no longer in the history")
	}
	f, n := e.Frames()
	return FrameList{Frames: f, Count: n}, nil
}

// Trusted lists the device certificates trusted (host:port → fingerprint).
func (s *Service) Trusted() map[string]string {
	if p, err := s.ready(); err == nil {
		return p.Trusted()
	}
	return map[string]string{}
}

// TrustCert trusts one device certificate (the fingerprint Webdex showed).
func (s *Service) TrustCert(host, fingerprint string) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	return p.TrustCert(host, fingerprint)
}

// Untrust forgets a trusted device certificate.
func (s *Service) Untrust(host string) {
	if p, err := s.ready(); err == nil {
		p.Untrust(host)
	}
}

// Rules lists the match-and-replace rules.
func (s *Service) Rules() []Rule {
	if p, err := s.ready(); err == nil {
		return p.Rules()
	}
	return []Rule{}
}

// SetRules replaces the match-and-replace rules (checked first).
func (s *Service) SetRules(rules []Rule) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	return p.SetRules(rules)
}

// ---- projects ---------------------------------------------------------------

// SaveProject saves the session to a file the user chooses, sealed when
// password is set; ui is the page's own state (JSON). It returns the file
// name ("" if cancelled).
func (s *Service) SaveProject(password, ui string) (string, error) {
	p, err := s.ready()
	if err != nil {
		return "", err
	}
	if s.dialogs.Save == nil {
		return "", errors.New("saving is not available")
	}
	path, err := s.dialogs.Save("webdex-"+time.Now().Format("20060102-1504")+".webdex", "project")
	if err != nil || path == "" {
		return "", err
	}
	if err := SaveProjectTo(p, path, password, json.RawMessage(ui), s.version); err != nil {
		return "", err
	}
	return filepath.Base(path), nil
}

// Opened is the answer to opening a project.
type Opened struct {
	Name         string          `json:"name"`
	NeedPassword bool            `json:"needPassword"`
	Entries      int             `json:"entries"`
	UI           json.RawMessage `json:"ui"`
}

// OpenProject asks for a project file and opens it; a sealed one waits for
// OpenProjectPassword. The session is replaced only once it is read.
func (s *Service) OpenProject() (Opened, error) {
	if _, err := s.ready(); err != nil {
		return Opened{}, err
	}
	if s.dialogs.Open == nil {
		return Opened{}, errors.New("opening is not available")
	}
	path, err := s.dialogs.Open("project")
	if err != nil || path == "" {
		return Opened{}, err
	}
	s.mu.Lock()
	s.opening = path
	s.mu.Unlock()
	return s.OpenProjectPassword("")
}

// OpenProjectPassword opens the project chosen with OpenProject.
func (s *Service) OpenProjectPassword(password string) (Opened, error) {
	p, err := s.ready()
	if err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	path := s.opening
	s.mu.Unlock()
	if path == "" {
		return Opened{}, errors.New("choose a project first")
	}
	f, err := readProject(path, password)
	if errors.Is(err, ErrProjectPassword) {
		return Opened{Name: filepath.Base(path), NeedPassword: true}, nil
	}
	if err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	s.opening = ""
	s.mu.Unlock()
	p.SetIntercept(false)
	loadProject(p, f)
	s.checker.Clear()
	for _, sm := range p.Hist.List() {
		if e := p.Hist.Get(sm.ID); e != nil {
			s.checker.Check(e)
		}
	}
	return Opened{Name: filepath.Base(path), Entries: len(p.Hist.List()), UI: f.UI}, nil
}

// ---- repeater and commands ------------------------------------------------

// Target splits "https://host[:port]" into scheme and host:port.
func Target(target string) (string, string, error) {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", errors.New("the target must be http://host or https://host")
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme, net.JoinHostPort(u.Hostname(), port), nil
}

// Repeat sends raw to target and returns what came back (it is recorded too).
func (s *Service) Repeat(raw, target string) (Detail, error) {
	p, err := s.ready()
	if err != nil {
		return Detail{}, err
	}
	scheme, host, err := Target(target)
	if err != nil {
		return Detail{}, err
	}
	e, err := p.Repeat(raw, scheme, host)
	if err != nil {
		return Detail{}, err
	}
	return e.Detail(), nil
}

// SessionRule returns the current token-refresh rule.
func (s *Service) SessionRule() SessionRule {
	if p, err := s.ready(); err == nil {
		r, _, _ := p.sess.get()
		return r
	}
	return SessionRule{}
}

// SetSessionRule sets the token-refresh rule (checked first).
func (s *Service) SetSessionRule(r SessionRule) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	return p.sess.setRule(r)
}

// ExportReport writes the findings as a Markdown report to a file the user
// chooses. It returns the file name ("" if cancelled).
func (s *Service) ExportReport() (string, error) {
	p, err := s.ready()
	if err != nil {
		return "", err
	}
	if s.dialogs.Save == nil {
		return "", errors.New("saving is not available")
	}
	path, err := s.dialogs.Save("webdex-findings-"+time.Now().Format("20060102-1504")+".md", "report")
	if err != nil || path == "" {
		return "", err
	}
	data := BuildReport(s.checker.List(), p.Scope(), s.version)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return filepath.Base(path), nil
}

// ---- active tests (Intruder-lite) ------------------------------------------

// AttackPreview reports what a run would do, for the confirmation shown
// before anything is sent.
func (s *Service) AttackPreview(cfg AttackConfig) (AttackPlan, error) {
	p, err := s.ready()
	if err != nil {
		return AttackPlan{}, err
	}
	return p.Plan(cfg)
}

// StartAttack runs cfg in the background, sending each answer to the page as
// a "wd:attack" event, then "wd:attack-done" at the end (with an error
// message, or empty on success or when stopped). Only one run at a time; a
// new one stops the one before. Call AttackPreview first — the user confirms
// the plan it returns before this is called.
func (s *Service) StartAttack(cfg AttackConfig) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	if _, err := p.Plan(cfg); err != nil { // refuse out-of-scope or oversized up front
		return err
	}
	ctx := p.run.start()
	go func() {
		err := p.Attack(ctx, cfg, func(r AttackResult) { s.emit("wd:attack", r) })
		msg := ""
		if err != nil && !errors.Is(err, context.Canceled) {
			msg = err.Error()
		}
		stopped := errors.Is(err, context.Canceled)
		s.emit("wd:attack-done", msg, stopped)
	}()
	return nil
}

// StopAttack stops the run in progress, if any (Intruder or active checks).
func (s *Service) StopAttack() {
	if p, err := s.ready(); err == nil {
		p.run.stop()
	}
}

// ActivePreview reports what the active checks would do, for the
// confirmation shown before anything is sent.
func (s *Service) ActivePreview(cfg AttackConfig, kinds []string) (AttackPlan, error) {
	p, err := s.ready()
	if err != nil {
		return AttackPlan{}, err
	}
	return p.ActivePlan(cfg, kinds)
}

// StartActive runs the chosen active checks in the background, sending each
// finding to the page as "wd:issues" (the same event the passive checks use)
// and progress as "wd:active", then "wd:attack-done" at the end. Only one run
// at a time. Call ActivePreview first — the user confirms the plan.
func (s *Service) StartActive(cfg AttackConfig, kinds []string) error {
	p, err := s.ready()
	if err != nil {
		return err
	}
	if _, err := p.ActivePlan(cfg, kinds); err != nil {
		return err
	}
	ctx := p.run.start()
	go func() {
		err := p.Active(ctx, cfg, kinds, s.checker,
			func(iss Issue) { s.emit("wd:issues", []Issue{iss}) },
			func(sent, total int) { s.emit("wd:active", sent, total) })
		msg := ""
		if err != nil && !errors.Is(err, context.Canceled) {
			msg = err.Error()
		}
		s.emit("wd:attack-done", msg, errors.Is(err, context.Canceled))
	}()
	return nil
}

// Command writes raw for target as a terminal line (format: curl or
// powershell).
func (s *Service) Command(raw, target, format string) (Command, error) {
	scheme, host, err := Target(target)
	if err != nil {
		return Command{}, err
	}
	return AsCommand(raw, scheme, host, format)
}

// MaxLogLines is the most lines one request adds to Cmdex's log.
const MaxLogLines = 400

// LogLines writes requests as lines for Cmdex's log (which masks them).
func (s *Service) LogLines(ids []int64) ([]string, error) {
	p, err := s.ready()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		e := p.Hist.Get(id)
		if e == nil {
			continue
		}
		d := e.Detail()
		out = append(out, fmt.Sprintf("── Webdex #%d  %s %s", e.ID, e.Method, e.URL()))
		out = append(out, block("→ ", d.Request, d.ReqBinary)...)
		if d.Status != 0 || d.Response != "" {
			out = append(out, block("← ", d.Response, d.RespBinary)...)
		}
		if e.Note != "" {
			out = append(out, "   ("+e.Note+")")
		}
		out = append(out, "")
	}
	return out, nil
}

func block(mark, text string, binary bool) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	cut := 0
	if len(lines) > MaxLogLines {
		cut = len(lines) - MaxLogLines
		lines = lines[:MaxLogLines]
	}
	for i := range lines {
		lines[i] = mark + lines[i]
	}
	if binary {
		lines = append(lines, mark+"(binary body not shown)")
	}
	if cut > 0 {
		lines = append(lines, fmt.Sprintf("%s(… %d more lines)", mark, cut))
	}
	return lines
}
