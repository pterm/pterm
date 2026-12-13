package layout

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// fuzzSeeds covers each kind of input the package has to handle, so every
// fuzz target starts from the hard cases.
var fuzzSeeds = []string{
	"",
	"hello world",
	"the quick brown fox jumps over the lazy dog",
	"  indented   with   runs of spaces  ",
	"e\u0301te\u0301 cafe\u0301",
	"日本語のテキストを折り返す",
	"👩‍👩‍👧 family 👍🏽 thumbs",
	"❤️ love ❤ text",
	"🇩🇪🇫🇷🇮🇹",
	"╭──╮ █▓▒░",
	red + "styled text" + reset + " plain",
	red + "unclosed " + bold + "nested",
	"\x1b[38;5;0mblack\x1b[48;2;0;0;0m bg\x1b[0;1m bold",
	link("https://pterm.sh", "a link with words") + " after",
	"\x1b]8;;https://pterm.sh\aunterminated link",
	"\x1b]8;;http://x\r\x00evil\x1b\\c0 in link\x1b]8;;\x1b\\",
	"\x1b]8;id=\u009c;http://x\ac1 in link",
	"a\tb\tc\n\td",
	"line\r\nnext\rover",
	"malformed \x1b[12 csi",
	"unterminated \x1b]0;title",
	"lone esc\x1b",
	"\x1b \x1b(Bcharset",
	"\xff\xfe invalid utf-8 \xc3",
	"a" + reset + "\uFE0F orphan",
	"b" + red + "\u0301 mark",
	"\u0600prepend",
	"🇩\x1b🇪 lone indicators 🇩",
	"\u1100\x1b\u1161 jamo 가\u11A8 \u1100",
	"👩\u200d\x1b👧 joiner 👩\u200d",
	"क\u094d\x1bक virama क\u094d",
	"bidi \u202Eoverride\u202C and \u2066isolate\u2069",
	"multi\nline\n\ntext\n",
}

func addSeeds(f *testing.F, extra func(s string) []any) {
	f.Helper()

	for _, s := range fuzzSeeds {
		f.Add(extra(s)...)
	}
}

// overflowsAlone reports whether line holds a single grapheme cluster that
// is wider than width, which is the one case where Wrap may exceed width.
func overflowsAlone(r Ruler, line string, width int) bool {
	n, widest := 0, 0
	sc := r.scan(line)

	for t, ok := sc.next(); ok; t, ok = sc.next() {
		if !t.esc && t.width > 0 {
			n++
			widest = max(widest, t.width)
		}
	}

	return n == 1 && widest > width
}

// endsInLinker reports whether the text of line ends in a cluster that takes
// an Indic consonant written after it, as a consonant with a virama does.
// Lines do not guard against that join: ordinary Malayalam and Telugu words
// end this way, and a guard would put an escape sequence after each of them.
func endsInLinker(r Ruler, line string) bool {
	last := r.lastToken(Strip(line)).s

	return utf8.ValidString(last) && last != "" && merges(last, "क")
}

// joinsAcross reports whether parts hold text without escape sequences
// that joins a cluster beside it at a seam: the first or last cluster of a
// line, or one beside a space, where a function puts its padding, its
// gap or another block. The clusters that join are a lone mark or joiner,
// an unfinished cluster and a consonant with a virama; bytes that are not
// UTF-8 count anywhere. Plain text gets no guard, so such a cluster at a
// seam can join what the function puts there and change the width. The
// same cluster inside a word joins nothing new, so ordinary Devanagari
// keeps every invariant.
func joinsAcross(r Ruler, parts ...string) bool {
	return joinsAt(r, false, parts...)
}

// joinsAnywhere is [joinsAcross] for a function that may cut a line
// between any two clusters, as Truncate and the wrapping of a long word
// do: every cluster can end up at a seam.
func joinsAnywhere(r Ruler, parts ...string) bool {
	return joinsAt(r, true, parts...)
}

