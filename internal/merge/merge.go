// Package merge provides a deterministic three-way text merge (base, left,
// right) used by the sync daemon when two nodes have diverged on the same file.
// It auto-merges non-overlapping edits and reports conflicts when both sides
// changed the same region differently.
package merge

import (
	"sort"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
)

// ConflictInfo describes a region where left and right disagree.
type ConflictInfo struct {
	Line  int    `json:"line"`  // 1-based base line
	Base  string `json:"base"`  // original base line
	Left  string `json:"left"`  // left's value (or "" if deleted)
	Right string `json:"right"` // right's value (or "" if deleted)
}

type hunk struct {
	start    int      // 1-based base line where the edit starts
	len      int      // number of base lines consumed (0 for pure insertion)
	newLines []string // replacement lines (empty for deletion)
}

// Merge3 merges three texts. It returns the merged content, a list of
// conflicts (empty when the merge is clean), and an error.
func Merge3(base, left, right string) (string, []ConflictInfo, error) {
	baseLines := lines(base)
	leftLines := lines(left)
	rightLines := lines(right)

	lhunks := buildHunks(baseLines, leftLines)
	rhunks := buildHunks(baseLines, rightLines)

	lops := computeOps(baseLines, lhunks)
	rops := computeOps(baseLines, rhunks)

	// Per-gap insertions. Gap g (1..n+1) is the position before base line g.
	// Pure insert hunks with start==g land in gapIns[g]. Extra lines produced
	// by a length-increasing replace (newLines longer than the consumed span)
	// land in the gap after the consumed span.
	n := len(baseLines)
	gapIns := make(map[int][]string)
	add := func(gap int, sl []string) {
		if len(sl) == 0 {
			return
		}
		gapIns[gap] = append(gapIns[gap], sl...)
	}
	for _, h := range lhunks {
		if h.len == 0 {
			add(h.start, h.newLines)
		} else if len(h.newLines) > h.len {
			add(h.start+h.len, h.newLines[h.len:])
		}
	}
	for _, h := range rhunks {
		if h.len == 0 {
			add(h.start, h.newLines)
		} else if len(h.newLines) > h.len {
			add(h.start+h.len, h.newLines[h.len:]...)
		}
	}

	var out []string
	var conflicts []ConflictInfo
	for p := 1; p <= n; p++ {
		out = append(out, gapIns[p]...)
		l := lops[p-1]
		r := rops[p-1]
		if l.active && r.active {
			if l.removed != r.removed || l.value != r.value {
				conflicts = append(conflicts, ConflictInfo{
					Line:  p,
					Base:  baseLines[p-1],
					Left:  l.value,
					Right: r.value,
				})
				// Emit the base line as a placeholder; the caller resolves it.
				out = append(out, baseLines[p-1])
				continue
			}
			if !l.removed {
				out = append(out, l.value)
			}
			continue
		}
		if l.active {
			if !l.removed {
				out = append(out, l.value)
			}
			continue
		}
		if r.active {
			if !r.removed {
				out = append(out, r.value)
			}
			continue
		}
		out = append(out, baseLines[p-1])
	}
	out = append(out, gapIns[n+1]...)
	return strings.Join(out, "\n"), conflicts, nil
}

type lineOp struct {
	value   string
	removed bool
	active  bool
}

// buildHunks converts difflib opcodes between a and b into a list of hunks
// referenced against the base (a).
func buildHunks(base, other []string) []hunk {
	m := difflib.NewMatcher(base, other)
	var hunks []hunk
	for _, op := range m.GetOpCodes() {
		switch op.Tag {
		case 'r': // replace: a[I1:I2] -> b[J1:J2]
			hunks = append(hunks, hunk{start: op.I1 + 1, len: op.I2 - op.I1, newLines: other[op.J1:op.J2]})
		case 'd': // delete: a[I1:I2] removed
			hunks = append(hunks, hunk{start: op.I1 + 1, len: op.I2 - op.I1, newLines: nil})
		case 'i': // insert: b[J1:J2] at a[I1]
			hunks = append(hunks, hunk{start: op.I1 + 1, len: 0, newLines: other[op.J1:op.J2]})
		case 'e': // equal: nothing
		}
	}
	return hunks
}

// computeOps returns, for each base line p (1-based), the operation the side
// applies to that line: KEEP (base value), REPLACE(value), or DELETE.
func computeOps(base []string, hunks []hunk) []lineOp {
	n := len(base)
	ops := make([]lineOp, n)
	for p := 1; p <= n; p++ {
		for _, h := range hunks {
			if h.len > 0 && h.start <= p && p < h.start+h.len {
				off := p - h.start
				if len(h.newLines) > off {
					ops[p-1] = lineOp{value: h.newLines[off], removed: false, active: true}
				} else {
					ops[p-1] = lineOp{removed: true, active: true}
				}
				break
			}
		}
		if !ops[p-1].active {
			ops[p-1] = lineOp{value: base[p-1], removed: false, active: false}
		}
	}
	return ops
}

// lines splits s into lines preserving trailing-newline structure.
func lines(s string) []string {
	if s == "" {
		return []string{""}
	}
	return strings.Split(s, "\n")
}

// SortConflicts orders conflicts by line for deterministic output.
func SortConflicts(cs []ConflictInfo) {
	sort.SliceStable(cs, func(i, j int) bool {
		return cs[i].Line < cs[j].Line
	})
}
