// Command glyphs shows how to replace marks of the default glyph table: the
// status marks, the bullet and the pointer. Pick it when the look of a tool
// needs its own marks and not only its own colors.
package main

import "github.com/pterm/pterm"

func main() {
	// Each mark has a Unicode form and an ASCII form. Always give both: a
	// terminal that cannot draw Unicode, or PTERM_GLYPHS=ascii, gets the
	// second one. Keep a mark one cell wide, or columns lose their
	// alignment.
	marks := pterm.GlyphsAuto().
		WithGlyph(pterm.GlyphSuccess, "✔", "v").
		WithGlyph(pterm.GlyphError, "✖", "x").
		WithGlyph(pterm.GlyphWarning, "◆", "!").
		WithGlyph(pterm.GlyphBullet, "▸", ">")

	// The glyph table is a setting of the output, as the theme is.
	pterm.SetDefault(pterm.Default().WithGlyphs(marks))

	pterm.Success.Println("Installed 148 packages")
	pterm.Warning.Println("2 packages are deprecated")
	pterm.Error.Println("The lockfile is out of date")

	// Every printer that draws a mark takes it from the table.
	pterm.NewSection("Deprecated",
		pterm.NewList([]string{"left-pad 1.3.0", "request 2.88.2"}),
	).Render()
}
