// Command gallery shows every static printer of PTerm once, arranged on
// one page, and the lines that live printers and prompts leave behind when
// they are done. Nothing moves and nothing waits for a key.
//
// Each part of the page is a function that returns a Section. Sections,
// boxes and columns take printers as content and pass the width they have
// left down to them, so the same page fits a wide terminal and a narrow
// one: columns stack under each other when there is no room for them.
//
//	go run ./_examples/demo/gallery
//	PTERM_THEME=light go run ./_examples/demo/gallery
//	PTERM_WIDTH=60 NO_COLOR=1 PTERM_GLYPHS=ascii go run ./_examples/demo/gallery
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// Debug lines show only on an output that allows them, like a
	// --verbose flag would.
	pterm.SetDefault(pterm.Default().WithDebug(true))

	pterm.NewStack(
		pterm.NewBigText("PTerm").WithGradient(pterm.TonePrimary, pterm.ToneAccent),
		pterm.Muted("pretty terminal output for Go"),
	).WithAlign(pterm.AlignCenter).WithEachLine(true).Render()
	pterm.Println()

	pterm.NewHeader("Gallery").
		WithBadge("pterm").
		WithDescription("every printer of v0.13 on one page").
		Render()

	// Top-level blocks follow each other without a blank line; the page
	// places them. Inside a container, a section gets one before it.
	for _, part := range []pterm.Section{statuses(), blocks(), text(), data(), charts(), finished()} {
		pterm.Println()
		part.Render()
	}

	pterm.Println()
	flow()

	pterm.Println()
	debugging().Render()
}

// statuses shows the one-line marks next to the block that an error prints.
func statuses() pterm.Section {
	lines := pterm.NewStack(
		pterm.Info.WithHint("pid 4821").Sprint("Listening on :8080"),
		pterm.Success.WithHint("1m 12s").Sprint("Deployed api to production"),
		pterm.Warning.Sprint("Certificate expires in 6 days"),
		pterm.Debug.WithHint("key=build/3f9a2c1").Sprint("Cache hit"),
		pterm.NewStatus(pterm.GlyphError).WithHint("2 of 86 failed").Sprint("Integration tests"),
		pterm.NewStatus(pterm.GlyphPending).Sprint("Smoke tests"),
		pterm.NewStatus(pterm.GlyphSkipped).WithHint("skipped").Sprint("Load tests"),
		pterm.NewStatus(pterm.GlyphInfo).WithMark("★", "*").WithTone(pterm.ToneAccent).Sprint("Pinned to the dashboard"),
	)

	// Error prints the message, the hint, and one "caused by" line for each
	// error that the message wraps.
	cause := &fs.PathError{Op: "open", Path: "config.yaml", Err: fs.ErrNotExist}
	err := pterm.ErrorWithHint(fmt.Errorf("could not read config: %w", cause), "Run acme init to create one")

	// NewCalloutFromError is the same block as a Viewer, to place it in a
	// container like this row.
	return pterm.NewSection("Status", row(38, lines, pterm.NewCalloutFromError(err))).
		WithHint("Info, Success, Warning, Debug, Error, NewStatus, NewCalloutFromError")
}

// blocks shows the printers that set content apart from the flow of text.
func blocks() pterm.Section {
	callout := pterm.NewCallout("This removes 3 caches and cannot be undone.").
		WithTitle("Heads up").
		WithTone(pterm.ToneWarning).
		WithHint("Try --dry-run first")

	box := pterm.NewBox(
		pterm.Success.Sprint("5 of 5 replicas healthy"),
		pterm.Muted("rolled out to eu-central-1"),
	).WithTitle("api 1.4.2").WithFooter("2m 9s")

	empty := pterm.NewEmptyState("No deployments yet").WithHint("Start one with acme deploy")

	return pterm.NewSection("Blocks", row(26, callout, box, empty)).
		WithHint("Callout, Box, EmptyState, Columns")
}

// text shows prose, inline styles and the small printers of one line.
func text() pterm.Section {
	paragraph := pterm.NewParagraph("A paragraph wraps at word boundaries, at most 80 columns wide, and keeps " +
		"the style of " + pterm.Accent("styled words") + " across line breaks. Body text keeps the " +
		"terminal's own color; PTerm colors marks, accents and borders.")

	inline := fmt.Sprint(
		pterm.Bold("bold"), "  ", pterm.Italic("italic"), "  ", pterm.Underline("underline"), "  ",
		pterm.Primary("primary"), "  ", pterm.Accent("accent"), "  ", pterm.Code("acme deploy"), "  ",
		pterm.Muted("muted"), "  ", pterm.Faint("faint"), "  ", pterm.Link("a link", "https://pterm.sh"),
	)

	tags := fmt.Sprint(
		pterm.NewBadge("stable").WithTone(pterm.ToneSuccess), " api 1.4.2   ",
		pterm.NewChip("go"), " ", pterm.NewChip("grpc"), " ", pterm.NewChip("deprecated").WithTone(pterm.ToneWarning),
	)

	hints := pterm.NewKeyHints([]pterm.Pair{
		{Key: "up down", Value: "move"},
		{Key: "enter", Value: "select"},
		{Key: "q", Value: "quit"},
		{Value: "updated 14:03:12"},
	})

	summary := pterm.NewSummary([]pterm.Pair{
		{Value: 3, Key: "removed"},
		{Value: 1, Key: "skipped"},
		{Value: "12.4 MB", Key: "freed"},
	})

	return pterm.NewSection("Text", paragraph, "", inline, tags, hints, summary, pterm.NewRule().WithTitle("Rule")).
		WithHint("Paragraph, Badge, Chip, KeyHints, Summary, Rule")
}