// joinsAt is [joinsAcross], and [joinsAnywhere] when anywhere is set.
func joinsAt(r Ruler, anywhere bool, parts ...string) bool {
	if hasEscape(parts...) {
		return false
	}

	joining := func(c string) bool {
		return joinsPrevious(c) || joinsNext(c) || merges(c, "क")
	}

	for _, p := range parts {
		if !utf8.ValidString(p) {
			return true
		}

		for line := range strings.SplitSeq(p, "\n") {
			var clusters []string

			sc := r.scan(line)
			for t, ok := sc.next(); ok; t, ok = sc.next() {
				clusters = append(clusters, t.s)
			}

			for i, c := range clusters {
				seam := anywhere || i == 0 || i == len(clusters)-1 ||
					clusters[i-1] == " " || clusters[i+1] == " "
				if seam && joining(c) {
					return true
				}
			}
		}
	}

	return false
}

func FuzzWrap(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, uint8(10), false, false} })
	f.Add("abc def", uint8(1), true, true)
	f.Add("日本 語", uint8(2), false, true)

	f.Fuzz(func(t *testing.T, s string, width uint8, collapse, eastAsian bool) {
		r := Ruler{EastAsian: eastAsian}
		w := int(width % 80)

		sp := KeepSpaces
		if collapse {
			sp = CollapseSpaces
		}

		out := r.Wrap(s, w, sp)
		if !hasEscape(s) && hasEscape(out) {
			t.Fatalf("Wrap(%q, %d, %d) = %q; plain input got an escape sequence", s, w, sp, out)
		}

		if w == 0 {
			if out != s {
				t.Fatalf("Wrap(%q, 0, %d) = %q; want input unchanged", s, sp, out)
			}

			return
		}

		for line := range strings.SplitSeq(out, "\n") {
			if lw := r.Width(line); lw > w && !overflowsAlone(r, line, w) {
				t.Fatalf("Wrap(%q, %d, %d) has line %q of width %d", s, w, sp, line, lw)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("Wrap(%q, %d, %d) has line %q: %v", s, w, sp, line, err)
			}
		}

		if got, want := nonSpace(out), nonSpace(s); got != want {
			t.Fatalf("Wrap(%q, %d, %d) = %q; text %q, want %q", s, w, sp, out, got, want)
		}
	})
}

func FuzzWrapPrefix(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, "• ", "  ", uint8(12), true} })
	f.Add("one two\n\nthree", faint+"│"+reset+" ", red+"│ ", uint8(6), false)
	f.Add("abc", "\u0600", "🇩", uint8(3), false)
	f.Add("aa bb", "> ", "> ", uint8(0), true)

	f.Fuzz(func(t *testing.T, s, first, rest string, width uint8, collapse bool) {
		var r Ruler

		w := int(width % 40)

		sp := KeepSpaces
		if collapse {
			sp = CollapseSpaces
		}

		out := r.WrapPrefix(s, w, sp, first, rest)
		lines := strings.Split(out, "\n")

		plain := !hasEscape(s, first, rest)
		if plain && hasEscape(out) {
			t.Fatalf("WrapPrefix(%q, %d, %d, %q, %q) = %q; plain input got an escape sequence", s, w, sp, first, rest, out)
		}

		if w == 0 && len(lines) != strings.Count(s, "\n")+1 {
			t.Fatalf("WrapPrefix(%q, 0, %d, %q, %q) = %q; %d lines, want those of the input", s, sp, first, rest, out, len(lines))
		}

		var text strings.Builder

		prefix := r.normalize(strings.ReplaceAll(first, "\n", " "), hasEscape(first))

		for _, line := range lines {
			// A line starts with its prefix, or is the prefix without
			// trailing spaces when it has no text.
			content, ok := strings.CutPrefix(line, prefix)
			if !ok {
				if line != TrimRight(prefix) {
					t.Fatalf("WrapPrefix(%q, %d, %d, %q, %q) has line %q without the prefix %q", s, w, sp, first, rest, line, prefix)
				}

				content = ""
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("WrapPrefix(%q, %d, %d, %q, %q) has line %q: %v", s, w, sp, first, rest, line, err)
			}

			room := max(w-r.Width(prefix), 1)
			if cw := r.Width(content); w > 0 && cw > room && !overflowsAlone(r, content, room) && !joinsAnywhere(r, s, first, rest) {
				t.Fatalf("WrapPrefix(%q, %d, %d, %q, %q) has line %q with %d columns of text; want at most %d", s, w, sp, first, rest, line, cw, room)
			}

			if lw := r.Width(line); lw != r.Width(prefix)+r.Width(content) && ok && !joinsAnywhere(r, s, first, rest) {
				t.Fatalf("WrapPrefix(%q, %d, %d, %q, %q) has line %q of width %d; prefix and text are %d and %d wide", s, w, sp, first, rest, line, lw, r.Width(prefix), r.Width(content))
			}

			text.WriteString(content)

			prefix = r.normalize(strings.ReplaceAll(rest, "\n", " "), hasEscape(rest))
		}

		if got, want := nonSpace(text.String()), nonSpace(s); got != want {
			t.Fatalf("WrapPrefix(%q, %d, %d, %q, %q) = %q; text %q, want %q", s, w, sp, first, rest, out, got, want)
		}
	})
}

