// Package filter is the "Filter a file" window (cmdex --filter): a second
// Cmdex process, like the notes and Webdex windows. The user drags in a text
// file; it is masked with the same rules as the terminal log and shown next
// to the original. The masked text can be saved to a new file or copied.
//
// Everything stays in this process and in memory: the original is never
// written anywhere, only the masked text is saved, and the window never
// opens the database or holds a key to it. The masking rules come from the
// main Cmdex once, at start (FilterConfig over the bridge); category toggles
// and "mask this too" made here are temporary and never change the main
// configuration.
package filter

import (
	"errors"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/thangkes/cmdex/internal/mask"
)

// maxFileBytes caps a file the window will read. A text file to scrub is
// small; this keeps a stray huge or binary file from filling memory.
const maxFileBytes = 8 << 20 // 8 MiB

// maxLines caps the number of lines shown and masked.
const maxLines = 200000

// Config is the masking configuration the main window hands over at start.
type Config struct {
	Cats  []Category          `json:"cats"`  // built-in categories and whether each is on
	Rules []mask.Rule         `json:"rules"` // the user's saved rules
	Known map[string][]string `json:"known"` // this computer's host name and account
}

// Category is a built-in masking category and its default state.
type Category struct {
	Cat string `json:"cat"`
	On  bool   `json:"on"`
}

// Dialogs lets the service save a file through the host window.
type Dialogs struct {
	Save func(name string) (string, error)
}

// Service is bound into the filter window.
type Service struct {
	dlg  Dialogs
	base Config // the configuration as loaded (category defaults, rules, known)

	// cache of the last category/rule masking (the heavy part: a full scan of
	// the file through every pattern). Adding a "mask this too" string does not
	// change it, so it is reused and only the extra strings are replaced — no
	// rescan. Keyed by the text and the set of categories turned off.
	cacheText   string
	cacheOffKey string
	cacheMasked string
	cacheStats  map[string]int
	cacheTotal  int
	cacheValid  bool
}

// NewService makes the service.
func NewService(dlg Dialogs) *Service {
	return &Service{dlg: dlg}
}

// Load gives the service the masking configuration fetched from the main
// window (the page reads it over the bridge at start and hands it here).
func (s *Service) Load(c Config) {
	s.base = c
	s.cacheValid = false // the rules changed: the cached masking is stale
}

// SaveNameFor is the suggested save name for a file: base.masked.ext.
func (s *Service) SaveNameFor(name string) string { return SaveName(name) }

// ReadResult is what Read returns for a dropped or opened file.
type ReadResult struct {
	Name string `json:"name"` // the file's base name (for the save name)
	Text string `json:"text"` // the original text (shown only in this window)
	Note string `json:"note"` // a note, e.g. "truncated"
}

// Read checks that text is a text file and returns it. The page reads the
// bytes (a drag-drop or a file input) and passes the name and content here;
// the service never touches the path, so it cannot read a file the user did
// not choose.
func (s *Service) Read(name, text string) (ReadResult, error) {
	if len(text) > maxFileBytes {
		return ReadResult{}, errors.New("file is too large (over 8 MiB)")
	}
	if !looksText(text) {
		return ReadResult{}, errors.New("this is not a text file")
	}
	out := ReadResult{Name: baseName(name)}
	out.Text = strings.ToValidUTF8(text, "�")
	if n := strings.Count(out.Text, "\n"); n+1 > maxLines {
		lines := strings.SplitN(out.Text, "\n", maxLines+1)
		out.Text = strings.Join(lines[:maxLines], "\n")
		out.Note = "truncated"
	}
	return out, nil
}

// FilterResult is the masked text and what was masked.
type FilterResult struct {
	Masked string         `json:"masked"`
	Stats  map[string]int `json:"stats"`
	Total  int            `json:"total"`
}

// Filter masks text. off lists categories turned off in this window (a
// temporary override of the loaded defaults); extra lists exact strings the
// user asked to mask too ("mask this"). Nothing here changes the main
// configuration.
//
// The category/rule masking (a full scan of the file through every pattern,
// the slow part) is cached for the same text and the same off set, so adding
// a "mask this too" string reuses it and only replaces the extra strings — no
// rescan. The extra strings are applied to the already-masked text, so a
// string the categories already masked is simply no longer there to replace.
func (s *Service) Filter(text string, off []string, extra []string) (FilterResult, error) {
	offKey := offKey(off)
	if !s.cacheValid || s.cacheText != text || s.cacheOffKey != offKey {
		masked, stats, total := s.maskBase(text, off)
		s.cacheText, s.cacheOffKey = text, offKey
		s.cacheMasked, s.cacheStats, s.cacheTotal = masked, stats, total
		s.cacheValid = true
	}
	return s.withExtra(extra), nil
}

