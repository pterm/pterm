package pterm_test

import (
	"os"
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

	// Output:
	// NAME        STATUS     REPLICAS
	// ───────────────────────────────
	// api         running           5
	// scheduler   degraded          1
	// mailer      stopped           0
}

func ExampleTable_fitting() {
	rows := [][]string{
		{"Kind", "Target", "Why"},
		{"link", "~/.config/app/settings.json", "The file moved to the shared config in the last release."},
	}

	// In a narrow terminal the last column goes first, then the path is
	// cut. The first column always stays whole.
	table := pterm.NewTable(rows).
		WithHeader(true).
		WithColumnShrink(1, pterm.ShrinkStart).
		WithColumnOptional(2, true)

	table.WithWidth(40).Render()
	table.WithWidth(24).Render()

	// Output:
	// KIND   TARGET
	// ──────────────────────────────────
	// link   ~/.config/app/settings.json
	// KIND   TARGET
	// ────────────────────────
	// link   …pp/settings.json
}

func ExampleTable_WithColumnAlign() {
	rows := [][]string{
		{"Build", "Result"},
		{"#1284", "passed"},
		{"#99", "failed after the second retry"},
	}

	// "#1284" is no number, so the column would align left.
	pterm.NewTable(rows).
		WithHeader(true).
		WithColumnAlign(0, pterm.AlignRight).
		WithColumnMaxWidth(1, 20).
		Render()

	// Output:
	// BUILD   RESULT
	// ────────────────────────────
	// #1284   passed
	//   #99   failed after the
	//         second retry
}

func ExampleNewTableFromCSV() {
	csv := "name,replicas\napi,3\nworker,12\n"

	table, err := pterm.NewTableFromCSV(strings.NewReader(csv))
	if err != nil {
		pterm.Error.Println(err)
		return
	}

	table.WithHeader(true).Render()

	// Output:
	// NAME     REPLICAS
	// ─────────────────
	// api             3
	// worker         12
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

	// Output:
	// ╭────────┬─────────┬──────╮
	// │ NAME   │ UP FOR  │ PORT │
	// ├────────┼─────────┼──────┤
	// │ api    │ 72h0m0s │ 8080 │
	// │ worker │ 5m0s    │ 9090 │
	// ╰────────┴─────────┴──────╯
}

func ExampleTable_WriteTo() {
	rows := [][]string{{"Name", "Status"}, {"api", pterm.ToneSuccess.Sprint("running")}}

	// A writer that is no output gets plain text: no colors, nothing cut.
	if _, err := pterm.NewTable(rows).WithHeader(true).WriteTo(os.Stdout); err != nil {
		pterm.Error.Println(err)
	}

	// Output:
	// NAME   STATUS
	// ──────────────
	// api    running
}

func ExampleShrink() {
	rows := [][]string{{"internal/store/postgres/migrations.go", "The schema of the orders table"}}

	// A path says the most at its end, a sentence at its start.
	pterm.NewTable(rows).
		WithColumnShrink(0, pterm.ShrinkStart).
		WithColumnShrink(1, pterm.ShrinkEnd).
		WithWidth(36).
		Render()

	// Output:
	// …es/migrations.go   The schema of t…
}