func FuzzTruncate(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, "…", uint8(8), uint8(End), false} })
	f.Add("hello world", "...", uint8(2), uint8(Start), false)
	f.Add("日本語テキスト", red+"…"+reset, uint8(6), uint8(Center), true)

	f.Fuzz(func(t *testing.T, s, tail string, width, at uint8, eastAsian bool) {
		r := Ruler{EastAsian: eastAsian}
		w := int(width % 80)
		a := Align(at % 3)

		out := r.Truncate(s, w, tail, a)
		if !hasEscape(s, tail) && hasEscape(out) {
			t.Fatalf("Truncate(%q, %d, %q, %d) = %q; plain input got an escape sequence", s, w, tail, a, out)
		}

		if w == 0 {
			if out != s {
				t.Fatalf("Truncate(%q, 0, %q, %d) = %q; want input unchanged", s, tail, a, out)
			}

			return
		}

		in := strings.Split(s, "\n")
		lines := strings.Split(out, "\n")

		if len(lines) != len(in) {
			t.Fatalf("Truncate(%q, %d, %q, %d) = %q; %d lines, want %d", s, w, tail, a, out, len(lines), len(in))
		}

		for i, line := range lines {
			if lw := r.Width(line); lw > w && !joinsAnywhere(r, s, tail) {
				t.Fatalf("Truncate(%q, %d, %q, %d) has line %q of width %d", s, w, tail, a, line, lw)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("Truncate(%q, %d, %q, %d) has line %q: %v", s, w, tail, a, line, err)
			}

			if r.Width(in[i]) <= w && Strip(line) != Strip(in[i]) {
				t.Fatalf("Truncate(%q, %d, %q, %d) changed fitting line %q to %q", s, w, tail, a, in[i], line)
			}
		}
	})
}

func FuzzPad(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, uint8(12), uint8(Center), false} })

	f.Fuzz(func(t *testing.T, s string, width, at uint8, eastAsian bool) {
		r := Ruler{EastAsian: eastAsian}
		w := int(width % 80)
		a := Align(at % 3)

		out := r.Pad(s, w, a)
		if !hasEscape(s) && hasEscape(out) {
			t.Fatalf("Pad(%q, %d, %d) = %q; plain input got an escape sequence", s, w, a, out)
		}

		if w == 0 {
			if out != s {
				t.Fatalf("Pad(%q, 0, %d) = %q; want input unchanged", s, a, out)
			}

			return
		}

		lines := strings.Split(out, "\n")
		if want := strings.Count(s, "\n") + 1; len(lines) != want {
			t.Fatalf("Pad(%q, %d, %d) = %q; %d lines, want %d", s, w, a, out, len(lines), want)
		}

		// A line that is too wide is cut, which may happen between any two
		// clusters.
		joined := joinsAcross(r, s) || (r.Width(s) > w && joinsAnywhere(r, s))

		for _, line := range lines {
			if lw := r.Width(line); lw != w && !joined {
				t.Fatalf("Pad(%q, %d, %d) has line %q of width %d", s, w, a, line, lw)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("Pad(%q, %d, %d) has line %q: %v", s, w, a, line, err)
			}

			// Cells side by side keep their widths.
			if lw := r.Width(line + line); lw != 2*w && !endsInLinker(r, line) && !joined {
				t.Fatalf("Pad(%q, %d, %d) has line %q, which is %d wide twice in a row; want %d", s, w, a, line, lw, 2*w)
			}
		}
	})
}

