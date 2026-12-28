package input

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"atomicgo.dev/keyboard/keys"
)

// A Key is one key press, or one paste.
type Key struct {
	// Name is the key as a key map names it: "enter", "up", "ctrl+a",
	// "alt+enter", "f5", or the character itself, such as "j" or "?". A
	// paste has no name.
	Name string

	// Text is what the key types into a field: the character of a
	// character key, a space for the space bar, the whole text of a paste,
	// and nothing for every other key.
	Text string

	// Paste reports that the terminal delivered Text as one bracketed
	// paste. A paste never triggers a binding.
	Paste bool
}

// Interrupt is the name of the key that always interrupts a prompt and
// that no key map can bind.
const Interrupt = "ctrl+c"

// keysOf returns the key presses that k of the keyboard module stands for.
// A run of characters that a terminal delivered in one read is split into
// one key press per character, so a binding to a character works however
// fast it was typed.
func keysOf(k keys.Key) []Key {
	if k.Paste {
		return []Key{{Text: string(k.Runes), Paste: true}}
	}

	alt := ""
	if k.AltPressed {
		alt = "alt+"
	}

	switch k.Code {
	case keys.RuneKey:
		out := make([]Key, 0, len(k.Runes))

		for _, r := range k.Runes {
			key := Key{Name: alt + string(r)}
			if !k.AltPressed {
				key.Text = string(r)
			}

			out = append(out, key)
		}

		return out

	case keys.Space:
		if k.AltPressed {
			return []Key{{Name: "alt+space"}}
		}

		return []Key{{Name: "space", Text: " "}}
	}

	name := k.Code.String()
	if name == "" {
		return nil
	}

	return []Key{{Name: alt + name}}
}

// namedKeys are the names of keys that are no character.
var namedKeys = map[string]bool{
	"enter": true, "esc": true, "space": true, "tab": true,
	"backspace": true, "delete": true, "up": true, "down": true,
	"left": true, "right": true, "home": true, "end": true,
	"pgup": true, "pgdown": true, "shift+tab": true,
}

// ValidName reports whether name is a key that a key map can bind: a named
// key, f1 to f20, a single character, ctrl and a letter, shift, ctrl or
// ctrl+shift with an arrow key, or alt and any of these.
func ValidName(name string) bool {
	if rest, ok := strings.CutPrefix(name, "alt+"); ok && rest != "" {
		return ValidName(rest)
	}

	if namedKeys[name] || utf8.RuneCountInString(name) == 1 {
		return true
	}

	if f, ok := strings.CutPrefix(name, "f"); ok {
		if n, err := strconv.Atoi(f); err == nil && n >= 1 && n <= 20 && f == strconv.Itoa(n) {
			return true
		}
	}

	for _, mod := range []string{"shift+", "ctrl+", "ctrl+shift+"} {
		switch strings.TrimPrefix(name, mod) {
		case "up", "down", "left", "right":
			if strings.HasPrefix(name, mod) {
				return true
			}
		}
	}

	if letter, ok := strings.CutPrefix(name, "ctrl+"); ok && len(letter) == 1 {
		return letter[0] >= 'a' && letter[0] <= 'z'
	}

	return false
}