// data shows tables and the other printers for structured facts.
func data() pterm.Section {
	table := pterm.NewTable([][]string{
		{"Service", "Status", "Region", "Replicas", "CPU"},
		{"api", "running", "eu-central-1", "5", "41%"},
		{"worker", "running", "eu-central-1", "3", "67%"},
		{"scheduler", "degraded", "us-east-1", "1", "93%"},
		{"billing", "stopped", "us-east-1", "0", "0%"},
	}).WithHeader(true).
		WithColumnAlign(3, pterm.AlignRight).
		WithColumnAlign(4, pterm.AlignRight).
		// On a narrow terminal the region goes first.
		WithColumnOptional(2, true)

	facts := pterm.NewKeyValue([]pterm.Pair{
		{Key: "Version", Value: "1.4.2", Hint: "2 hours ago"},
		{Key: "Commit", Value: "3f9a2c1"},
		{Key: "Image", Value: "ghcr.io/acme/api"},
		{Key: "Status", Value: pterm.NewChip("healthy").WithTone(pterm.ToneSuccess)},
	})

	tree := pterm.NewTree([]pterm.Node{{
		Text: "api",
		Children: []pterm.Node{
			{Text: "cmd", Children: []pterm.Node{{Text: "server", Hint: "main package"}}},
			{Text: "internal", Children: []pterm.Node{
				{Text: "http", Hint: "handlers"},
				{Text: "store", Hint: "postgres"},
			}},
			{Text: "go.mod"},
		},
	}})

	steps := pterm.NewList([]string{"Build the image", "Run the migrations", "Replace the replicas"}).WithOrdered(true)

	checks := pterm.NewChecklist([]pterm.CheckItem{
		{Text: "Lint", State: pterm.CheckDone},
		{Text: "Unit tests", State: pterm.CheckDone, Hint: "1,284 passed"},
		{Text: "Integration tests", State: pterm.CheckFailed, Hint: "2 failed"},
		{Text: "Deploy", State: pterm.CheckPending},
	})

	flags := pterm.NewDefinitions([]pterm.Pair{
		{Key: "--env <name>", Value: "Environment to deploy to. The default is staging."},
		{Key: "--replicas <n>", Value: "Number of instances to run. The rollout replaces them one at a time."},
	})

	return pterm.NewSection("Data",
		row(30, table, facts),
		"",
		row(24, tree, steps, checks),
		"",
		flags,
	).WithHint("Table, KeyValue, Tree, List, Checklist, Definitions")
}

// charts shows the printers that draw numbers.
func charts() pterm.Section {
	bars := pterm.NewBarChart([]pterm.DataPoint{
		{Label: "eu-central-1", Value: 1284},
		{Label: "us-east-1", Value: 842},
		{Label: "ap-south-1", Value: 311, Tone: pterm.ToneWarning},
	}).WithValues(true)

	week := pterm.NewBarChart([]pterm.DataPoint{
		{Label: "Mon", Value: 42}, {Label: "Tue", Value: 51}, {Label: "Wed", Value: 58},
		{Label: "Thu", Value: 87}, {Label: "Fri", Value: 73}, {Label: "Sat", Value: 24}, {Label: "Sun", Value: 12},
	}).WithVertical(true).WithHeight(6).WithValues(true)

	pie := pterm.NewPieChart([]pterm.DataPoint{
		{Label: "Go", Value: 62},
		{Label: "TypeScript", Value: 21},
		{Label: "Shell", Value: 11},
		{Label: "Other", Value: 6},
	})

	// A meter and a sparkline are Viewers, so a key-value list lines them
	// up with their labels.
	gauges := pterm.NewKeyValue([]pterm.Pair{
		{Key: "Disk", Value: pterm.NewMeter(2.1, 6.2).WithWarningAt(0.75).WithDangerAt(0.9), Hint: "2.1 of 6.2 GB"},
		{Key: "Memory", Value: pterm.NewMeter(13.6, 16).WithWarningAt(0.75).WithDangerAt(0.9), Hint: "13.6 of 16 GB"},
		{Key: "Latency", Value: pterm.NewSparkline([]float64{2, 3, 3, 4, 5, 6, 7, 8, 7, 6, 5, 4, 3, 2, 2, 1}).WithValue("42 ms")},
		{Key: "CPU", Value: pterm.NewSparkline([]float64{12, 9, 15, 96, 14, 18, 81, 10, 22, 35, 18, 12}).
			WithScale(0, 100).WithWarningAt(0.75).WithDangerAt(0.9).WithValue("12%")},
	})

	heat := pterm.NewHeatmap([][]float64{
		{2, 9, 14, 11, 6, 3},
		{3, 12, 16, 13, 8, 2},
		{1, 7, 10, 9, 5, 1},
	}).WithAxes(
		[]string{"00", "04", "08", "12", "16", "20"},
		[]string{"api", "web", "docs"},
	).WithUnit("k req")

	return pterm.NewSection("Charts",
		row(34, bars, pie),
		"",
		row(34, gauges, heat),
		"",
		week,
	).WithHint("BarChart, PieChart, Meter, Sparkline, Heatmap")
}

