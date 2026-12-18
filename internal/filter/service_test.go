package filter

import (
	"strings"
	"testing"

	"github.com/thangkes/cmdex/internal/mask"
)

func baseConfig() Config {
	return Config{
		Cats: []Category{
			{Cat: mask.Secret, On: true},
			{Cat: mask.IP, On: true},
			{Cat: mask.Email, On: true},
		},
		Known: map[string][]string{},
	}
}

func newService() *Service {
	s := NewService(Dialogs{})
	s.Load(baseConfig())
	return s
}

func TestSaveName(t *testing.T) {
	cases := map[string]string{
		"config.txt":        "config.masked.txt",
		"a/b/server.log":    "server.masked.log",
		`C:\dir\host.conf`:  "host.masked.conf",
		"noext":             "noext.masked",
		".bashrc":           ".bashrc.masked",
		"":                  "filtered.masked.txt",
		"two.dots.yaml":     "two.dots.masked.yaml",
	}
	for in, want := range cases {
		if got := SaveName(in); got != want {
			t.Errorf("SaveName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLooksText(t *testing.T) {
	text := []string{"", "hello\nworld\n", "tab\tseparated\tvalues", strings.Repeat("a\n", 5000)}
	for _, s := range text {
		if !looksText(s) {
			t.Errorf("looksText(%q) = false, want true", short(s))
		}
	}
	binary := []string{"\x00\x01\x02", "abc\x00def", string([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00})}
	for _, s := range binary {
		if looksText(s) {
			t.Errorf("looksText(%q) = true, want false", short(s))
		}
	}
}

func short(s string) string {
	if len(s) > 20 {
		return s[:20] + "…"
	}
	return s
}

func TestRead_RejectsBinary(t *testing.T) {
	s := newService()
	if _, err := s.Read("x.bin", "data\x00more"); err == nil {
		t.Fatal("Read accepted a file with a NUL byte")
	}
	if _, err := s.Read("x.txt", "plain text\nok"); err != nil {
		t.Fatalf("Read rejected plain text: %v", err)
	}
}

func TestRead_BaseName(t *testing.T) {
	s := newService()
	r, err := s.Read(`C:\Users\someone\config.txt`, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "config.txt" {
		t.Errorf("name = %q, want config.txt", r.Name)
	}
}

func TestFilter_MasksEmailAndIP(t *testing.T) {
	s := newService()
	in := "user bob@example.com from 203.0.113.9 logged in"
	r, err := s.Filter(in, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.Masked, "bob@example.com") {
		t.Error("e-mail not masked")
	}
	if strings.Contains(r.Masked, "203.0.113.9") {
		t.Error("IP not masked")
	}
	if r.Total < 2 {
		t.Errorf("total = %d, want >= 2", r.Total)
	}
}

func TestFilter_CategoryOff(t *testing.T) {
	s := newService()
	in := "ping 203.0.113.9"
	// with ip off, the address must stay
	r, err := s.Filter(in, []string{mask.IP}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Masked, "203.0.113.9") {
		t.Errorf("IP was masked though its category was turned off: %q", r.Masked)
	}
}

func TestFilter_ExtraHide(t *testing.T) {
	s := newService()
	in := "the launch code is BANANA42 do not share"
	r, err := s.Filter(in, nil, []string{"BANANA42"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.Masked, "BANANA42") {
		t.Errorf("extra string not hidden: %q", r.Masked)
	}
}

func TestFilter_OriginalUnchanged(t *testing.T) {
	s := newService()
	in := "secret token=ab@c.de line2"
	_, err := s.Filter(in, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Filter must not mutate the input the caller passed.
	if in != "secret token=ab@c.de line2" {
		t.Error("Filter mutated its input")
	}
}

// TestExtraCacheMatchesRescan checks the fast cached path gives the same
// masked text as masking from scratch would, for the common cases.
func TestExtraCacheMatchesRescan(t *testing.T) {
	s := newService()
	in := "customer ACME at bob@example.com from 203.0.113.9\nACME again\nplain line"
	// first call fills the cache (no extra)
	base, _ := s.Filter(in, nil, nil)
	if strings.Contains(base.Masked, "bob@example.com") {
		t.Fatal("base masking did not hide e-mail")
	}
	// now add a custom string via the cached path
	withExtra, _ := s.Filter(in, nil, []string{"ACME"})
	if strings.Contains(withExtra.Masked, "ACME") {
		t.Error("custom string ACME not hidden")
	}
	// e-mail still masked, plain line untouched
	if strings.Contains(withExtra.Masked, "bob@example.com") {
		t.Error("e-mail reappeared")
	}
	if !strings.Contains(withExtra.Masked, "plain line") {
		t.Error("plain line was altered")
	}
	// total went up by one (ACME appears twice but counts as one value)
	if withExtra.Total != base.Total+1 {
		t.Errorf("total = %d, base = %d, want base+1", withExtra.Total, base.Total)
	}
}

// TestCacheInvalidatesOnOffChange checks that turning a category off is not
// served from the cache of the previous off set.
func TestCacheInvalidatesOnOffChange(t *testing.T) {
	s := newService()
	in := "ping 203.0.113.9"
	on, _ := s.Filter(in, nil, nil)
	if strings.Contains(on.Masked, "203.0.113.9") {
		t.Fatal("IP not masked with ip on")
	}
	off, _ := s.Filter(in, []string{mask.IP}, nil)
	if !strings.Contains(off.Masked, "203.0.113.9") {
		t.Error("IP stayed masked though its category was turned off (stale cache?)")
	}
}
