// Package fuzzy ranks texts by how well a short pattern matches them, the
// way the filter of a select finds its options.
//
// A pattern matches a text when its characters appear in the text in the
// same order, not necessarily next to each other: "uswe" matches
// "us-west-2". Letter case does not matter, and neither does it for
// letters outside ASCII: "ÄRGER" matches "ärger". Unicode is not
// normalized, so a precomposed character and its decomposed form do not
// match each other: "é" as one code point does not match "e" followed by
// a combining acute accent, nor the other way round.
//
// Among the texts that match, the score prefers a match that starts the
// text, a match at the start of a word or of a camelCase hump, and runs of
// consecutive characters, and it punishes gaps. The scoring follows the
// algorithm of fzf: a dynamic program over pattern and text that finds the
// best placement, not only the first one.
package fuzzy

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

// The points of a score. A matched character is worth scoreMatch; where it
// stands adds a bonus, and a gap in front of it costs gapStart for its
// first skipped character and gapExtension for each further one.
const (
	scoreMatch   = 16
	gapStart     = -3
	gapExtension = -1

	// bonusBoundary is for a character that starts a word: after a space,
	// a slash, a dash or other punctuation.
	bonusBoundary = scoreMatch / 2

	// bonusPrefix is for the first character of the text, so that a prefix
	// wins over the start of a later word.
	bonusPrefix = bonusBoundary + 2

	// bonusNonWord is for a matched punctuation character itself.
	bonusNonWord = scoreMatch / 2

	// bonusCamel is for an upper case letter after a lower case one, and
	// for a digit after a letter.
	bonusCamel = bonusBoundary + gapExtension

	// bonusConsecutive is the least a character gets that directly follows
	// the character matched before it. It makes up for the gap that a run
	// avoids, so a run beats the same characters spread out.
	bonusConsecutive = -(gapStart + gapExtension)

	// firstMultiplier weighs the bonus of the first character of the
	// pattern: where a match starts says the most about it.
	firstMultiplier = 2
)

// noScore marks a cell of the dynamic program that no placement reaches.
const noScore = -1 << 30

// class is the kind of a character, for the bonus of its successor.
type class uint8

const (
	classNonWord class = iota
	classLower
	classUpper
	classLetter
	classDigit
)

func classOf(r rune) class {
	switch {
	case r >= 'a' && r <= 'z':
		return classLower
	case r >= 'A' && r <= 'Z':
		return classUpper
	case r >= '0' && r <= '9':
		return classDigit
	case r < utf8.RuneSelf:
		return classNonWord
	case unicode.IsLower(r):
		return classLower
	case unicode.IsUpper(r):
		return classUpper
	case unicode.IsLetter(r), unicode.IsMark(r):
		return classLetter
	case unicode.IsDigit(r):
		return classDigit
	}

	return classNonWord
}

// bonusOf returns the bonus of a character of class cur that follows one
// of class prev.
func bonusOf(prev, cur class) int {
	switch {
	case cur == classNonWord:
		return bonusNonWord
	case prev == classNonWord:
		return bonusBoundary
	case prev == classLower && cur == classUpper,
		prev != classDigit && cur == classDigit:
		return bonusCamel
	}

	return 0
}

// fold returns the form of r that a match compares: the same for upper and
// lower case.
func fold(r rune) rune {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}

		return r
	}

	return unicode.ToLower(unicode.ToUpper(r))
}

// A Matcher matches one pattern against texts. It keeps buffers between
// calls, so one Matcher is used by one goroutine at a time.
//
// The zero Matcher has the empty pattern, which matches every text with
// the score 0.
type Matcher struct {
	pattern []rune

	// The text being matched: its characters folded, the byte offset of
	// each, and the bonus of each.
	text    []rune
	offsets []int
	bonus   []int

	// Rows of the dynamic program for Score.
	prev, cur, prevRun, curRun []int
}

