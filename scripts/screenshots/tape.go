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

var keyCodes = map[string]string{
	"Enter":     "\r",
	"Tab":       "\t",
	"Space":     " ",
	"Backspace": "\x7f",
	"Escape":    "\x1b",
	"Up":        "\x1b[A",
	"Down":      "\x1b[B",
	"Right":     "\x1b[C",
	"Left":      "\x1b[D",
	"Ctrl+C":    "\x03",
}

// parseTape reads the key commands of a VHS tape: Sleep, Type and the named
// keys in keyCodes, each with an optional @<duration> speed and repeat count.
// Commands that type nothing, such as Set or Output, are ignored.
func parseTape(path string) ([]keyStep, error) {
	f, err := os.Open(path) //nolint:gosec // path comes from the caller
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read only, nothing to flush

	var (
		steps   []keyStep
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
				return nil, fmt.Errorf("%s: %q: %w", path, line, err)
			}
		}

		var inputs []string

		switch {
		case name == "Sleep":
			d, durErr := parseDuration(rest)
			if durErr != nil {
				return nil, fmt.Errorf("%s: %q: %w", path, line, durErr)
			}

			pending += d

			continue

		case name == "Type":
			text, quoteErr := strconv.Unquote(rest)
			if quoteErr != nil {
				return nil, fmt.Errorf("%s: %q: %w", path, line, quoteErr)
			}

			for _, r := range text {
				inputs = append(inputs, string(r))
			}

		case keyCodes[name] != "":
			count := 1

			if rest != "" {
				if count, err = strconv.Atoi(rest); err != nil {
					return nil, fmt.Errorf("%s: %q: %w", path, line, err)
				}
			}

			for range count {
				inputs = append(inputs, keyCodes[name])
			}
		}

		for _, input := range inputs {
			steps = append(steps, keyStep{delay: pending + speed, input: input})
			pending = 0
		}
	}

	return steps, scanner.Err()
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
