package webdex

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/thangkes/cmdex/internal/store"
)

// Command is a request written as one terminal line, and the values in it
// that are secrets (cookies, credentials, tokens): Cmdex hides those in its
// log and never keeps them with the commands it collects.
type Command struct {
	Line    string   `json:"line"`
	Secrets []string `json:"secrets"`
}

// Formats a request can be written in.
const (
	FormatCurl       = "curl"       // curl in sh/bash (Linux, SSH)
	FormatPowerShell = "powershell" // Invoke-WebRequest (Windows PowerShell 5.1 and 7)
)

// skipped are headers the tools set themselves.
var skipped = map[string]bool{"Host": true, "Content-Length": true, "Connection": true, "Proxy-Connection": true,
	"Accept-Encoding": true, "Transfer-Encoding": true, "Keep-Alive": true, "Te": true, "Upgrade": true}

// secretHeaders hold credentials.
var secretHeaders = map[string]bool{"Cookie": true, "Authorization": true, "Proxy-Authorization": true,
	"X-Api-Key": true, "X-Auth-Token": true, "X-Csrf-Token": true, "X-Xsrf-Token": true, "Api-Key": true}

// MaxCommand is the longest line written (a terminal takes it pasted).
const MaxCommand = 16 << 10

// AsCommand writes the request raw (for scheme://host) in format.
func AsCommand(raw, scheme, host, format string) (Command, error) {
	req, body, err := ParseRaw(raw, scheme, host)
	if err != nil {
		return Command{}, err
	}
	if len(body) > 0 && (!utf8.Valid(body) || strings.ContainsRune(string(body), 0)) {
		return Command{}, errors.New("the body is not text, so it cannot go on one line")
	}
	url := scheme + "://" + hostForURL(scheme, host) + req.URL.RequestURI()
	var names []string
	for k := range req.Header {
		if !skipped[http.CanonicalHeaderKey(k)] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	var secrets []string
	for _, k := range names {
		if secretHeaders[http.CanonicalHeaderKey(k)] {
			for _, v := range req.Header.Values(k) {
				secrets = append(secrets, v)
				if _, cred, ok := strings.Cut(v, " "); ok && strings.TrimSpace(cred) != "" {
					secrets = append(secrets, strings.TrimSpace(cred)) // the token without "Bearer"
				}
			}
		}
	}
	var line string
	switch format {
	case FormatCurl:
		line = curlLine(req, names, body, url)
	case FormatPowerShell:
		line = psLine(req, names, body, url, host)
	default:
		return Command{}, errors.New("unknown format")
	}
	if err := store.CheckCommandText(line); err != nil {
		return Command{}, err // hidden characters would make it run unlike how it looks
	}
	if len(line) > MaxCommand {
		return Command{}, errors.New("the request is too long for one terminal line")
	}
	return Command{Line: line, Secrets: secrets}, nil
}

func curlLine(req *http.Request, names []string, body []byte, url string) string {
	parts := []string{"curl", "-sS", "-i"}
	if req.Method != http.MethodGet || len(body) > 0 {
		parts = append(parts, "-X", shQuote(req.Method))
	}
	parts = append(parts, shQuote(url))
	for _, k := range names {
		for _, v := range req.Header.Values(k) {
			parts = append(parts, "-H", shQuote(k+": "+v))
		}
	}
	if len(body) > 0 {
		parts = append(parts, "--data-binary", shQuote(string(body)))
	}
	return strings.Join(parts, " ")
}

// shQuote quotes s for sh: '…', or $'…' when it holds line breaks or
// other control characters.
func shQuote(s string) string {
	if !strings.ContainsFunc(s, isControl) {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	var b strings.Builder
	b.WriteString("$'")
	for _, r := range s {
		switch {
		case r == '\\' || r == '\'':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			b.WriteString(`\x`)
			b.WriteString(hex2(byte(r)))
		case isControl(r):
			b.WriteString(`\u00`)
			b.WriteString(hex2(byte(r)))
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func hex2(c byte) string {
	const d = "0123456789abcdef"
	return string([]byte{d[c>>4], d[c&15]})
}

func psLine(req *http.Request, names []string, body []byte, url string, host string) string {
	var pre []string
	parts := []string{"Invoke-WebRequest", "-UseBasicParsing", "-Uri", psQuote(url), "-Method", psQuote(req.Method)}
	var hs []string
	for _, k := range names {
		ck := http.CanonicalHeaderKey(k)
		v := strings.Join(req.Header.Values(k), ", ")
		switch ck {
		case "User-Agent":
			parts = append(parts, "-UserAgent", psQuote(v))
		case "Content-Type":
			parts = append(parts, "-ContentType", psQuote(v))
		case "Cookie":
			// Windows PowerShell drops a Cookie header: cookies go in a session
			for _, kv := range strings.Split(strings.Join(req.Header.Values(k), "; "), ";") {
				name, val, _ := strings.Cut(strings.TrimSpace(kv), "=")
				if name != "" {
					pre = append(pre, "$wdx.Cookies.Add([Net.Cookie]::new("+psQuote(name)+","+psQuote(val)+",'/',"+psQuote(hostname(host))+"))")
				}
			}
		default:
			hs = append(hs, psQuote(k)+"="+psQuote(v))
		}
	}
	if len(hs) > 0 {
		parts = append(parts, "-Headers", "@{"+strings.Join(hs, ";")+"}")
	}
	if len(pre) > 0 {
		pre = append([]string{"$wdx=New-Object Microsoft.PowerShell.Commands.WebRequestSession"}, pre...)
		parts = append(parts, "-WebSession", "$wdx")
	}
	if len(body) > 0 {
		// bytes: Windows PowerShell would send a text body as Latin-1
		parts = append(parts, "-Body", "([Text.Encoding]::UTF8.GetBytes("+psQuote(string(body))+"))")
	}
	return strings.Join(append(pre, strings.Join(parts, " ")), "; ")
}

// psQuote quotes s for PowerShell: '…', or "…" with escapes when it holds
// line breaks or other control characters.
func psQuote(s string) string {
	if !strings.ContainsFunc(s, isControl) {
		return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛").Replace(s) + "'"
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '`', '$', '"', '“', '”', '„':
			b.WriteByte('`')
			b.WriteRune(r)
		case '\n':
			b.WriteString("`n")
		case '\r':
			b.WriteString("`r")
		case '\t':
			b.WriteString("`t")
		case 0:
			b.WriteString("`0")
		default:
			if isControl(r) {
				b.WriteString("$([char]0x" + hex2(byte(r)) + ")")
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }
