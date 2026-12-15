package webdex

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestApplyHeader(t *testing.T) {
	raw := "GET / HTTP/1.1\r\nHost: h\r\nAuthorization: Bearer old\r\nAccept: */*\r\n\r\n"
	got := applyHeader(raw, "Authorization", "Bearer new")
	if strings.Count(got, "Authorization:") != 1 || !strings.Contains(got, "Bearer new") || !strings.Contains(got, "Accept: */*") {
		t.Fatalf("apply: %q", got)
	}
	// adds the header when absent
	got = applyHeader("GET / HTTP/1.1\r\nHost: h\r\n\r\n", "X-Tok", "abc")
	if !strings.Contains(got, "X-Tok: abc") {
		t.Fatalf("add: %q", got)
	}
}

func TestSessionRuleValidation(t *testing.T) {
	var s session
	if err := s.setRule(SessionRule{On: true, Login: "GET / HTTP/1.1\r\n\r\n", Target: "http://h", Header: "Authorization", Pattern: "token"}); err == nil {
		t.Error("pattern without a group should fail")
	}
	if err := s.setRule(SessionRule{On: true, Login: "GET / HTTP/1.1\r\n\r\n", Target: "http://h", Pattern: "(x)"}); err == nil {
		t.Error("missing header should fail")
	}
	if err := s.setRule(SessionRule{On: false}); err != nil {
		t.Errorf("off rule should be fine: %v", err)
	}
}

func TestTokenRefresh(t *testing.T) {
	var issued int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			n := atomic.AddInt32(&issued, 1)
			fmt.Fprintf(w, `{"access_token":"tok%d"}`, n)
		default:
			cur := atomic.LoadInt32(&issued)
			want := fmt.Sprintf("Bearer tok%d", cur)
			if cur == 0 || r.Header.Get("Authorization") != want {
				w.WriteHeader(401)
				w.Write([]byte("expired"))
				return
			}
			w.Write([]byte("ok " + r.URL.Query().Get("x")))
		}
	}))
	defer ts.Close()
	p, _ := testSetup(t, nil)
	host := strings.TrimPrefix(ts.URL, "http://")
	p.SetScope([]string{hostname(host)})
	if err := p.sess.setRule(SessionRule{
		On:      true,
		Login:   "POST /login HTTP/1.1\r\nHost: " + host + "\r\n\r\n",
		Target:  ts.URL,
		Pattern: `"access_token":"([^"]+)"`,
		Header:  "Authorization",
		Prefix:  "Bearer ",
	}); err != nil {
		t.Fatal(err)
	}

	cfg := AttackConfig{
		Raw:      "GET /?x=§p§ HTTP/1.1\r\nHost: " + host + "\r\nAuthorization: Bearer stale\r\n\r\n",
		Target:   ts.URL,
		Payloads: []string{"a", "b"},
		Rate:     50,
	}
	var ok, errs int
	err := p.Attack(context.Background(), cfg, func(r AttackResult) {
		if r.Status == 200 {
			ok++
		} else if r.Status == 401 || r.Error != "" {
			errs++
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	// first request 401s → refresh → retried 200; second already has the token → 200
	if ok != 2 {
		t.Fatalf("want 2 ok after refresh, got ok=%d err=%d issued=%d", ok, errs, issued)
	}
	if atomic.LoadInt32(&issued) != 1 {
		t.Fatalf("login called %d times, want 1", issued)
	}
}
