package pterm_test

import (
	"strings"
	"time"

	"github.com/pterm/pterm"
)

func ExampleTable() {
	// The table colors no cell itself; a cell gets its tone from the
	// caller. The column of numbers aligns right without an option.
	rows := [][]string{
		{"Name", "Status", "Replicas"},
		{"api", pterm.ToneSuccess.Sprint("running"), "5"},
		{"scheduler", pterm.ToneWarning.Sprint("degraded"), "1"},
		{"mailer", pterm.ToneDanger.Sprint("stopped"), "0"},
	}

	pterm.NewTable(rows).WithHeader(true).Render()
}

func ExampleTable_fitting() {
	rows := [][]string{
		{"Kind", "Target", "Why"},
		{"link", "~/.config/app/settings.json", "The file moved to the shared config in the last release."},
	}

	// In a narrow terminal the last column goes first, then the path is
	// cut. The first column always stays whole.
	pterm.NewTable(rows).
		WithHeader(true).
		WithColumnShrink(1, pterm.ShrinkStart).
		WithColumnOptional(2, true).
		Render()
}

func ExampleTable_WithColumnAlign() {
	rows := [][]string{
		{"Build", "Result"},
		{"#1284", "passed"},
		{"#1285", "failed"},
	}

	// "#1284" is no number, so the column would align left.
	pterm.NewTable(rows).
		WithHeader(true).
		WithColumnAlign(0, pterm.AlignRight).
		WithColumnMaxWidth(1, 20).
		Render()
}

func ExampleNewTableFromCSV() {
	csv := "name,replicas\napi,3\nworker,12\n"

	table, err := pterm.NewTableFromCSV(strings.NewReader(csv))
	if err != nil {
		pterm.Error.Println(err)
		return
	}

	table.WithHeader(true).Render()
}

func ExampleNewTableFromStructs() {
	type service struct {
		Name   string
		Uptime time.Duration `pterm:"Up for"`
		Port   int
	}

	services := []service{
		{Name: "api", Uptime: 72 * time.Hour, Port: 8080},
		{Name: "worker", Uptime: 5 * time.Minute, Port: 9090},
	}

	pterm.NewTableFromStructs(services).WithBorder(pterm.BorderRounded).Render()
}
