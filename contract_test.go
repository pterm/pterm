package pterm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// stringViewer is every static printer: a [Viewer] with the three verbs.
type stringViewer interface {
	Viewer
	fmt.Stringer
	io.WriterTo
	Render()
}

// contractViewers returns the printers that the contract tests run on, with
// content that stresses them: styled cells, wide characters, long text. A
// new printer joins the contract by adding its values here.
func contractViewers() map[string]stringViewer {
	styled := "\x1b[38;2;110;223;135mrunning\x1b[0m"
	long := "The file moved to the shared config in the last release, so run the migration once."
	rows := [][]string{
		{"Name", "Status", "Region", "Replicas", "Note"},
		{"api", styled, "eu-central-1", "5", "The file moved to the shared config in the last release."},
		{"日本語のサービス", "degraded", "eu-west-1", "1", "line one\nline two"},
		{"short"},
	}

	return map[string]stringViewer{
		"table":          NewTable(rows).WithHeader(true),
		"table/headless": NewTable(rows),
		"table/bordered": NewTable(rows).WithHeader(true).WithBorder(BorderRounded).WithRowLines(true),
		"table/options": NewTable(rows).WithHeader(true).WithStripes(true).
			WithColumnShrink(4, ShrinkStart).WithColumnOptional(2, true).WithColumnMaxWidth(0, 8),
		"table/width": NewTable(rows).WithHeader(true).WithWidth(30),
		"stack": NewStack("The file moved to the shared config in the last release.", styled, NewTable(rows).WithHeader(true)).
			WithGap(1),
		"stack/align": NewStack("日本語のサービス", NewBox(styled)).WithAlign(AlignCenter).WithEachLine(true),
		"stack/width": NewStack(NewTable(rows).WithHeader(true)).WithAlign(AlignRight).WithWidth(30),
		"box":         NewBox(NewTable(rows).WithHeader(true), styled).WithTitle("Services in 日本語").WithFooter(styled),
		"box/options": NewBox("The file moved to the shared config in the last release.").WithBorder(BorderDouble).
			WithTone(ToneSuccess).WithPadding(1, 3).WithExpand(true).WithTitleAlign(AlignCenter).WithTitle("Moved"),
		"box/none":  NewBox(styled, "日本語のサービス").WithBorder(BorderNone).WithTitle("Plain").WithFooter("end"),
		"box/width": NewBox(NewTable(rows)).WithWidth(30),
		"columns": NewColumns(NewBox(NewTable(rows).WithHeader(true)), styled,
			"The file moved to the shared config in the last release."),
		"columns/equal":  NewColumns(NewBox("a").WithExpand(true), NewBox("日本語のサービス")).WithEqualWidth(true),
		"columns/widths": NewColumns(NewTable(rows), styled, "line one\nline two").WithWidths(24, 0, 12).WithGap(2),
		"columns/width":  NewColumns(NewTable(rows), NewBox(styled)).WithWidth(30),

		"keyvalue": NewKeyValue([]Pair{
			{Key: "Status", Value: styled, Hint: "since 4d"},
			{Key: "日本語のラベル", Value: "The file moved to the shared config in the last release."},
			{Key: "Nested", Value: NewTable(rows).WithHeader(true)},
			{Key: "a note between rows"},
			{},
		}),
		"definitions": NewDefinitions([]Pair{
			{Key: "--env <name>", Value: "Environment to deploy to. Defaults to the one named in acme.toml."},
			{Key: "-y, --yes", Value: styled + " line one\nline two"},
		}),
		"list": NewListFromNodes([]Node{
			{Text: "Build the image", Hint: "about 4 minutes", Children: []Node{{Text: "日本語のテキスト " + styled}}},
			{Text: "The file moved to the shared config in the last release."},
		}),
		"list/ordered": NewList([]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}).WithOrdered(true),
		"tree": NewTree([]Node{{Text: "api", Children: []Node{
			{Text: "cmd", Children: []Node{{Text: "server " + styled, Hint: "main package"}}},
			{Text: "The file moved to the shared config in the last release.\nline two"},
		}}}),
		"checklist": NewChecklist([]CheckItem{
			{Text: "Lint", State: CheckDone},
			{Text: "日本語のテキスト", State: CheckFailed, Hint: "2 of 86 failed"},
			{Text: "The file moved to the shared config in the last release.", State: CheckRunning},
			{Text: styled, State: CheckSkipped},
		}),

		"paragraph":       NewParagraph(long + "\n\n" + styled + " 日本語のテキスト"),
		"paragraph/width": NewParagraph(long).WithWidth(30),
		"badge":           NewBadge("日本語 " + styled).WithTone(ToneWarning),
		"chip":            NewChip("日本語 " + styled).WithTone(ToneSuccess),
		"keyhints":        NewKeyHints([]Pair{{Key: "up down", Value: "move"}, {Key: "enter", Value: styled}, {Value: long}}),
		"summary":         NewSummary([]Pair{{Value: 3, Key: "removed"}, {Value: styled, Key: "日本語"}, {Key: long}}),
		"rule":            NewRule().WithTitle("Results " + styled),
		"rule/width":      NewRule().WithTitle(long).WithWidth(30),
		"header":          NewHeader("deploy").WithBadge("acme").WithDescription(long),
		"section": NewSection("Runtime "+styled, long, NewTable(rows).WithHeader(true),
			NewSection("日本語", Info.Sprint(long))).WithHint("where this run happens"),
		"emptystate": NewEmptyState("No deployments yet " + styled).WithHint(long),
		"callout": NewCallout(long, NewTable(rows).WithHeader(true)).
			WithTitle("Heads up").WithTone(ToneWarning).WithHint(long),
		"callout/error": NewCalloutFromError(fmt.Errorf("deploy: %w", ErrorWithHint(errors.New(long), "Run it again"))),

		"meter": NewMeter(2.1, 6.2).WithLabel("日本語のディスク").WithHint(styled + " of the quota that was set for the team").
			WithWarningAt(0.3).WithDangerAt(0.9),
		"sparkline": NewSparkline([]float64{2, 3, -1, 8, 5, 0, 13, 21}).WithLabel("日本語 " + styled).
			WithValue("42 ms").WithHint("The file moved to the shared config in the last release."),
		"barchart": NewBarChart([]DataPoint{
			{Label: "日本語のサービス", Value: 1284}, {Label: styled, Value: -842, Tone: ToneWarning}, {Label: "short", Value: 7},
		}).WithLegend(true),
		"barchart/vertical": NewBarChart([]DataPoint{
			{Label: "日本語", Value: 128400}, {Label: styled, Value: -842}, {Label: "short", Value: 7},
		}).WithVertical(true).WithHeight(5),
		"barchart/grouped": NewBarChartFromSeries([]string{"日本語のサービス", styled}, []Series{
			{Label: "last week", Values: []float64{1104, 790.5}}, {Label: "this week " + styled, Values: []float64{1284}},
		}),
		"barchart/width": NewBarChart([]DataPoint{{Label: "eu-central-1", Value: 1284}, {Label: "us-east-1", Value: 842}}).WithWidth(24),
		"piechart": NewPieChart([]DataPoint{
			{Label: "日本語", Value: 48}, {Label: styled, Value: 27}, {Label: "The file moved to the shared config", Value: 15},
		}),
		"heatmap": NewHeatmap([][]float64{{1, 4, 9}, {2, 6}, {3, 5, 7}}).
			WithAxes([]string{"月曜日", styled, "Wed"}, []string{"日本語", "short", styled}).WithUnit("requests/s"),
		"heatmap/values":   NewHeatmap([][]float64{{1284, 4, 9}, {2, 6, 0.5}}).WithValues(true),
		"bigtext":          NewBigText(styled + " 日本語 Deploy the api"),
		"bigtext/gradient": NewBigText("Release 1.4.2").WithGradient(TonePrimary, ToneAccent, ToneSuccess),
	}
}