// finished shows what spinners, progress bars and prompts leave on the
// screen when they are done: each collapses into one status line. These are
// the same lines, printed directly.
func finished() pterm.Section {
	live := pterm.NewStack(
		pterm.Success.WithHint("42s").Sprint("Built image"),
		pterm.Success.WithHint("29.5 MB in 7.4s").Sprint("Downloaded acme-1.4.2.tar.gz"),
		pterm.NewStatus(pterm.GlyphError).WithHint("3.1s").Sprint("Pushed ghcr.io/acme/api"),
		pterm.Warning.WithHint("canceled").Sprint("Rolling out"),
	)

	prompts := pterm.NewStack(
		answered("Project name", "my-app"),
		answered("Region", "eu-central-1"),
		answered("Replicas", "5"),
		answered("Caches to clean", "npm, pipx"),
		pterm.Warning.WithHint("canceled").Sprint("Delete 3 caches?"),
	)

	return pterm.NewSection("Done", row(36, live, prompts)).
		WithHint("final lines of Spinner, Progress and the prompts")
}

// row returns a Viewer of its own: cells side by side when each of them
// gets at least minWidth columns, and under each other otherwise. Columns
// alone keep cells side by side until each is down to 12 columns.
func row(minWidth int, cells ...any) pterm.Viewer {
	return rowView{minWidth: minWidth, cells: cells}
}

type rowView struct {
	minWidth int
	cells    []any
}

// View is the one method of pterm.Viewer. The Canvas carries the width
// the row may fill; it is 0 where the width is unknown, as in a pipe.
func (r rowView) View(c pterm.Canvas) string {
	need := len(r.cells)*r.minWidth + (len(r.cells)-1)*c.Space(pterm.SpaceBlockGap)
	if c.Width() > 0 && c.Width() < need {
		return pterm.NewStack(r.cells...).WithGap(1).View(c)
	}

	return pterm.NewColumns(r.cells...).View(c)
}

// answered returns the line an answered prompt leaves: the question and
// the answer in the accent tone.
func answered(question, answer string) string {
	return pterm.Success.Sprint(question + "  " + pterm.Accent(answer))
}

// flow prints a finished run. A flow is not a Viewer: it frames whatever
// the program prints while it is open, so it runs here for real. Without
// spinners inside it, nothing animates.
func flow() {
	_ = pterm.NewFlow("Deploy api").
		WithHint("production, eu-central-1").
		WithSuccessText("Deployed api 1.4.2").
		Run(func() error {
			pterm.Success.WithHint("42s").Println("Built image")
			pterm.Success.WithHint("12s").Println("Pushed ghcr.io/acme/api:1.4.2")
			pterm.NewSection("Plan", pterm.NewTable([][]string{
				{"Change", "From", "To"},
				{"version", "1.4.1", "1.4.2"},
				{"replicas", "3", "5"},
			}).WithHeader(true)).Render()
			pterm.Warning.Println("Heads up\nMigration 0042 rewrites the orders table.")
			pterm.Success.Println("Deploy api to production?  " + pterm.Accent("yes"))
			pterm.Success.WithHint("21.8s").Println("Applied 2 migrations")

			return nil
		}) // the function returns nil, so Run does too
}

// debugging shows the slog handler and Inspect.
func debugging() pterm.Section {
	// The handler and Inspect print as they go and return no Viewer. To set
	// their lines under a heading like every other part, they print into a
	// buffer through an output with the look of the default one.
	var printed strings.Builder

	out := pterm.Default().
		WithStdout(&printed).
		WithStderr(&printed).
		WithColorLevel(pterm.Default().ColorLevel()).
		WithWidth(max(pterm.Default().Width()-2, 0))

	// The time is switched off to keep this page the same on every run.
	log := slog.New(pterm.NewLogHandler().WithOutput(out).WithMinLevel(slog.LevelDebug).WithTime(false))
	log.Info("Server listening", "addr", ":8080", "env", "production")
	log.Debug("Cache warmed", "entries", 1284, "took", 1240*time.Millisecond)
	log.Warn("Slow query", "table", "orders", "duration", 2400*time.Millisecond)
	log.Error("Connection lost", "err", errors.New("dial tcp 10.0.0.4:5432: i/o timeout"), "retry", 3)
	out.Println()

	out.Inspect(struct {
		Service  string
		Replicas int
		Regions  []string
		Healthy  bool
	}{"api", 5, []string{"eu-central-1", "us-east-1"}, true})

	return pterm.NewSection("Debugging", strings.TrimSuffix(printed.String(), "\n")).WithHint("LogHandler, Inspect")
}