func FuzzSlice(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, uint8(2), uint8(9)} })

	f.Fuzz(func(t *testing.T, s string, start, end uint8) {
		var r Ruler

		out := r.Slice(s, int(start), int(end))
		if !hasEscape(s) && hasEscape(out) {
			t.Fatalf("Slice(%q, %d, %d) = %q; plain input got an escape sequence", s, start, end, out)
		}

		for line := range strings.SplitSeq(out, "\n") {
			if lw := r.Width(line); lw > max(int(end)-int(start), 0) {
				t.Fatalf("Slice(%q, %d, %d) has line %q of width %d", s, start, end, line, lw)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("Slice(%q, %d, %d) has line %q: %v", s, start, end, line, err)
			}
		}
	})
}

// refRows counts rows with the truncation of displaywidth: every row takes
// the longest prefix that fits, or one cluster when nothing visible fits,
// plus the clusters of width 0 that follow.
func refRows(r Ruler, line string, width int) int {
	if width < 1 {
		return 1
	}

	opts := displaywidth.Options{EastAsianWidth: r.EastAsian}
	rows := 1

	for rest := line; ; rows++ {
		fit := opts.TruncateString(rest, width, "")
		if opts.String(fit) == 0 {
			g := opts.StringGraphemes(rest[len(fit):])
			if g.Next() {
				fit += g.Value()
			}
		}

		rest = rest[len(fit):]
		for g := opts.StringGraphemes(rest); g.Next() && g.Width() == 0; {
			rest = rest[len(g.Value()):]
		}

		if rest == "" {
			return rows
		}
	}
}

func FuzzRows(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, uint8(7), false} })
	f.Add("abcdefghi日", uint8(10), false)
	f.Add("日本", uint8(1), true)

	f.Fuzz(func(t *testing.T, s string, width uint8, eastAsian bool) {
		r := Ruler{EastAsian: eastAsian}
		w := int(width % 100)

		got := r.Rows(s, w)
		want := 0

		for line := range strings.SplitSeq(s, "\n") {
			plain := Strip(line)

			// Removing an escape sequence can join the clusters on either
			// side of it, which changes widths, and displaywidth groups a
			// stray byte with the cluster before it where this package
			// counts it as a column of its own. It also measures a cluster
			// that starts with a prepend mark by the mark alone. The
			// reference cannot model such lines.
			opts := displaywidth.Options{EastAsianWidth: eastAsian}
			if r.Width(plain) != r.Width(line) || !utf8.ValidString(line) || opts.String(plain) != r.Width(plain) {
				return
			}

			want += refRows(r, plain, w)
		}

		if got != want {
			t.Fatalf("Rows(%q, %d) = %d; want %d", s, w, got, want)
		}
	})
}

