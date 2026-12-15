package webdex

import (
	"strings"
	"testing"
)

func TestBuildReport(t *testing.T) {
	issues := []Issue{
		{ID: 1, Kind: KindReflectedXSS, Level: LevelMedium, Host: "app.test", Path: "/search?q=1", Detail: "q", Count: 2},
		{ID: 2, Kind: KindNoHSTS, Level: LevelLow, Host: "app.test", Path: "/", Detail: "", Count: 1},
		{ID: 3, Kind: KindSQLError, Level: LevelMedium, Host: "app.test|x", Path: "/i", Detail: "id", Count: 1},
	}
	md := string(BuildReport(issues, []string{"app.test"}, "0.3.0"))
	for _, want := range []string{"# Webdex findings", "Scope: app.test", "Findings: 3",
		"## Summary", "Reflected value (XSS)", "SQL error", "No HSTS",
		"## What this covers", "not confirmed", "app.test\\|x"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q", want)
		}
	}
	// medium findings sort before low in the summary
	if strings.Index(md, "Reflected value (XSS)") > strings.Index(md, "No HSTS") {
		t.Error("medium should come before low")
	}
	// empty case
	empty := string(BuildReport(nil, nil, "0.3.0"))
	if !strings.Contains(empty, "No findings.") || !strings.Contains(empty, "What this covers") {
		t.Error("empty report")
	}
}
