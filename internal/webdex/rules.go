package webdex

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// Match-and-replace rules change requests and responses on their way, for
// hosts in scope only. They are declared, never scripts: a text or an RE2
// pattern (linear time, no back-references) and what replaces it.

// Where a rule applies.
const (
	RuleReqHead  = "req-head"  // the request line and headers
	RuleReqBody  = "req-body"  // the request body
	RuleRespHead = "resp-head" // the response headers (not the status line)
	RuleRespBody = "resp-body" // the response body (decoded first if gzip/deflate)
)

// Rule is one match-and-replace rule. In a head, an empty Match with a
// Replace adds Replace as a header line.
type Rule struct {
	On      bool   `json:"on"`
	Where   string `json:"where"`
	Match   string `json:"match"`
	Replace string `json:"replace"`
	Regex   bool   `json:"regex"`
	Comment string `json:"comment"`
}

// MaxRules is the most rules kept.
const MaxRules = 100

type ruleSet struct {
	mu    sync.RWMutex
	rules []Rule
	res   []*regexp.Regexp
}

// check validates rules and compiles their patterns.
func checkRules(rules []Rule) ([]*regexp.Regexp, error) {
	if len(rules) > MaxRules {
		return nil, fmt.Errorf("at most %d rules", MaxRules)
	}
	res := make([]*regexp.Regexp, len(rules))
	for i, r := range rules {
		switch r.Where {
		case RuleReqHead, RuleReqBody, RuleRespHead, RuleRespBody:
		default:
			return nil, fmt.Errorf("rule %d: unknown place %q", i+1, r.Where)
		}
		if len(r.Match) > 4096 || len(r.Replace) > 64<<10 || len(r.Comment) > 500 {
			return nil, fmt.Errorf("rule %d is too long", i+1)
		}
		head := r.Where == RuleReqHead || r.Where == RuleRespHead
		if r.Match == "" && !(head && r.Replace != "") {
			return nil, fmt.Errorf("rule %d: what to match is empty", i+1)
		}
		if head && strings.ContainsAny(r.Replace, "\r") {
			return nil, fmt.Errorf("rule %d: no line breaks in a header", i+1)
		}
		if r.Regex && r.Match != "" {
			re, err := regexp.Compile(r.Match)
			if err != nil {
				return nil, fmt.Errorf("rule %d: %v", i+1, err)
			}
			res[i] = re
		}
	}
	return res, nil
}

func (s *ruleSet) set(rules []Rule) error {
	res, err := checkRules(rules)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.rules, s.res = append([]Rule{}, rules...), res
	s.mu.Unlock()
	return nil
}

func (s *ruleSet) list() []Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Rule{}, s.rules...)
}

// has reports whether a rule is on for where.
func (s *ruleSet) has(where string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.rules {
		if r.On && r.Where == where {
			return true
		}
	}
	return false
}

// apply runs the rules for where over text; heads are worked line by line
// so a rule cannot run into the body.
func (s *ruleSet) apply(where, text string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := text
	for i, r := range s.rules {
		if !r.On || r.Where != where {
			continue
		}
		head := where == RuleReqHead || where == RuleRespHead
		if head && r.Match == "" {
			out = strings.TrimRight(out, "\r\n") + "\r\n" + r.Replace + "\r\n"
			continue
		}
		if head {
			lines := strings.Split(strings.TrimRight(out, "\r\n"), "\r\n")
			kept := lines[:0]
			for _, l := range lines {
				l = replaceOne(r, s.res[i], l)
				if strings.TrimSpace(l) != "" { // a line replaced by nothing is removed
					kept = append(kept, strings.ReplaceAll(strings.ReplaceAll(l, "\r", ""), "\n", ""))
				}
			}
			out = strings.Join(kept, "\r\n") + "\r\n"
			continue
		}
		out = replaceOne(r, s.res[i], out)
	}
	return out, out != text
}

func replaceOne(r Rule, re *regexp.Regexp, s string) string {
	if re != nil {
		return re.ReplaceAllString(s, r.Replace)
	}
	return strings.ReplaceAll(s, r.Match, r.Replace)
}