func FuzzSanitize(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, uint8(4)} })

	f.Fuzz(func(t *testing.T, s string, tab uint8) {
		var r Ruler

		out := r.Sanitize(s, int(tab%16))
		plain := Strip(out)

		if strings.IndexByte(plain, esc) >= 0 {
			t.Fatalf("Strip(Sanitize(%q)) = %q; contains ESC", s, plain)
		}

		if !utf8.ValidString(out) {
			t.Fatalf("Sanitize(%q) = %q; invalid UTF-8", s, out)
		}

		for _, c := range plain {
			if (c < 0x20 && c != '\n') || (c >= 0x7f && c < 0xa0) {
				t.Fatalf("Sanitize(%q) = %q; contains control %U", s, out, c)
			}

			if (c >= 0x202a && c <= 0x202e) || (c >= 0x2066 && c <= 0x2069) {
				t.Fatalf("Sanitize(%q) = %q; contains bidi control %U", s, out, c)
			}
		}

		for i := 0; i < len(out); {
			if out[i] != esc {
				i++

				continue
			}

			n := escapeLen(out[i:])

			seq := out[i : i+n]

			var st style
			if st.apply(seq) == seqOther {
				t.Fatalf("Sanitize(%q) = %q; keeps sequence %q", s, out, seq)
			}

			// Inside a sequence only its terminator may be a control.
			body := strings.TrimSuffix(strings.TrimSuffix(seq[1:], "\a"), "\x1b\\")
			for _, c := range body {
				if c < 0x20 || (c >= 0x7f && c < 0xa0) {
					t.Fatalf("Sanitize(%q) = %q; sequence %q contains control %U", s, out, seq, c)
				}
			}

			i += n
		}

		if got, want := strings.Count(out, "\n"), strings.Count(s, "\n"); got != want {
			t.Fatalf("Sanitize(%q) = %q; %d newlines, want %d", s, out, got, want)
		}

		if line := r.SanitizeLine(s, int(tab%16)); strings.Contains(line, "\n") {
			t.Fatalf("SanitizeLine(%q) = %q; contains a newline", s, line)
		}
	})
}

// unpictured returns s with every control picture turned back into its
// control character.
func unpictured(s string) string {
	pairs := make([]string, 0, 66)
	for c := range rune(0x20) {
		pairs = append(pairs, string(0x2400+c), string(c))
	}

	pairs = append(pairs, "\u2421", "\x7f")

	return strings.NewReplacer(pairs...).Replace(s)
}

func FuzzControlPictures(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, false} })
	f.Add("typed \x1b[2J\x1b]0;t\a\x7f\x00 input", true)
	f.Add(red+"kept"+reset+" \x1b]8;;http://x\revil\x1b\\", false)

	f.Fuzz(func(t *testing.T, s string, picture bool) {
		styles := KeepStyles
		if picture {
			styles = PictureStyles
		}

		out := ControlPictures(s, styles)

		for i := 0; i < len(out); i++ {
			c := out[i]
			if c == esc && !picture {
				// Only the sequences that sanitized text keeps stay.
				n := escapeLen(out[i:])
				if !safeStyle(out[i : i+n]) {
					t.Fatalf("ControlPictures(%q, %d) = %q; keeps sequence %q", s, styles, out, out[i:i+n])
				}

				i += n - 1

				continue
			}

			if (c < 0x20 && c != '\n') || c == 0x7f {
				t.Fatalf("ControlPictures(%q, %d) = %q; contains control %#x at byte %d", s, styles, out, c, i)
			}
		}

		// Nothing but the controls changes.
		if got, want := unpictured(out), unpictured(s); got != want {
			t.Fatalf("ControlPictures(%q, %d) = %q; text %q, want %q", s, styles, out, got, want)
		}

		if again := ControlPictures(out, styles); again != out {
			t.Fatalf("ControlPictures(%q, %d) = %q; a second pass changes it to %q", s, styles, out, again)
		}

		var r Ruler
		if clean := r.Sanitize(out, 8); picture && Strip(clean) != clean {
			t.Fatalf("Sanitize(ControlPictures(%q, PictureStyles)) = %q; contains an escape sequence", s, clean)
		}
	})
}

