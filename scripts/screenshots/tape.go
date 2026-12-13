package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// keyStep is one write to the terminal, made after a delay.
type keyStep struct {
	delay time.Duration
	input string
}

// typingDelay is the pause before each key, the default typing speed of VHS.
const typingDelay = 50 * time.Millisecond

// csiKeys are the keys that a terminal sends as a CSI sequence: the final
// byte for the cursor keys, the number before "~" for the others. With a
// modifier they become "ESC [ 1 ; m <final>" and "ESC [ n ; m ~".
var csiKeys = map[string]string{
	"Up": "A", "Down": "B", "Right": "C", "Left": "D", "Home": "H", "End": "F",
	"Insert": "2~", "Delete": "3~", "PageUp": "5~", "PageDown": "6~",
	"F5": "15~", "F6": "17~", "F7": "18~", "F8": "19~", "F9": "20~", "F10": "21~", "F11": "23~", "F12": "24~",
}

// plainKeys are the keys that a terminal sends as one byte.
var plainKeys = map[string]string{
	"Enter": "\r", "Tab": "\t", "Space": " ", "Backspace": "\x7f", "Escape": "\x1b",
}

// keyInput returns what a terminal sends for a key name of a tape, as xterm
// sends it: a named key, F1 to F20, or a single character, each with any of
// the modifiers Ctrl+, Alt+ and Shift+ in front.
func keyInput(name string) (string, bool) {
	var ctrl, alt, shift bool

	key := name

	for {
		mod, rest, ok := strings.Cut(key, "+")
		if !ok || rest == "" {
			break
		}

		switch mod {
		case "Ctrl":
			ctrl = true
		case "Alt":
			alt = true
		case "Shift":
			shift = true
		default:
			return "", false
		}

		key = rest
	}

	// xterm's modifier parameter: 1 plus 1 for Shift, 2 for Alt, 4 for Ctrl.
	param := 1
	if shift {
		param++
	}

	if alt {
		param += 2
	}

	if ctrl {
		param += 4
	}

	// F13 to F20 are Shift with F1 to F8, as xterm numbers them.
	if f, ok := strings.CutPrefix(key, "F"); ok {
		if n, err := strconv.Atoi(f); err == nil && n >= 13 && n <= 20 {
			key = "F" + strconv.Itoa(n-12)
			param++
		}
	}

	switch key {
	case "F1", "F2", "F3", "F4":
		final := string(rune('P' + key[1] - '1'))
		if param == 1 {
			return "\x1bO" + final, true
		}

		return "\x1b[1;" + strconv.Itoa(param) + final, true
	}

	if seq, ok := csiKeys[key]; ok {
		number, final := "1", seq
		if n, ok := strings.CutSuffix(seq, "~"); ok {
			number, final = n, "~"
		}

		if param == 1 {
			if final == "~" {
				return "\x1b[" + number + "~", true
			}

			return "\x1b[" + final, true
		}

		return "\x1b[" + number + ";" + strconv.Itoa(param) + final, true
	}

	if key == "Tab" && shift && !ctrl {
		return prefixAlt("\x1b[Z", alt), true
	}

	if shift && len(key) == 1 {
		key = strings.ToUpper(key)
		shift = false
	}

	in, ok := plainKeys[key]
	if !ok {
		if len(key) != 1 {
			return "", false
		}

		in = key
	}

	if shift {
		return "", false
	}

	if ctrl {
		c, ok := controlByte(key)
		if !ok {
			return "", false
		}

		in = string(c)
	}

	return prefixAlt(in, alt), true
}

// controlByte returns the byte that Ctrl with key sends: a letter or one of
// @ [ \ ] ^ _ maps to 0x00 to 0x1f, and Space to 0x00.
func controlByte(key string) (byte, bool) {
	if key == "Space" {
		return 0, true
	}

	if len(key) != 1 {
		return 0, false
	}

	c := key[0]
	if c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}

	if c < '@' || c > '_' {
		return 0, false
	}

	return c & 0x1f, true
}

// prefixAlt puts the Escape that Alt sends in front of in.
func prefixAlt(in string, alt bool) string {
	if alt {
		return "\x1b" + in
	}

	return in
}

