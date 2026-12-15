package webdex

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Intruder-lite sends a request many times with one or more marked spots
// filled from a payload list, and gathers the answers so you can sort them
// by status or length. It only ever sends to hosts in scope, no faster than
// its rate limit, and stops when you ask.
//
// A position is marked in the raw request with the markers §…§ (like Burp's).
// With one position, each payload fills it once. With several positions, the
// "sniper" mode fills one position at a time (the others keep their original
// text), so N positions and M payloads make N×M requests.

const (
	// Marker wraps a position in the raw request: §here§.
	Marker = '§'
	// MaxAttackRequests caps one run, so a slip cannot fire forever.
	MaxAttackRequests = 5000
	// MaxPositions is the most marked spots in one request.
	MaxPositions = 20
)

// AttackConfig is one Intruder run.
type AttackConfig struct {
	Raw      string   `json:"raw"`      // the request, with §…§ around each position
	Target   string   `json:"target"`   // http(s)://host[:port]
	Payloads []string `json:"payloads"` // the list to try
	Rate     int      `json:"rate"`     // requests per second (1..50)
}

// AttackResult is one request sent in a run.
type AttackResult struct {
	N        int     `json:"n"`
	ID       int64   `json:"id"`       // the history entry, to open the full exchange
	Position int     `json:"position"` // which marked spot was filled (0-based)
	Payload  string  `json:"payload"`
	Status   int     `json:"status"`
	Length   int     `json:"length"` // response body length
	Ms       float64 `json:"ms"`
	Error    string  `json:"error,omitempty"`
	Note     string  `json:"note,omitempty"` // "reflected" when the payload is echoed back
}

// AttackPlan is what a config would do, for the confirmation shown first.
type AttackPlan struct {
	Requests  int    `json:"requests"`
	Host      string `json:"host"`
	Positions int    `json:"positions"`
	Rate      int    `json:"rate"`
	Seconds   int    `json:"seconds"` // rough time at the rate
}

// splitPositions cuts raw at its §…§ markers. It returns the fixed pieces
// between markers (len = positions+1) and the original text of each marked
// position. An odd number of markers is an error.
func splitPositions(raw string) (fixed []string, marks []string, err error) {
	parts := strings.Split(raw, string(Marker))
	if len(parts)%2 == 0 {
		return nil, nil, errors.New("a position marker § has no match")
	}
	if n := len(parts) / 2; n == 0 {
		return nil, nil, errors.New("mark at least one position with §…§")
	} else if n > MaxPositions {
		return nil, nil, errors.New("too many positions (at most " + strconv.Itoa(MaxPositions) + ")")
	}
	for i, part := range parts {
		if i%2 == 0 {
			fixed = append(fixed, part)
		} else {
			marks = append(marks, part)
		}
	}
	return fixed, marks, nil
}

// build fills one position with a payload (sniper): the chosen position gets
// payload, the others keep their original text.
func build(fixed, marks []string, pos int, payload string) string {
	var b strings.Builder
	for i, f := range fixed {
		b.WriteString(f)
		if i < len(marks) {
			if i == pos {
				b.WriteString(payload)
			} else {
				b.WriteString(marks[i])
			}
		}
	}
	return b.String()
}

// Plan reports what cfg would do, without sending anything.
func (p *Proxy) Plan(cfg AttackConfig) (AttackPlan, error) {
	_, host, err := Target(cfg.Target)
	if err != nil {
		return AttackPlan{}, err
	}
	if !p.InScope(host) {
		return AttackPlan{}, errScopeAttack(host)
	}
	_, marks, err := splitPositions(cfg.Raw)
	if err != nil {
		return AttackPlan{}, err
	}
	pays := cleanPayloads(cfg.Payloads)
	if len(pays) == 0 {
		return AttackPlan{}, errors.New("the payload list is empty")
	}
	reqs := len(marks) * len(pays)
	if reqs > MaxAttackRequests {
		return AttackPlan{}, errors.New("that is " + strconv.Itoa(reqs) + " requests; the most in one run is " + strconv.Itoa(MaxAttackRequests))
	}
	rate := clampRate(cfg.Rate)
	return AttackPlan{Requests: reqs, Host: hostForURL("", host), Positions: len(marks), Rate: rate, Seconds: (reqs + rate - 1) / rate}, nil
}

func errScopeAttack(host string) error {
	return errors.New(host + " is not in scope; add it under Scope before an active test")
}

func clampRate(r int) int {
	if r < 1 {
		return 10
	}
	if r > 50 {
		return 50
	}
	return r
}

func cleanPayloads(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s = strings.TrimRight(s, "\r"); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Attack runs cfg, calling onResult for each answer as it arrives. It blocks
// until the run finishes, is stopped (ctx), or hits a send error it cannot
// recover from. The scope is checked again here, not only in Plan.
func (p *Proxy) Attack(ctx context.Context, cfg AttackConfig, onResult func(AttackResult)) error {
	scheme, host, err := Target(cfg.Target)
	if err != nil {
		return err
	}
	if !p.InScope(host) {
		return errScopeAttack(host)
	}
	fixed, marks, err := splitPositions(cfg.Raw)
	if err != nil {
		return err
	}
	pays := cleanPayloads(cfg.Payloads)
	if len(pays) == 0 {
		return errors.New("the payload list is empty")
	}
	if len(marks)*len(pays) > MaxAttackRequests {
		return errors.New("too many requests for one run")
	}
	rate := clampRate(cfg.Rate)
	tick := time.NewTicker(time.Second / time.Duration(rate))
	defer tick.Stop()

	n := 0
	for pos := range marks {
		for _, pay := range pays {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
			n++
			raw := build(fixed, marks, pos, pay)
			res := AttackResult{N: n, Position: pos, Payload: pay}
			e, _, err := p.fireSession(raw, scheme, host, "attack")
			if err != nil {
				res.Error = err.Error()
				onResult(res)
				return err // a request that cannot be sent at all stops the run
			}
			res.Status, res.Length, res.Ms = e.Status, respBodyLen(e), float64(e.Duration.Microseconds())/1000
			if strings.Contains(e.Note, "error:") {
				res.Error = strings.TrimSpace(strings.SplitN(e.Note, "error:", 2)[1])
			} else if reflected(e, pay) {
				res.Note = "reflected"
			}
			e.ID = p.Hist.newID()
			res.ID = e.ID
			p.add(e)
			onResult(res)
		}
	}
	return nil
}

// respBodyLen is the length of the recorded response body.
func respBodyLen(e *Entry) int {
	_, body := split(e.Resp)
	return len(body)
}

// reflected reports whether the payload appears verbatim in the response
// body (a first sign of reflection, to look at, not a confirmed finding).
func reflected(e *Entry, payload string) bool {
	if len(payload) < 3 {
		return false
	}
	head, body := split(e.Resp)
	text, bin := asText(body, headerOf(head, "Content-Encoding"))
	if bin {
		return false
	}
	return strings.Contains(text, payload)
}

// runState holds a running attack so it can be stopped.
type runState struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (r *runState) start() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	return ctx
}

func (r *runState) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
}
