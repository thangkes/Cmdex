package webdex

import (
	"errors"
	"strings"
)

// DiffLine is one line of a comparison: "=" in both, "-" only in A, "+"
// only in B.
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// Diff is the line-by-line difference between two texts.
type Diff struct {
	Lines   []DiffLine `json:"lines"`
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Same    bool       `json:"same"`
	Rough   bool       `json:"rough"` // too different to line up: A then B
}

// MaxDiffLines is the most lines compared on each side.
const MaxDiffLines = 20000

// maxEdits bounds the work: past it the texts are shown one after the other.
const maxEdits = 2000

// Compare lines up a and b (Myers' algorithm).
func Compare(a, b string) (Diff, error) {
	x, y := lines(a), lines(b)
	if len(x) > MaxDiffLines || len(y) > MaxDiffLines {
		return Diff{}, errors.New("too long to compare (more than 20,000 lines)")
	}
	ops, ok := myers(x, y)
	d := Diff{}
	if !ok {
		d.Rough = true
		ops = nil
		for _, l := range x {
			ops = append(ops, DiffLine{"-", l})
		}
		for _, l := range y {
			ops = append(ops, DiffLine{"+", l})
		}
	}
	for _, o := range ops {
		switch o.Op {
		case "+":
			d.Added++
		case "-":
			d.Removed++
		}
	}
	d.Lines, d.Same = ops, d.Added == 0 && d.Removed == 0
	return d, nil
}

func lines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// myers returns the edit script, or false past maxEdits. Each round keeps
// only its diagonals (-d..d), so memory grows with the edits, not the size.
func myers(a, b []string) ([]DiffLine, bool) {
	n, m := len(a), len(b)
	max := n + m
	off := max + 1
	v := make([]int, 2*max+3)
	var trace [][]int // trace[d][d+k] = v[k] before round d
	for d := 0; d <= max; d++ {
		if d > maxEdits {
			return nil, false
		}
		snap := make([]int, 2*d+3)
		copy(snap, v[off-d-1:off+d+2])
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, a, b, d), true
			}
		}
	}
	return nil, false
}

func backtrack(trace [][]int, a, b []string, d int) []DiffLine {
	x, y := len(a), len(b)
	var rev []DiffLine
	for ; d > 0; d-- {
		t := trace[d]
		at := func(k int) int { return t[d+1+k] }
		k := x - y
		var pk int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
			rev = append(rev, DiffLine{"=", a[x]})
		}
		if x == px {
			y--
			rev = append(rev, DiffLine{"+", b[y]})
		} else {
			x--
			rev = append(rev, DiffLine{"-", a[x]})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, DiffLine{"=", a[x]})
	}
	out := make([]DiffLine, len(rev))
	for i, l := range rev {
		out[len(rev)-1-i] = l
	}
	return out
}