// NewMatcher returns a matcher for pattern.
func NewMatcher(pattern string) *Matcher {
	m := &Matcher{}
	for _, r := range pattern {
		m.pattern = append(m.pattern, fold(r))
	}

	return m
}

// Empty reports whether the pattern is empty and so matches every text.
func (m *Matcher) Empty() bool {
	return len(m.pattern) == 0
}

// Score reports whether the pattern matches text and with which score. A
// higher score is a better match. The empty pattern matches with 0.
func (m *Matcher) Score(text string) (score int, ok bool) {
	from, to, ok := m.load(text)
	if !ok {
		return 0, false
	}

	if len(m.pattern) == 0 {
		return 0, true
	}

	n := to - from
	m.prev, m.cur = grow(m.prev, n), grow(m.cur, n)
	m.prevRun, m.curRun = grow(m.prevRun, n), grow(m.curRun, n)

	m.first(from, to, m.prev, m.prevRun)

	for i := 1; i < len(m.pattern); i++ {
		m.row(i, from, to, m.prev, m.prevRun, m.cur, m.curRun, nil)
		m.prev, m.cur = m.cur, m.prev
		m.prevRun, m.curRun = m.curRun, m.prevRun
	}

	return best(m.prev), true
}

// maxCells caps the table that Match keeps for the way back, in cells of
// pattern times text: 4 Mi cells of 4 bytes. A longer pair, such as a
// pasted paragraph against a long label, gets the leftmost placement.
const maxCells = 1 << 22

// Match is [Matcher.Score] that also returns the byte offsets in text of
// the matched characters, in order, one per character of the pattern. The
// empty pattern matches with no positions.
//
// The positions are those of the placement with the best score. Where
// pattern and text together are very long, they are the leftmost
// placement instead, and the score is still that of the best one.
func (m *Matcher) Match(text string) (score int, positions []int, ok bool) {
	from, to, ok := m.load(text)
	if !ok {
		return 0, nil, false
	}

	if len(m.pattern) == 0 {
		return 0, nil, true
	}

	n, rows := to-from, len(m.pattern)

	if n*rows > maxCells {
		score, _ = m.Score(text)

		return score, m.leftmost(), true
	}

	// The column each character came from is kept for the way back; the
	// scores need only the row before.
	back := make([]int32, rows*n)
	prev, cur := make([]int, n), make([]int, n)
	prevRun, curRun := make([]int, n), make([]int, n)
	col := make([]int, n)

	m.first(from, to, prev, prevRun)

	for i := 1; i < rows; i++ {
		m.row(i, from, to, prev, prevRun, cur, curRun, col)

		for j, k := range col {
			back[i*n+j] = int32(k) //nolint:gosec // k is a column of a text that fits maxCells
		}

		prev, cur = cur, prev
		prevRun, curRun = curRun, prevRun
	}

	j := slices.Index(prev, best(prev))
	score = prev[j]

	positions = make([]int, rows)
	for i := rows - 1; i >= 0; i-- {
		positions[i] = m.offsets[from+j]
		if i > 0 {
			j = int(back[i*n+j])
		}
	}

	return score, positions, true
}

// leftmost returns the byte offsets of the first placement of the pattern
// in the text that load read.
func (m *Matcher) leftmost() []int {
	positions := make([]int, 0, len(m.pattern))

	for i, r := range m.text {
		if len(positions) < len(m.pattern) && r == m.pattern[len(positions)] {
			positions = append(positions, m.offsets[i])
		}
	}

	return positions
}

