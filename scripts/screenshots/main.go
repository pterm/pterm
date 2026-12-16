// Command vtcapture is the terminal half of scripts/screenshots.sh.
//
//	vtcapture run [flags] -- <command> [args...]
//	vtcapture paint -palette dark|light [flags]
//	vtcapture theme -palette dark|light
//	vtcapture vhs-keys <tape>
//	vtcapture crop -in <gif> -out <gif> -width <pixels> -row-height <pixels> [flags]
//
// run executes a program in a pseudo terminal of a fixed size, feeds its
// output into a virtual terminal and writes what that terminal shows once the
// program exits, as text with ANSI styles. The program sees a real terminal of
// exactly the requested width, so width detection, cursor movement and
// redraws behave as they do for a user. The terminal reports the default
// colors of -palette when asked (OSC 10 and 11), so a program that picks its
// theme from the background picks the one the screenshot is painted with.
//
// With -frames it also writes every screen the program showed with the time it
// appeared, which the website plays back.
//
// paint turns such text into text that every renderer draws the same way: the
// 16 and 256 color indexes and the default colors are replaced by the
// palette's true colors, and every line is padded to the full width.
//
// theme prints the palette as a VHS theme, so recordings use the same colors
// as the painted screenshots.
//
// vhs-keys prints the keys of a tape that VHS cannot press, so the script
// skips the GIF instead of recording a tape that VHS rejects or misreads.
//
// crop cuts a recording down to its text column and to the rows that hold text
// in any frame.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	var err error

	switch os.Args[1] {
	case "run":
		err = runCommand(os.Args[2:])
	case "paint":
		err = paintCommand(os.Args[2:])
	case "theme":
		err = themeCommand(os.Args[2:])
	case "vhs-keys":
		err = vhsKeysCommand(os.Args[2:])
	case "crop":
		err = cropCommand(os.Args[2:])
	default:
		usage()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "vtcapture:", err)
		os.Exit(1) //nolint:forbidigo // a command, not the library
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: vtcapture run|paint|theme|vhs-keys|crop [flags]")
	os.Exit(2) //nolint:forbidigo // a command, not the library
}

// writeOutput writes to path, or to stdout when path is empty.
func writeOutput(path, text string) error {
	if path == "" {
		_, err := os.Stdout.WriteString(text)

		return err
	}

	// Captures are meant to be shared, so they get the usual file mode.
	return os.WriteFile(path, []byte(text), 0o644) //nolint:gosec // nothing secret in a screenshot
}
