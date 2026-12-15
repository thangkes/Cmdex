package webdex

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestParams(t *testing.T) {
	ps, err := requestParams("GET /a?x=1&y=two HTTP/1.1\r\nHost: h\r\n\r\n")
	if err != nil || len(ps) != 2 || ps[0].name != "x" || ps[1].value != "two" {
		t.Fatalf("query params %+v %v", ps, err)
	}
	ps, _ = requestParams("POST /a HTTP/1.1\r\nHost: h\r\nContent-Type: application/x-www-form-urlencoded\r\n\r\nuser=bob&next=%2Fhome")
	if len(ps) != 2 || ps[1].name != "next" || ps[1].value != "/home" || ps[1].kind != inForm {
		t.Fatalf("form params %+v", ps)
	}
}

func TestSetParam(t *testing.T) {
	raw := "GET /a?x=1&y=2 HTTP/1.1\r\nHost: h\r\n\r\n"
	got := setParam(raw, param{name: "y", kind: inQuery}, "a b<c")
	if !strings.Contains(got, "y=a+b%3Cc") || !strings.Contains(got, "x=1") {
		t.Fatalf("query set: %q", got)
	}
	form := "POST /a HTTP/1.1\r\nHost: h\r\nContent-Type: application/x-www-form-urlencoded\r\n\r\nuser=bob&p=x"
	got = setParam(form, param{name: "p", kind: inForm}, "y'")
	if !strings.HasSuffix(got, "user=bob&p=y%27") {
		t.Fatalf("form set: %q", got)
	}
}

func TestActiveChecks(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/xss": // reflects unescaped
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<p>hi " + q.Get("name") + "</p>"))
		case "/safe": // reflects, but escaped
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<p>hi " + html.EscapeString(q.Get("name")) + "</p>"))
		case "/sql":
			if strings.Contains(q.Get("id"), "'") {
				w.Write([]byte("Error: You have an error in your SQL syntax near '''"))
			} else {
				w.Write([]byte("ok"))
			}
		case "/go":
			http.Redirect(w, r, q.Get("next"), 302)
		}
	}))
	defer ts.Close()
	p, _ := testSetup(t, nil)
	host := strings.TrimPrefix(ts.URL, "http://")
	p.SetScope([]string{hostname(host)})

	run := func(path, query string, kinds []string) []Issue {
		chk := NewChecker()
		cfg := AttackConfig{Raw: "GET " + path + "?" + query + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n", Target: ts.URL, Rate: 50}
		var found []Issue
		if err := p.Active(context.Background(), cfg, kinds, chk, func(i Issue) { found = append(found, i) }, nil); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return found
	}

	if f := run("/xss", "name=x", []string{KindReflectedXSS}); len(f) != 1 || f[0].Kind != KindReflectedXSS || f[0].Detail != "name" {
		t.Fatalf("xss: %+v", f)
	}
	if f := run("/safe", "name=x", []string{KindReflectedXSS}); len(f) != 0 {
		t.Fatalf("safe should be clean: %+v", f)
	}
	if f := run("/sql", "id=5", []string{KindSQLError}); len(f) != 1 || f[0].Kind != KindSQLError {
		t.Fatalf("sql: %+v", f)
	}
	if f := run("/go", "next=x", []string{KindOpenRedirect}); len(f) != 1 || f[0].Kind != KindOpenRedirect {
		t.Fatalf("open redirect: %+v", f)
	}
	// a relative Location (same host) is not reported, even for a redirect-like name
	if f := run("/go", "url=%2Fhome", []string{KindOpenRedirect}); len(f) != 0 {
		t.Fatalf("same-host redirect should be clean: %+v", f)
	}
}

func TestActiveOutOfScopeAndNoParams(t *testing.T) {
	p, _ := testSetup(t, nil)
	p.SetScope([]string{"only.example.com"})
	cfg := AttackConfig{Raw: "GET /?x=1 HTTP/1.1\r\n\r\n", Target: "http://other.example.com"}
	if _, err := p.ActivePlan(cfg, nil); err == nil {
		t.Error("out of scope should be refused")
	}
	p.SetScope([]string{"only.example.com"})
	cfg2 := AttackConfig{Raw: "GET / HTTP/1.1\r\n\r\n", Target: "http://only.example.com"}
	if _, err := p.ActivePlan(cfg2, nil); err != errNoParams {
		t.Errorf("no params: %v", err)
	}
}