func FuzzFrame(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, "Title", uint8(0), uint8(1), uint8(0), false} })
	f.Add("hello", "a long title", uint8(9), uint8(2), uint8(1), true)

	f.Fuzz(func(t *testing.T, content, title string, width, padX, padY uint8, eastAsian bool) {
		r := Ruler{EastAsian: eastAsian}
		fr := Frame{
			Border:   rounded,
			Title:    title,
			PaddingX: int(padX % 4),
			PaddingY: int(padY % 3),
			Width:    int(width % 60),
		}

		// The upper half of padY turns the border style on, which keeps
		// the corpus of this target valid.
		if padY >= 128 {
			fr.BorderStyle = faint
		}

		out := r.Frame(content, fr)
		lines := strings.Split(out, "\n")

		want := r.Width(lines[0])
		if fr.Width >= 2*r.Width("│") {
			want = fr.Width
		}

		for _, line := range lines {
			if lw := r.Width(line); lw != want && !joinsAnywhere(r, content, title) {
				t.Fatalf("Frame(%q, %+v) has line %q of width %d; want %d", content, fr, line, lw, want)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("Frame(%q, %+v) has line %q: %v", content, fr, line, err)
			}
		}
	})
}

func FuzzJoin(f *testing.F) {
	addSeeds(f, func(s string) []any { return []any{s, "x\ny\nz", uint8(1), uint8(Center)} })

	f.Fuzz(func(t *testing.T, a, b string, gap, at uint8) {
		var r Ruler

		g := int(gap % 5)
		al := Align(at % 3)

		out := r.JoinHorizontal(al, g, a, b)
		lines := strings.Split(out, "\n")

		plain := !hasEscape(a, b)
		if plain && hasEscape(out) {
			t.Fatalf("JoinHorizontal(%d, %d, %q, %q) = %q; plain input got an escape sequence", al, g, a, b, out)
		}

		if want := max(strings.Count(a, "\n"), strings.Count(b, "\n")) + 1; len(lines) != want {
			t.Fatalf("JoinHorizontal(%d, %d, %q, %q) = %q; %d lines, want %d", al, g, a, b, out, len(lines), want)
		}

		// Blocks of one line each keep their widths side by side. The
		// padding after the first block is left out when nothing is left
		// of the second.
		if len(lines) == 1 && !joinsAcross(r, a, b) {
			want := r.Width(a)
			if r.normalize(b, !plain) != "" {
				want += g + r.Width(b)
			}

			if lw := r.Width(out); lw != want {
				t.Fatalf("JoinHorizontal(%d, %d, %q, %q) = %q of width %d; want %d", al, g, a, b, out, lw, want)
			}
		}

		limit := r.Width(a) + g + r.Width(b)
		for _, line := range lines {
			if lw := r.Width(line); lw > limit {
				t.Fatalf("JoinHorizontal(%d, %d, %q, %q) has line %q of width %d", al, g, a, b, line, lw)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("JoinHorizontal(%d, %d, %q, %q) has line %q: %v", al, g, a, b, line, err)
			}
		}

		out = r.JoinVertical(al, a, b)
		for line := range strings.SplitSeq(out, "\n") {
			if lw := r.Width(line); lw > max(r.Width(a), r.Width(b)) && !joinsAcross(r, a, b) {
				t.Fatalf("JoinVertical(%d, %q, %q) has line %q of width %d", al, a, b, line, lw)
			}

			if err := unbalanced(line); err != nil {
				t.Fatalf("JoinVertical(%d, %q, %q) has line %q: %v", al, a, b, line, err)
			}
		}
	})
}

// Only a joining cluster at a seam exempts text from the width checks of
// the fuzz targets: a virama inside a word does not.
func TestJoinsAcross(t *testing.T) {
	var r Ruler

	tests := []struct {
		s            string
		at, anywhere bool
	}{
		{"नमस्ते दुनिया", false, false},
		{"नमस्abc", false, true},
		{"नमस्", true, true},
		{"́abc", true, true},
		{"abc", false, false},
		{"\xff", true, true},
	}

	for _, tt := range tests {
		if got := joinsAcross(r, tt.s); got != tt.at {
			t.Errorf("joinsAcross(%q) = %t; want %t", tt.s, got, tt.at)
		}

		if got := joinsAnywhere(r, tt.s); got != tt.anywhere {
			t.Errorf("joinsAnywhere(%q) = %t; want %t", tt.s, got, tt.anywhere)
		}
	}
}
