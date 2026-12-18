// Command demo shows big text, the title screen of a tool.
package main

import "github.com/pterm/pterm"

func main() {
	// Lower case prints as upper case. Where the letters do not fit the
	// terminal, the text breaks between words, then between letters.
	pterm.NewBigText("PTerm").Render()
}
