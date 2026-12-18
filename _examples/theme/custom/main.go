// Command custom shows a theme of your own that sets every tone, here the
// Solarized palette, and prints with it next to the default theme. Pick it
// when a tool has a full color scheme and not only one brand color.
package main

import (
	"os"

	"atomicgo.dev/color"

	"github.com/pterm/pterm"
)

func main() {
	// The accent colors of Solarized are the same on its dark and on its
	// light background, so WithColor is enough for them.
	solarized := pterm.ThemeAuto().
		WithColor(pterm.TonePrimary, color.Hex(0x268BD2)).
		WithColor(pterm.ToneAccent, color.Hex(0xD33682)).
		WithColor(pterm.ToneSuccess, color.Hex(0x859900)).
		WithColor(pterm.ToneWarning, color.Hex(0xB58900)).
		WithColor(pterm.ToneDanger, color.Hex(0xDC322F)).
		WithColor(pterm.ToneInfo, color.Hex(0x2AA198)).
		WithColor(pterm.ToneCode, color.Hex(0x6C71C4)).
		// The gray tones must stand out from the background, so each one
		// has a color for a light and a color for a dark terminal.
		WithAdaptive(pterm.ToneMuted, color.Adaptive{Light: color.Hex(0x586E75), Dark: color.Hex(0x93A1A1)}).
		WithAdaptive(pterm.ToneFaint, color.Adaptive{Light: color.Hex(0x93A1A1), Dark: color.Hex(0x657B83)}).
		WithAdaptive(pterm.ToneBorder, color.Adaptive{Light: color.Hex(0x93A1A1), Dark: color.Hex(0x586E75)}).
		// Badge text sits on a filled background of another tone.
		WithAdaptive(pterm.ToneBadgeText, color.Adaptive{Light: color.Hex(0xFDF6E3), Dark: color.Hex(0x002B36)})

	// An output of its own holds the theme, and the default output keeps
	// its look. To give the theme to the whole program, install it with
	// pterm.SetDefault(pterm.Default().WithTheme(solarized)).
	themed := pterm.New(os.Stdout).WithTheme(solarized)

	report := pterm.NewStack(
		pterm.NewHeader("Nightly backup").WithBadge("done"),
		pterm.NewChecklist([]pterm.CheckItem{
			{Text: "Dump the orders database", State: pterm.CheckDone},
			{Text: "Upload to cold storage", State: pterm.CheckDone},
			{Text: "Verify the checksum", State: pterm.CheckFailed},
			{Text: "Delete dumps older than 30 days", State: pterm.CheckSkipped},
		}),
		"",
		pterm.NewKeyValue([]pterm.Pair{
			{Key: "Size", Value: "4.2 GB"},
			{Key: "Duration", Value: "3m 12s"},
			{Key: "Bucket", Value: "s3://backups/orders"},
		}),
	)

	// A printer has no theme of its own. It takes the look of the output
	// that prints it, so the same value prints two times in two themes.
	pterm.Println(pterm.NewBox(report).WithTitle("Default theme"))
	pterm.Println()
	themed.Println(pterm.NewBox(report).WithTitle("Solarized"))

	themed.Println()

	// A status prints on the default output. WithOutput sends it to
	// another one.
	pterm.Error.WithOutput(themed).WithHint("run backup verify --last").Println("The checksum of the upload does not match")
}