// maskBase runs the category/rule masking over the whole file (the slow part).
func (s *Service) maskBase(text string, off []string) (string, map[string]int, int) {
	cfg := mask.Config{Known: s.base.Known, Rules: s.base.Rules, Cats: map[string]bool{}}
	for _, c := range s.base.Cats {
		cfg.Cats[c.Cat] = c.On
	}
	offSet := map[string]bool{}
	for _, c := range off {
		offSet[c] = true
	}
	for c := range cfg.Cats {
		if offSet[c] {
			cfg.Cats[c] = false
		}
	}
	st := mask.Compile(cfg).New()
	var b strings.Builder
	b.Grow(len(text) + len(text)/8)
	lines := strings.Split(text, "\n")
	for i, ln := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(st.Line(ln))
	}
	return b.String(), st.Stats(), st.Total()
}

// withExtra applies the user's "mask this too" strings to the cached
// category-masked text, counting each one that still appears. This is a plain
// text replacement, no patterns and no rescan, so it is fast however large
// the file is. Longest strings first, so a string that contains another is
// replaced whole.
func (s *Service) withExtra(extra []string) FilterResult {
	stats := map[string]int{}
	for k, v := range s.cacheStats {
		stats[k] = v
	}
	total := s.cacheTotal
	masked := s.cacheMasked
	if len(extra) > 0 {
		list := append([]string(nil), extra...)
		sort.SliceStable(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
		hidden := 0
		for _, v := range list {
			if len(v) < 2 {
				continue
			}
			if strings.Contains(masked, v) {
				masked = strings.ReplaceAll(masked, v, mask.Hidden)
				hidden++
			}
		}
		if hidden > 0 {
			// counted under Secret, as the masking engine counts a hidden
			// string (mask.State.Line), so the total matches a full rescan
			stats[mask.Secret] += hidden
			total += hidden
		}
	}
	return FilterResult{Masked: masked, Stats: stats, Total: total}
}

// offKey turns the set of turned-off categories into a stable cache key.
func offKey(off []string) string {
	if len(off) == 0 {
		return ""
	}
	list := append([]string(nil), off...)
	sort.Strings(list)
	return strings.Join(list, ",")
}

// Save writes the masked text to a file the user picks. name is the
// suggested name (base.masked.ext). The file is written 0600.
func (s *Service) Save(name, masked string) (string, error) {
	if s.dlg.Save == nil {
		return "", errors.New("saving is not available")
	}
	path, err := s.dlg.Save(name)
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(masked), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// SaveName builds the suggested save name: base.masked.ext (config.txt ->
// config.masked.txt). A name with no extension gets ".masked" appended.
func SaveName(name string) string {
	name = baseName(name)
	if name == "" {
		return "filtered.masked.txt"
	}
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 { // no extension, or a dotfile like ".bashrc"
		return name + ".masked"
	}
	return name[:dot] + ".masked" + name[dot:]
}

// baseName strips any directory part the browser may include.
func baseName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSpace(name)
}

// looksText reports whether text is plausibly a text file: valid-ish UTF-8
// with no NUL bytes and few control characters. It rejects binaries so the
// window never shows a screen of garbage (and never masks one).
func looksText(text string) bool {
	if text == "" {
		return true
	}
	if strings.IndexByte(text, 0) >= 0 {
		return false
	}
	// sample the first 64 KiB
	s := text
	if len(s) > 64<<10 {
		s = s[:64<<10]
	}
	if !utf8.ValidString(s) {
		// allow a little invalid UTF-8 (odd byte), but not a lot
		bad := 0
		for i := 0; i < len(s); {
			r, n := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && n == 1 {
				bad++
			}
			i += n
		}
		if bad*20 > len(s) { // over 5% invalid
			return false
		}
	}
	ctrl := 0
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			ctrl++
		}
	}
	return ctrl*100 <= len([]rune(s)) // under 1% control chars
}