// vhsPlays reports whether VHS 2 can press the key name, which [keyInput]
// accepts. VHS sends the same bytes for every key it knows, but knows fewer:
// no Home, End or F keys, no single character without Type, and modifiers
// only on some keys.
func vhsPlays(name string) bool {
	switch name {
	case "Enter", "Tab", "Space", "Backspace", "Delete", "Insert", "Escape",
		"Up", "Down", "Left", "Right", "PageUp", "PageDown":
		return true
	}

	mods, key := "", name
	if i := strings.LastIndex(name, "+"); i > 0 && i < len(name)-1 {
		mods, key = name[:i+1], name[i+1:]
	}

	single := len(key) == 1

	switch {
	case strings.HasPrefix(mods, "Ctrl+"):
		return single || key == "Space" || key == "Up" || key == "Down" || key == "Left" || key == "Right"
	case mods == "Alt+":
		return single || key == "Enter" || key == "Tab"
	case mods == "Shift+":
		return single || key == "Tab"
	}

	return false
}

// vhsKeysCommand prints the keys of a tape that VHS cannot press, one per
// line, so the script can skip the GIF of that tape.
func vhsKeysCommand(args []string) error {
	if len(args) != 1 {
		return errors.New("vhs-keys: want one tape")
	}

	names, err := tapeKeys(args[0])
	if err != nil {
		return err
	}

	for _, name := range names {
		if !vhsPlays(name) {
			fmt.Println(name)
		}
	}

	return nil
}

// tapeCommands are the VHS commands that type nothing. The helper skips them,
// VHS acts on them when it records the GIF.
var tapeCommands = map[string]bool{
	"Output": true, "Require": true, "Set": true, "Hide": true, "Show": true, "Wait": true,
	"Screenshot": true, "Copy": true, "Paste": true, "Source": true, "Env": true,
	"ScrollUp": true, "ScrollDown": true,
}

// parseTape reads the key commands of a VHS tape: Sleep, Type and key
// names, each with an optional @<duration> speed and, for keys, a repeat
// count. A key name is what [keyInput] reads. Commands that type nothing,
// such as Set or Output, are skipped, and anything else is an error, so a
// typo does not silently drop a key.
func parseTape(path string) ([]keyStep, error) {
	steps, _, err := readTape(path)

	return steps, err
}

// tapeKeys returns the key names of a tape in order, without Type and Sleep.
func tapeKeys(path string) ([]string, error) {
	_, names, err := readTape(path)

	return names, err
}

// readTape returns the writes of a tape and the names of the keys it presses.
func readTape(path string) ([]keyStep, []string, error) {
	f, err := os.Open(path) //nolint:gosec // path comes from the caller
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }() // read only, nothing to flush

	var (
		steps   []keyStep
		names   []string
		pending time.Duration
	)

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		name, rest, _ := strings.Cut(line, " ")
		name, speedText, hasSpeed := strings.Cut(name, "@")
		rest = strings.TrimSpace(rest)

		speed := typingDelay
		if hasSpeed {
			if speed, err = parseDuration(speedText); err != nil {
				return nil, nil, fmt.Errorf("%s: %q: %w", path, line, err)
			}
		}

		var inputs []string

		switch {
		case name == "Sleep":
			d, durErr := parseDuration(rest)
			if durErr != nil {
				return nil, nil, fmt.Errorf("%s: %q: %w", path, line, durErr)
			}

			pending += d

			continue

		case name == "Type":
			text, quoteErr := strconv.Unquote(rest)
			if quoteErr != nil {
				return nil, nil, fmt.Errorf("%s: %q: %w", path, line, quoteErr)
			}

			for _, r := range text {
				inputs = append(inputs, string(r))
			}

		case tapeCommands[strings.SplitN(name, "+", 2)[0]]: // Wait+Screen is Wait
			continue

		default:
			input, ok := keyInput(name)
			if !ok {
				return nil, nil, fmt.Errorf("%s: %q: unknown key or command %q", path, line, name)
			}

			names = append(names, name)
			count := 1

			if rest != "" {
				if count, err = strconv.Atoi(rest); err != nil {
					return nil, nil, fmt.Errorf("%s: %q: %w", path, line, err)
				}
			}

			for range count {
				inputs = append(inputs, input)
			}
		}

		for _, input := range inputs {
			steps = append(steps, keyStep{delay: pending + speed, input: input})
			pending = 0
		}
	}

	return steps, names, scanner.Err()
}

// parseDuration accepts VHS durations, where a bare number means seconds.
func parseDuration(s string) (time.Duration, error) {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return time.Duration(n * float64(time.Second)), nil
	}

	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, errors.New("invalid duration")
	}

	return d, nil
}

func typeKeys(w io.Writer, steps []keyStep) {
	for _, step := range steps {
		time.Sleep(step.delay)

		if _, err := io.WriteString(w, step.input); err != nil {
			return
		}
	}
}