// zeroViewers returns the zero value of every static printer.
func zeroViewers() map[string]stringViewer {
	return map[string]stringViewer{
		"Table":       Table{},
		"Stack":       Stack{},
		"Columns":     Columns{},
		"KeyValue":    KeyValue{},
		"Definitions": Definitions{},
		"List":        List{},
		"Tree":        Tree{},
		"Checklist":   Checklist{},
		"Paragraph":   Paragraph{},
		"Badge":       Badge{},
		"Chip":        Chip{},
		"KeyHints":    KeyHints{},
		"Summary":     Summary{},
		"Section":     Section{},

		// The zero Meter is an empty meter at 0%, so it is not here.
		"Sparkline": Sparkline{},
		"BarChart":  BarChart{},
		"PieChart":  PieChart{},
		"Heatmap":   Heatmap{},
		"BigText":   BigText{},
	}
}

func TestViewerContract(t *testing.T) {
	for name, v := range contractViewers() {
		t.Run(name, func(t *testing.T) {
			for _, variant := range vttest.Variants() {
				for _, width := range []int{variant.Width, 40, 20, 13, 7, 3, 1} {
					out := variantOutput(io.Discard, variant).WithWidth(width)
					got := v.View(out.Canvas())

					if strings.HasSuffix(got, "\n") {
						t.Errorf("%s: View at width %d ends in a newline", variant.Name, width)
					}

					for line := range strings.SplitSeq(got, "\n") {
						if w := (layout.Ruler{}).Width(line); w > width {
							t.Errorf("%s: View at width %d has a line of %d cells: %q", variant.Name, width, w, line)
						}
					}

					if variant.Colors == vttest.NoColor {
						vttest.NoEscapes(t, got)
					} else {
						wellFormed(t, got)
					}
				}
			}

			// An unknown width fits nothing, so no cell is cut.
			if got := v.View(Canvas{}); strings.Contains(got, "…") && !strings.Contains(name, "width") {
				t.Errorf("View on the zero canvas cut a cell:\n%s", got)
			}
		})
	}
}