// load reads text into the buffers of m and returns the range of
// characters where a match can lie, from the first place the pattern can
// start to the last place it can end. It reports false when the pattern
// does not match at all.
func (m *Matcher) load(text string) (from, to int, ok bool) {
	m.text, m.offsets, m.bonus = m.text[:0], m.offsets[:0], m.bonus[:0]

	prev := classNonWord
	matched := 0
	first := -1

	for off, r := range text {
		f := fold(r)
		cur := classOf(r)

		b := bonusOf(prev, cur)
		if off == 0 && cur != classNonWord {
			b = bonusPrefix
		}

		if matched < len(m.pattern) && f == m.pattern[matched] {
			if matched == 0 {
				first = len(m.text)
			}

			matched++
		}

		m.text = append(m.text, f)
		m.offsets = append(m.offsets, off)
		m.bonus = append(m.bonus, b)
		prev = cur
	}

	if matched < len(m.pattern) {
		return 0, 0, false
	}

	if len(m.pattern) == 0 {
		return 0, 0, true
	}

	// The greedy pass found the last character of the pattern, so the
	// search back ends at an occurrence of it.
	to = len(m.text) - 1
	for m.text[to] != m.pattern[len(m.pattern)-1] {
		to--
	}

	return first, to + 1, true
}

// first fills the row of the first character of the pattern: score[j] is
// the score of a match that starts at character from+j, and run[j] the
// bonus of the run that starts there.
func (m *Matcher) first(from, to int, score, run []int) {
	p := m.pattern[0]

	for j := range to - from {
		if m.text[from+j] != p {
			score[j], run[j] = noScore, 0

			continue
		}

		b := m.bonus[from+j]
		score[j], run[j] = scoreMatch+b*firstMultiplier, b
	}
}

// row fills the row of pattern character i from the row before it. A
// character either continues the run of the one before, or follows it
// after a gap; row takes the better of the two. With back set, it records
// for each cell the column the character before was matched in.
func (m *Matcher) row(i, from, to int, prevScore, prevRun, score, run, back []int) {
	p := m.pattern[i]

	// gapped is the best score of the row before that ends two or more
	// columns to the left of j, with the cost of the gap to j; gappedAt
	// is its column.
	gapped, gappedAt := noScore, -1

	for j := range to - from {
		if j >= 2 {
			extended := gapped + gapExtension

			started := noScore
			if prevScore[j-2] > noScore {
				started = prevScore[j-2] + gapStart
			}

			if started >= extended {
				gapped, gappedAt = started, j-2
			} else {
				gapped = extended
			}
		}

		score[j], run[j] = noScore, 0

		if m.text[from+j] != p {
			continue
		}

		b := m.bonus[from+j]

		if gapped > noScore/2 {
			score[j], run[j] = gapped+scoreMatch+b, b
			if back != nil {
				back[j] = gappedAt
			}
		}

		if j == 0 || prevScore[j-1] <= noScore/2 {
			continue
		}

		// A run keeps the bonus of its first character, unless a later
		// one starts a word.
		chunk := prevRun[j-1]
		if b >= bonusBoundary && b > chunk {
			chunk = b
		}

		consecutive := prevScore[j-1] + scoreMatch + max(chunk, bonusConsecutive, b)
		if consecutive >= score[j] {
			score[j], run[j] = consecutive, chunk
			if back != nil {
				back[j] = j - 1
			}
		}
	}
}

// best returns the highest score of a row.
func best(row []int) int {
	return slices.Max(row)
}

// grow returns s with length n, reusing its array where it is big enough.
func grow(s []int, n int) []int {
	if cap(s) >= n {
		return s[:n]
	}

	return make([]int, n)
}

// Filter returns the indices of the n texts that pattern matches, the best
// match first. Texts with the same score keep their order. The empty
// pattern matches every text, in order.
func Filter(pattern string, n int, text func(i int) string) []int {
	m := NewMatcher(pattern)

	if m.Empty() {
		all := make([]int, max(n, 0))
		for i := range all {
			all[i] = i
		}

		return all
	}

	type hit struct{ index, score int }

	var hits []hit

	for i := range n {
		if score, ok := m.Score(text(i)); ok {
			hits = append(hits, hit{i, score})
		}
	}

	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })

	indices := make([]int, len(hits))
	for i, h := range hits {
		indices[i] = h.index
	}

	return indices
}
