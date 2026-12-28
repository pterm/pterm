package vttest

import (
	"fmt"
	"slices"
	"strings"
)

// diffContext is the number of unchanged lines shown around a change.
const diffContext = 3

// maxDiffCells caps the line-matching table. Above it, Diff falls back to
// replacing every line, which is still correct and keeps huge outputs cheap.
const maxDiffCells = 4 << 20

type opKind byte

const (
	opEqual  opKind = ' '
	opDelete opKind = '-'
	opInsert opKind = '+'
)

type diffOp struct {
	kind opKind
	line string
}

// Diff returns a unified diff from want to got in their [Visible] form, with
// three lines of context, or "" when they are equal. Trailing spaces on
// changed lines are shown as · so a whitespace-only change stays visible.
func Diff(want, got string) string {
	if want == got {
		return ""
	}

	ops := diffLines(strings.Split(Visible(want), "\n"), strings.Split(Visible(got), "\n"))

	var b strings.Builder

	for _, h := range hunks(ops) {
		writeHunk(&b, ops, h)
	}

	return b.String()
}

// diffLines aligns two line slices through their longest common subsequence.
func diffLines(a, b []string) []diffOp {
	// Common prefix and suffix need no table, which keeps typical golden
	// diffs (a few changed lines in a long file) linear.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}

	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}

	ops := make([]diffOp, 0, len(a)+len(b))
	for _, l := range a[:pre] {
		ops = append(ops, diffOp{opEqual, l})
	}

	ops = append(ops, lcs(a[pre:len(a)-suf], b[pre:len(b)-suf])...)
	for _, l := range a[len(a)-suf:] {
		ops = append(ops, diffOp{opEqual, l})
	}

	return ops
}

func lcs(a, b []string) []diffOp {
	ops := make([]diffOp, 0, len(a)+len(b))

	if len(a)*len(b) > maxDiffCells {
		for _, l := range a {
			ops = append(ops, diffOp{opDelete, l})
		}

		for _, l := range b {
			ops = append(ops, diffOp{opInsert, l})
		}

		return ops
	}

	// n[i][j] is the length of the common subsequence of a[i:] and b[j:].
	w := len(b) + 1
	n := make([]int, (len(a)+1)*w)

	for i, ai := range slices.Backward(a) {
		for j, bj := range slices.Backward(b) {
			if ai == bj {
				n[i*w+j] = n[(i+1)*w+j+1] + 1
			} else {
				n[i*w+j] = max(n[(i+1)*w+j], n[i*w+j+1])
			}
		}
	}

	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{opEqual, a[i]})
			i++
			j++

		case n[(i+1)*w+j] >= n[i*w+j+1]:
			ops = append(ops, diffOp{opDelete, a[i]})
			i++
		default:
			ops = append(ops, diffOp{opInsert, b[j]})
			j++
		}
	}

	for ; i < len(a); i++ {
		ops = append(ops, diffOp{opDelete, a[i]})
	}

	for ; j < len(b); j++ {
		ops = append(ops, diffOp{opInsert, b[j]})
	}

	return ops
}

// hunk is a half-open range of ops that is printed as one @@ block.
type hunk struct{ start, end int }

func hunks(ops []diffOp) []hunk {
	var hs []hunk

	for i, op := range ops {
		if op.kind == opEqual {
			continue
		}

		start := max(i-diffContext, 0)
		end := min(i+1+diffContext, len(ops))

		if len(hs) > 0 && start <= hs[len(hs)-1].end {
			hs[len(hs)-1].end = end
			continue
		}

		hs = append(hs, hunk{start, end})
	}

	return hs
}

func writeHunk(b *strings.Builder, ops []diffOp, h hunk) {
	// Line numbers in the header are 1-based positions in want and got.
	wantLine, gotLine := 1, 1

	for _, op := range ops[:h.start] {
		if op.kind != opInsert {
			wantLine++
		}

		if op.kind != opDelete {
			gotLine++
		}
	}

	wantCount, gotCount := 0, 0

	for _, op := range ops[h.start:h.end] {
		if op.kind != opInsert {
			wantCount++
		}

		if op.kind != opDelete {
			gotCount++
		}
	}

	fmt.Fprintf(b, "@@ -%s +%s @@\n", hunkRange(wantLine, wantCount), hunkRange(gotLine, gotCount))

	for _, op := range ops[h.start:h.end] {
		line := op.line
		if op.kind != opEqual {
			trimmed := strings.TrimRight(line, " ")
			line = trimmed + strings.Repeat("·", len(line)-len(trimmed))
		}

		b.WriteByte(byte(op.kind))
		b.WriteString(line)
		b.WriteByte('\n')
	}
}

func hunkRange(line, count int) string {
	switch count {
	case 0:
		return fmt.Sprintf("%d,0", line-1)
	case 1:
		return fmt.Sprint(line)
	default:
		return fmt.Sprintf("%d,%d", line, count)
	}
}