func TestViewerVerbs(t *testing.T) {
	for name, v := range contractViewers() {
		t.Run(name, func(t *testing.T) {
			// A destination of its own has printed nothing yet, so no blank
			// line of the top level goes in front.
			var own bytes.Buffer

			old := Default()
			SetDefault(old.WithStdout(&own))
			v.Render()
			SetDefault(old)

			if rendered, want := own.String(), v.String()+"\n"; rendered != want {
				t.Errorf("Render() printed %q; want String() and a newline, %q", rendered, want)
			}

			var plain bytes.Buffer

			n, err := v.WriteTo(&plain)
			if err != nil || n != int64(plain.Len()) {
				t.Errorf("WriteTo(buffer) = %d, %v; want %d, nil", n, err, plain.Len())
			}

			vttest.NoEscapes(t, plain.String())

			if !strings.HasSuffix(plain.String(), "\n") {
				t.Errorf("WriteTo(buffer) wrote %q; want a trailing newline", plain.String())
			}

			// An output as the writer prints like its Println, colors included.
			var viaWriteTo, viaPrintln bytes.Buffer

			colored := func(w io.Writer) *Output { return pinned(w).WithColorLevel(color.LevelTrueColor) }

			if _, err := v.WriteTo(colored(&viaWriteTo)); err != nil {
				t.Errorf("WriteTo(output) error = %v; want nil", err)
			}

			colored(&viaPrintln).Println(v)

			if viaWriteTo.String() != viaPrintln.String() {
				t.Errorf("WriteTo(output) wrote %q; want what Println prints, %q", viaWriteTo.String(), viaPrintln.String())
			}
		})
	}
}

