// Command demo shows how to customize the default theme: two brand colors
// and a wider gap between columns, for every printer of the program.
package main

import (
	"atomicgo.dev/color"

	"github.com/pterm/pterm"
)

func main() {
	// A theme gives every tone a color. Printers hold tones and no colors,
	// so one changed tone recolors every printer that uses it. ThemeAuto is
	// the default theme; all tones that are not changed here keep its
	// colors.
	brand := pterm.ThemeAuto().
		// One color for dark and light backgrounds. Pick a color that
		// reads on both.
		WithColor(pterm.TonePrimary, color.Hex(0xE8590C)).
		// One color for each background. PTerm asks the terminal which
		// one it has.
		WithAdaptive(pterm.ToneAccent, color.Adaptive{
			Light: color.Hex(0x0F766E),
			Dark:  color.Hex(0x5EEAD4),
		}).
		// A theme also holds distances. This one applies to every table
		// and key-value list.
		WithSpace(pterm.SpaceColumnGap, 5)

	// Install the theme before the first output. Everything printed from
	// here on uses it. In a pipe, in CI or under a coding agent the output
	// has no colors, and the theme changes only the distances.
	pterm.SetDefault(pterm.Default().WithTheme(brand))

	pterm.NewHeader("Harbor").WithBadge("v2.3.0").WithDescription("Ships containers to your clusters").Render()

	pterm.NewSection("Clusters",
		pterm.NewTable([][]string{
			{"Name", "Region", "Nodes", "Version"},
			{"prod-eu", "eu-central-1", "12", "1.33"},
			{"prod-us", "us-east-1", "9", "1.33"},
			{"staging", "eu-west-1", "3", "1.34"},
		}),
	).WithHint("3 of 3 healthy").Render()

	pterm.NewSection("Quota",
		pterm.NewMeter(21, 32).WithLabel("Nodes").WithHint("21 of 32").WithTone(pterm.ToneAccent),
	).Render()

	pterm.Println()

	// The tones that were not changed look as before.
	pterm.Success.Println("Deployed api 1.4.2 to prod-eu")
	pterm.Warning.Println("staging runs a newer version than production")
}
