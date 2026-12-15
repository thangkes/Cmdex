package webdex

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSplitPositions(t *testing.T) {
	fixed, marks, err := splitPositions("GET /?q=§a§&r=§b§ HTTP/1.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(marks) != 2 || marks[0] != "a" || marks[1] != "b" {
		t.Fatalf("marks %v", marks)
	}
	if build(fixed, marks, 0, "X") != "GET /?q=X&r=b HTTP/1.1" {
		t.Fatalf("build 0: %q", build(fixed, marks, 0, "X"))
	}
	if build(fixed, marks, 1, "Y") != "GET /?q=a&r=Y HTTP/1.1" {
		t.Fatalf("build 1: %q", build(fixed, marks, 1, "Y"))
	}
	if _, _, err := splitPositions("no markers"); err == nil {
		t.Error("no positions should fail")
	}
	if _, _, err := splitPositions("one §marker"); err == nil {
		t.Error("odd markers should fail")
	}
}

func TestAttackRunsInScope(t *testing.T) {
	var hits int
	var mu sync.Mutex
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		q := r.URL.Query().Get("q")
		if q == "boom" {
			w.WriteHeader(500)
		}
		fmt.Fprintf(w, "you sent %s and more text", q) // echoes the payload
	}))
	defer ts.Close()
	p, _ := testSetup(t, nil)
	host := strings.TrimPrefix(ts.URL, "http://")
	p.SetScope([]string{hostname(host)})

	cfg := AttackConfig{
		Raw:      "GET /?q=§x§ HTTP/1.1\r\nHost: " + host + "\r\n\r\n",
		Target:   ts.URL,
		Payloads: []string{"hello", "boom", "ok"},
		Rate:     50,
	}
	plan, err := p.Plan(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Requests != 3 || plan.Positions != 1 {
		t.Fatalf("plan %+v", plan)
	}

	var got []AttackResult
	if err := p.Attack(context.Background(), cfg, func(r AttackResult) { got = append(got, r) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || hits != 3 {
		t.Fatalf("got %d results, %d hits", len(got), hits)
	}
	byPay := map[string]AttackResult{}
	for _, r := range got {
		byPay[r.Payload] = r
	}
	if byPay["boom"].Status != 500 {
		t.Errorf("boom status %d", byPay["boom"].Status)
	}
	if byPay["hello"].Note != "reflected" {
		t.Errorf("hello should be reflected: %+v", byPay["hello"])
	}
	// the run is recorded in the history, flagged as an attack
	if l := p.Hist.List(); len(l) != 3 || !strings.Contains(p.Hist.Get(l[0].ID).Note, "attack") {
		t.Fatalf("history %d", len(l))
	}
}

func TestAttackRefusesOutOfScope(t *testing.T) {
	p, _ := testSetup(t, nil)
	p.SetScope([]string{"only.example.com"})
	cfg := AttackConfig{Raw: "GET /?q=§x§ HTTP/1.1\r\n\r\n", Target: "http://other.example.com", Payloads: []string{"a"}}
	if _, err := p.Plan(cfg); err == nil {
		t.Fatal("out-of-scope target should be refused")
	}
	if err := p.Attack(context.Background(), cfg, func(AttackResult) {}); err == nil {
		t.Fatal("Attack should refuse out of scope too")
	}
}

func TestAttackStops(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	defer ts.Close()
	p, _ := testSetup(t, nil)
	host := strings.TrimPrefix(ts.URL, "http://")
	p.SetScope([]string{hostname(host)})
	pays := make([]string, 100)
	for i := range pays {
		pays[i] = fmt.Sprintf("p%d", i)
	}
	cfg := AttackConfig{Raw: "GET /?q=§x§ HTTP/1.1\r\nHost: " + host + "\r\n\r\n", Target: ts.URL, Payloads: pays, Rate: 20}
	ctx, cancel := context.WithCancel(context.Background())
	var n int
	go func() {
		time.Sleep(120 * time.Millisecond)
		cancel()
	}()
	err := p.Attack(ctx, cfg, func(AttackResult) { n++ })
	if err != context.Canceled {
		t.Fatalf("want canceled, got %v", err)
	}
	if n == 0 || n >= 100 {
		t.Fatalf("stopped after %d of 100", n) // some, but not all
	}
}

func TestAttackTooBig(t *testing.T) {
	p, _ := testSetup(t, nil)
	p.SetScope([]string{"h.example.com"})
	pays := make([]string, MaxAttackRequests+1)
	for i := range pays {
		pays[i] = "x"
	}
	cfg := AttackConfig{Raw: "GET /?q=§x§ HTTP/1.1\r\n\r\n", Target: "http://h.example.com", Payloads: pays}
	if _, err := p.Plan(cfg); err == nil {
		t.Fatal("oversized run should be refused")
	}
}
