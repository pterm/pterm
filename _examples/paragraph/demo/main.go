// Command demo shows release notes as paragraphs that wrap to the terminal.
package main

import "github.com/pterm/pterm"

func main() {
	// A paragraph wraps at 80 columns, or earlier in a narrower terminal.
	// In a pipe or a file the width is unknown and nothing wraps, so the
	// text stays easy to grep.
	pterm.NewParagraph("Release 1.4.2 moves the build cache to the shared config directory, so every " +
		"workspace on a machine reuses the same downloads. The first build after the update fills the " +
		"new cache and takes about as long as a clean build.\n\n" +
		"A blank line in the text starts a new paragraph.").Render()
}
