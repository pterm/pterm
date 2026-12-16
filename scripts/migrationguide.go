//go:build ignore

// Command migrationguide copies the mapping tables of the skill
// pterm-migrate-v0-13 into MIGRATION.md.
//
// The skill is the source, because "npx skills add" installs its folder alone.
// MIGRATION.md names the sections it takes in pairs of comments:
//
//	<!-- skill: Printers -->
//	<!-- /skill -->
//
// The text between them is replaced with the text below that heading of the
// skill, up to its next heading.
//
// With -check nothing is written. The command then fails if MIGRATION.md is
// not up to date.
//
// Usage:
//
//	go run scripts/migrationguide.go [-check]
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	guideFile = "MIGRATION.md"
	skillFile = "skills/pterm-migrate-v0-13/SKILL.md"
)

var (
	heading = regexp.MustCompile(`^#{2,6} (.+)$`)
	slot    = regexp.MustCompile(`(?s)<!-- skill: ([^\n]+) -->\n.*?<!-- /skill -->`)
)

func main() {
	check := flag.Bool("check", false, "fail if MIGRATION.md is not up to date, and write nothing")
	flag.Parse()

	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, "migrationguide:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	skill, err := read(skillFile)
	if err != nil {
		return err
	}

	guide, err := read(guideFile)
	if err != nil {
		return err
	}

	want, err := fill(guide, sections(skill))
	if err != nil {
		return err
	}

	if check {
		if guide != want {
			return fmt.Errorf("%s does not match %s, run: task migration", guideFile, skillFile)
		}

		fmt.Printf("%s is up to date.\n", guideFile)

		return nil
	}

	if err := os.WriteFile(guideFile, []byte(want), 0o644); err != nil {
		return err
	}

	fmt.Printf("Wrote %s.\n", guideFile)

	return nil
}

// read returns a file with LF line ends. Git can check it out with CRLF on
// Windows.
func read(name string) (string, error) {
	data, err := os.ReadFile(name)

	return strings.ReplaceAll(string(data), "\r\n", "\n"), err
}

// sections returns the text below each heading, up to the next one. A line
// that starts with # in a code block is not a heading.
func sections(text string) map[string]string {
	found := map[string]string{}
	name, fenced := "", false

	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}

		if match := heading.FindStringSubmatch(strings.TrimSuffix(line, "\n")); match != nil && !fenced {
			name = match[1]

			continue
		}

		found[name] += line
	}

	return found
}

// fill replaces the text of every slot of the guide.
func fill(guide string, sections map[string]string) (string, error) {
	var failures []error

	filled := slot.ReplaceAllStringFunc(guide, func(found string) string {
		name := slot.FindStringSubmatch(found)[1]

		text := strings.TrimSpace(sections[name])
		if text == "" {
			failures = append(failures, fmt.Errorf("%s has no text below a heading %q", skillFile, name))
		}

		return fmt.Sprintf("<!-- skill: %s -->\n\n%s\n\n<!-- /skill -->", name, text)
	})

	return filled, errors.Join(failures...)
}
