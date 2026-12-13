package layout

import (
	"fmt"
	"regexp"
	"strings"
)

// Styled test input. The sequences are spelled out so a reader sees exactly
// which bytes a test feeds in.
const (
	red   = "\x1b[31m"
	bold  = "\x1b[1m"
	faint = "\x1b[2m"
	reset = "\x1b[0m"
)

func link(uri, text string) string {
	return "\x1b]8;;" + uri + "\x1b\\" + text + linkClose
}

var (
	sgrPattern  = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)
	linkPattern = regexp.MustCompile(`\x1b\]8;[^;\a\x1b\n]*;([^\a\x1b\n]*)(?:\a|\x1b\\)`)
)

// unbalanced returns an error if line leaves a style or a hyperlink open. It
// parses SGR parameters on its own, so it does not share bugs with style.
func unbalanced(line string) error {
	type event struct {
		at   int
		open bool
		link bool
	}

	sgrs := sgrPattern.FindAllStringSubmatchIndex(line, -1)
	links := linkPattern.FindAllStringSubmatchIndex(line, -1)
	events := make([]event, 0, len(sgrs)+len(links))

	for _, m := range sgrs {
		events = append(events, event{at: m[0], open: sgrOpens(line[m[2]:m[3]])})
	}

	for _, m := range links {
		events = append(events, event{at: m[0], open: m[3] > m[2], link: true})
	}

	lastStyle, lastLink := -1, -1
	styleOpen, linkOpen := false, false

	for _, e := range events {
		switch {
		case e.link && e.at > lastLink:
			lastLink, linkOpen = e.at, e.open
		case !e.link && e.at > lastStyle:
			lastStyle, styleOpen = e.at, e.open
		}
	}

	if styleOpen || linkOpen {
		return fmt.Errorf("style open: %v, link open: %v", styleOpen, linkOpen)
	}

	return nil
}

// sgrOpens reports whether an SGR sequence with these parameters leaves any
// attribute set.
func sgrOpens(params string) bool {
	fields := strings.Split(params, ";")
	lastReset := false

	for i := 0; i < len(fields); i++ {
		f := fields[i]
		lastReset = strings.Trim(f, "0") == ""

		if f == "38" || f == "48" || f == "58" {
			lastReset = false

			if i+1 < len(fields) {
				switch fields[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				default:
					i++
				}
			}
		}
	}

	return !lastReset
}

// nonSpace returns the text of s without escape sequences, spaces and
// newlines.
func nonSpace(s string) string {
	return strings.NewReplacer(" ", "", "\n", "").Replace(Strip(s))
}

// opened returns the sequences that restore st.
func opened(st *style) string {
	var b strings.Builder

	b.WriteString(st.link)
	st.writeSGR(&b)

	return b.String()
}

// gradient returns n characters, each in a truecolor foreground of its own
// and with nothing closed in between, as a color gradient is written.
func gradient(n int) string {
	var b strings.Builder

	for i := range n {
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%c", i%256, i/256%256, 255-i%256, 'a'+rune(i%26))
	}

	b.WriteString(reset)

	return b.String()
}