func TestZeroValues(t *testing.T) {
	for name, v := range zeroViewers() {
		t.Run(name, func(t *testing.T) {
			if got := v.View(Canvas{}); got != "" {
				t.Errorf("zero %s: View(Canvas{}) = %q; want nothing", name, got)
			}

			_ = v.String()

			if _, err := v.WriteTo(io.Discard); err != nil {
				t.Errorf("zero %s: WriteTo(io.Discard) error = %v; want nil", name, err)
			}

			captureStdout(t, v.Render)
		})
	}

	// What is no Viewer has a zero value that does nothing, or the plain
	// thing, and a nil output is the default output everywhere.
	out := pinned(io.Discard)

	Status{}.WithOutput(out).Println("plain")
	_ = Status{}.WithOutput(nil).Sprint("plain")

	var handle RunningSpinner

	handle.Update("x")
	handle.SetHint("x")
	handle.Success()
	handle.Fail()
	handle.Warning()
	handle.Stop()

	if n, err := handle.Write([]byte("x")); n != 1 || err != nil {
		t.Errorf("zero RunningSpinner.Write = %d, %v; want 1, nil", n, err)
	}

	var nilHandle *RunningSpinner

	nilHandle.Stop()

	Spinner{}.WithOutput(out).Start().Stop()

	if err := (Spinner{}).WithOutput(out).RunContext(context.Background(), nil); err != nil {
		t.Errorf("zero Spinner.RunContext(ctx, nil) = %v; want nil", err)
	}

	// A zero prompt has no default, so a static output cannot answer it;
	// a zero pause goes on at once.
	if _, err := (Confirm{}).WithOutput(out).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("zero Confirm.Show() error = %v; want ErrNotInteractive", err)
	}

	if err := (Continue{}).WithOutput(nil).WithOutput(out).Show(); err != nil {
		t.Errorf("zero Continue.Show() = %v; want nil", err)
	}

	if _, err := (Input{}).WithOutput(out).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("zero Input.Show() error = %v; want ErrNotInteractive", err)
	}

	if _, err := (NumberInput[float64]{}).WithOutput(out).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("zero NumberInput.Show() error = %v; want ErrNotInteractive", err)
	}

	// A zero select has no options, so it has nothing to ask anywhere.
	if _, err := (Select[string]{}).WithOutput(nil).WithOutput(out).Show(); !errors.Is(err, ErrNoOptions) {
		t.Errorf("zero Select.Show() error = %v; want %v", err, ErrNoOptions)
	}

	if _, err := (MultiSelect[int]{}).WithOutput(out).Show(); !errors.Is(err, ErrNoOptions) {
		t.Errorf("zero MultiSelect.Show() error = %v; want %v", err, ErrNoOptions)
	}

	if (KeyMap{}).check() != nil || NewKeyMap().keys(ActionSubmit)[0] != "enter" {
		t.Errorf("zero KeyMap is not the default bindings")
	}

	var logger LogHandler

	if err := logger.WithOutput(out).Handle(context.Background(), slog.NewRecord(time.Time{}, slog.LevelInfo, "x", 0)); err != nil {
		t.Errorf("zero LogHandler.Handle = %v; want nil", err)
	}

	var bar RunningProgress

	bar.Add(1)
	bar.Set(1)
	bar.SetTotal(1)
	bar.Update("x")
	bar.SetHint("x")
	bar.Success()
	bar.Fail()
	bar.Warning()
	bar.Stop()

	if n, err := bar.Write([]byte("x")); n != 1 || err != nil {
		t.Errorf("zero RunningProgress.Write = %d, %v; want 1, nil", n, err)
	}

	if got, err := io.ReadAll(bar.Reader(strings.NewReader("x"))); string(got) != "x" || err != nil {
		t.Errorf("zero RunningProgress.Reader read %q, %v; want %q, nil", got, err, "x")
	}

	var nilBar *RunningProgress

	nilBar.Add(1)
	nilBar.Stop()

	Progress{}.WithOutput(out).Start().Stop()
	Progress{}.WithOutput(out).StartContext(context.Background()).Success()

	var area RunningArea

	area.Update("x")
	area.Stop()

	var nilArea *RunningArea

	nilArea.Update("x")
	nilArea.Stop()

	Area{}.WithOutput(out).Start().Stop()
	Area{}.WithOutput(out).StartContext(context.Background()).Stop()

	var flow RunningFlow

	flow.SetHint("x")
	flow.Success()
	flow.Fail()
	flow.Cancel()
	flow.Stop()

	var nilFlow *RunningFlow

	nilFlow.SetHint("x")
	nilFlow.Stop()

	Flow{}.WithOutput(out).Start().Stop()
	Flow{}.WithOutput(out).StartContext(context.Background()).Success()

	if err := (Flow{}).WithOutput(out).RunContext(context.Background(), nil); err != nil {
		t.Errorf("zero Flow.RunContext(ctx, nil) = %v; want nil", err)
	}

	var c Canvas

	if got := c.Sprint(ToneAccent, "x") + c.SprintStyle(Style{}, "y") + c.Truncate("z", 0); got != "xyz" {
		t.Errorf("zero Canvas styles and cuts to %q; want %q", got, "xyz")
	}

	if got := c.Glyph(Glyph(0)) + c.Glyph(Glyph(99)); got != "" {
		t.Errorf("Canvas.Glyph of no glyph = %q; want nothing", got)
	}

	var nilOutput *Output

	if nilOutput.WithWidth(10).Width() != 10 {
		t.Errorf("nil Output.WithWidth(10).Width() = %d; want 10", nilOutput.WithWidth(10).Width())
	}
}
