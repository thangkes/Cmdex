package webdex

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// A report gathers the findings (passive and active) as Markdown, grouped by
// kind, with the hosts and paths each was seen on and a plain note of what
// the checks do and do not cover. It states limits openly, on purpose.

// kindInfo is a finding kind's title and one-line meaning, for the report.
// (The page shows its own, translated; the report is a file to keep, so its
// text is fixed, in English.)
type kindInfo struct {
	title, meaning string
}

var reportKinds = map[string]kindInfo{
	KindCookie:       {"Cookie without protections", "A Set-Cookie lacks Secure, HttpOnly or SameSite."},
	KindNoHSTS:       {"No HSTS", "An https page sends no Strict-Transport-Security."},
	KindNoCSP:        {"No Content-Security-Policy", "A page sets no CSP to limit what it may load."},
	KindNoFrame:      {"Framing allowed", "A page sets no X-Frame-Options or frame-ancestors."},
	KindCORS:         {"Permissive CORS", "CORS lets another site read the response with credentials."},
	KindVersion:      {"Software version shown", "A header reveals a product and version."},
	KindTokenURL:     {"Credential in the address", "A token or key sits in the URL, where it is logged."},
	KindPasswordHTTP: {"Password over plain HTTP", "A password was sent without TLS."},
	KindJWTNone:      {"JWT signed with \"none\"", "A JWT uses the \"none\" algorithm: unsigned."},
	KindOpenRedirect: {"Open redirect", "A parameter sent the response to another host."},
	KindReflectedXSS: {"Reflected value (XSS)", "A parameter came back unescaped in an HTML body."},
	KindSQLError:     {"SQL error", "A quote in a parameter made a database error appear."},
	KindIDOR:         {"Direct id (possible IDOR)", "An authenticated request named a resource by a direct numeric id. A hint only: nothing was sent and no access was confirmed. Check by hand, ideally with a second account, whether another id returns another user's data."},
}

func kindTitle(kind string) string {
	if i, ok := reportKinds[kind]; ok {
		return i.title
	}
	return kind
}

// BuildReport writes the findings as a Markdown report. scope is the hosts in
// scope (for the header); version names the Cmdex that wrote it.
func BuildReport(issues []Issue, scope []string, version string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# Webdex findings\n\n")
	fmt.Fprintf(&b, "- Date: %s\n", time.Now().UTC().Format("2006-01-02 15:04 UTC"))
	fmt.Fprintf(&b, "- Cmdex: %s\n", version)
	if len(scope) > 0 {
		fmt.Fprintf(&b, "- Scope: %s\n", strings.Join(scope, ", "))
	} else {
		fmt.Fprintf(&b, "- Scope: (everything recorded)\n")
	}
	fmt.Fprintf(&b, "- Findings: %d\n\n", len(issues))

	if len(issues) == 0 {
		b.WriteString("No findings.\n\n")
		b.WriteString(reportLimits)
		return []byte(b.String())
	}

	// group by kind, keep the level, count the hosts
	byKind := map[string][]Issue{}
	order := []string{}
	for _, iss := range issues {
		if _, seen := byKind[iss.Kind]; !seen {
			order = append(order, iss.Kind)
		}
		byKind[iss.Kind] = append(byKind[iss.Kind], iss)
	}
	rank := map[string]int{LevelMedium: 0, LevelLow: 1, LevelInfo: 2}
	sort.SliceStable(order, func(i, j int) bool {
		return rank[byKind[order[i]][0].Level] < rank[byKind[order[j]][0].Level]
	})

	b.WriteString("## Summary\n\n")
	b.WriteString("| Finding | Level | Count |\n|---|---|---|\n")
	for _, kind := range order {
		list := byKind[kind]
		fmt.Fprintf(&b, "| %s | %s | %d |\n", kindTitle(kind), list[0].Level, totalCount(list))
	}
	b.WriteString("\n")

	for _, kind := range order {
		list := byKind[kind]
		info := reportKinds[kind]
		fmt.Fprintf(&b, "## %s\n\n", kindTitle(kind))
		fmt.Fprintf(&b, "**Level:** %s. %s\n\n", list[0].Level, info.meaning)
		b.WriteString("| Host | Path | Detail | Seen |\n|---|---|---|---|\n")
		for _, iss := range list {
			fmt.Fprintf(&b, "| %s | %s | %s | %d |\n", mdCell(iss.Host), mdCell(pathOnly(iss.Path)), mdCell(iss.Detail), iss.Count)
		}
		b.WriteString("\n")
	}
	b.WriteString(reportLimits)
	return []byte(b.String())
}

func totalCount(list []Issue) int {
	n := 0
	for _, iss := range list {
		n += iss.Count
	}
	return n
}

func pathOnly(p string) string {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		return p[:i]
	}
	return p
}

// mdCell makes a value safe in a Markdown table cell.
func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	if s == "" {
		return "—"
	}
	return s
}

const reportLimits = "## What this covers\n\n" +
	"These findings come from Webdex: passive checks on the traffic you browsed, " +
	"and the active checks you ran. They are **signs to look at, not confirmed " +
	"vulnerabilities**; each needs to be checked by hand.\n\n" +
	"Limits to keep in mind:\n\n" +
	"- A finding only covers what was browsed or tested. A page never visited, or a " +
	"parameter never marked, is not here.\n" +
	"- The passive checks match patterns in headers and bodies; they can miss a weak " +
	"spot and can flag something harmless.\n" +
	"- The active checks send a few crafted values and read the answer. \"Reflected\" " +
	"means the value came back unescaped — whether it runs as a script depends on the " +
	"page. A \"SQL error\" means a database error appeared, not that the data can be read.\n" +
	"- No authentication, authorisation or business-logic flaws are checked. This is not " +
	"a full security assessment.\n"
