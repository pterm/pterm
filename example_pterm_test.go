package pterm_test

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"

	"atomicgo.dev/color"
	"github.com/pterm/pterm"
)

func ExamplePrintln() {
	// Println keeps running spinners intact and renders printers it is given.
	pterm.Println("Listening on", pterm.Accent("localhost:8080"))
	pterm.Println(pterm.NewTable([][]string{{"api", "ready"}, {"worker", "starting"}}))

	// Output:
	// Listening on localhost:8080
	// api      ready
	// worker   starting
}

func ExampleNew() {
	// An isolated output for a buffer. A buffer is not a terminal, so the
	// table arrives as plain text.
	var buf bytes.Buffer

	out := pterm.New(&buf)

	table := pterm.NewTable([][]string{{"name", "state"}, {"api", "ready"}}).WithHeader(true)

	out.Println(table)                             // a printer
	pterm.Success.WithOutput(out).Println("Saved") // a status

	fmt.Print(buf.String())

	// Output:
	// NAME   STATE
	// ────────────
	// api    ready
	// ✓ Saved
}

func ExampleStack_WriteTo() {
	report := pterm.NewSection("Services",
		pterm.NewTable([][]string{{"name", "state"}, {"api", "ready"}}).WithHeader(true),
	)

	// Plain text at 80 columns, never with colors, whatever the terminal
	// and the environment of the program are. Pass the *os.File of a
	// report instead of os.Stdout to write one.
	if _, err := pterm.NewStack(report).WithWidth(80).WriteTo(os.Stdout); err != nil {
		pterm.Error.Println(err)
	}

	// Output:
	// Services
	//   NAME   STATE
	//   ────────────
	//   api    ready
}

func ExampleOutput_WithQuiet() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	// Wire the output to the flags --quiet and --verbose.
	quiet, verbose := true, false
	pterm.SetDefault(pterm.Default().WithQuiet(quiet).WithDebug(verbose))

	pterm.Info.Println("Reading input") // not printed
	pterm.Warning.Println("Disk is almost full")

	// Output:
	// ▲ Disk is almost full
}

func ExampleSetDefault() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	// A program whose stdout carries data for a pipe sends everything PTerm
	// prints to stderr with pterm.SetDefault(pterm.New(os.Stderr)). Here a
	// buffer stands in for stderr.
	var stderr bytes.Buffer

	pterm.SetDefault(pterm.New(&stderr))

	pterm.Info.Println("Reading input")
	fmt.Println("id,name")

	fmt.Print("stderr: ", stderr.String())

	// Output:
	// id,name
	// stderr: ● Reading input
}

func ExampleOutput_WithColorLevel() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	// Wire the output to a --no-color flag.
	noColor := true
	if noColor {
		pterm.SetDefault(pterm.Default().WithColorLevel(color.LevelMono))
	}

	fmt.Println(pterm.Default().ColorLevel())

	// Output:
	// mono
}

func ExampleTheme() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	// Keep the built-in palette and swap the brand color. Without colors,
	// as here, the header looks the same with any theme.
	brand := pterm.ThemeAuto().WithColor(pterm.TonePrimary, color.Hex(0xFF5C8A))
	pterm.SetDefault(pterm.Default().WithTheme(brand))

	pterm.NewHeader("release").WithBadge("ACME").Render()

	// Output:
	// ACME  release
	// ────────────────────────────────────────────────────────────────────────────────
}

func ExampleTone() {
	pterm.Println("Tests:", pterm.ToneSuccess.Sprint("12 passed"), pterm.ToneDanger.Sprintf("%d failed", 2))

	// Output:
	// Tests: 12 passed 2 failed
}

func ExampleTone_compare() {
	// Tones are comparable values: they work with ==, in a switch and as
	// map keys.
	word := func(tone pterm.Tone) string {
		switch tone {
		case pterm.ToneSuccess:
			return "passed"
		case pterm.ToneWarning, pterm.ToneDanger:
			return "to check"
		default:
			return ""
		}
	}

	counts := map[pterm.Tone]int{pterm.ToneSuccess: 12, pterm.ToneDanger: 2}
	for _, tone := range []pterm.Tone{pterm.ToneSuccess, pterm.ToneDanger} {
		pterm.Println(tone.Sprint(counts[tone], " ", word(tone)))
	}

	// Output:
	// 12 passed
	// 2 to check
}

func ExampleFixedTone() {
	// A color that must not follow the theme. Without colors, as here, a
	// badge is its label in capitals.
	orange := pterm.FixedTone(color.Hex(0xFF8C00))
	pterm.NewBadge("hot").WithTone(orange).Render()

	// Output:
	// HOT
}

func ExampleStyle() {
	title := pterm.NewStyle(pterm.TonePrimary).WithBold(true).WithUnderline(true)
	pterm.Println(title.Sprint("Release notes"))

	// Output:
	// Release notes
}

func ExampleAccent() {
	pterm.Printf("Wrote %s in %s\n", pterm.Accent("report.pdf"), pterm.Muted("1.2s"))
	pterm.Println("Run", pterm.Code("app login"), "first.", pterm.Bold("This cannot be undone."))

	// Output:
	// Wrote report.pdf in 1.2s
	// Run app login first. This cannot be undone.
}

func ExampleLink() {
	// On a terminal the text is the link. Where nobody can click, as here,
	// the address follows it.
	pterm.Println("Docs:", pterm.Link("pterm.sh", "https://pterm.sh"))

	// Output:
	// Docs: pterm.sh (https://pterm.sh)
}

// quota is a component of the program's own. View makes it a Viewer.
type quota struct {
	team        string
	used, limit float64
}

// View takes its colors, its glyphs and the width of text from the canvas,
// and passes the canvas on to the meter with the room that is left.
func (q quota) View(c pterm.Canvas) string {
	mark := c.Sprint(pterm.ToneSuccess, c.Glyph(pterm.GlyphSuccess))
	if q.used > q.limit {
		mark = c.Sprint(pterm.ToneDanger, c.Glyph(pterm.GlyphError))
	}
	// The name gets 12 cells at most; a longer one ends in an ellipsis.
	head := mark + " " + c.Truncate(q.team, 12) + "  "
	rest := c.WithWidth(c.Width() - c.Cells(head))

	return head + pterm.NewMeter(q.used, q.limit).View(rest)
}

func ExampleViewer() {
	// A Viewer goes wherever a printer goes: into Println and into
	// containers.
	pterm.Println(quota{team: "build", used: 412, limit: 500})
	pterm.NewBox(
		quota{team: "build", used: 412, limit: 500},
		quota{team: "deploy", used: 96, limit: 90},
	).WithTitle("Quotas").Render()

	// Output:
	// ✓ build  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁   82%
	// ╭─ Quotas ─────────────────────────────────╮
	// │ ✓ build  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁   82%  │
	// │ ✗ deploy  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  100% │
	// ╰──────────────────────────────────────────╯
}

func ExampleOutput_Canvas() {
	// Render a Viewer by hand, 40 columns wide, for the default output.
	c := pterm.Default().Canvas().WithWidth(40)
	text := quota{team: "build", used: 412, limit: 500}.View(c)

	pterm.Println(text)

	// Output:
	// ✓ build  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁   82%
}

func ExampleOutput() {
	// Send the standard logger through PTerm, so that its lines appear
	// above a running spinner instead of tearing it.
	log.SetOutput(pterm.Default())
	log.SetFlags(0)

	defer log.SetOutput(os.Stderr)

	s := pterm.NewSpinner("Syncing").Start()
	defer s.Stop()

	log.Println("fetched 120 objects")
	s.Success()

	// Output:
	// ○ Syncing
	// fetched 120 objects
	// ✓ Syncing
}

func ExampleGlyphs() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	// Replace one symbol and keep the rest of the table. The ASCII form is
	// used where the terminal cannot show Unicode.
	glyphs := pterm.GlyphsAuto().WithGlyph(pterm.GlyphSuccess, "√", "ok")
	pterm.SetDefault(pterm.Default().WithGlyphs(glyphs))

	pterm.Success.Println("Saved")

	// Output:
	// √ Saved
}

func ExampleOutput_testing() {
	// A hermetic output for a test: nothing is detected, nothing is read
	// from the environment.
	var buf bytes.Buffer

	out := pterm.New(&buf).
		WithColorLevel(color.LevelNone).
		WithTheme(pterm.ThemeDark()).
		WithGlyphs(pterm.GlyphsASCII()).
		WithEnvLook(false).
		WithWidth(80).
		WithHeight(24).
		WithMode(pterm.ModeStatic)

	pterm.Success.WithOutput(out).Println("Saved")
	fmt.Printf("%q\n", buf.String())

	// Output:
	// "+ Saved\n"
}

func ExampleOutput_WithSignalReraise() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	// The program handles Ctrl+C itself, so PTerm only restores the
	// terminal and leaves the signal to the handler.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	pterm.SetDefault(pterm.Default().WithSignalReraise(false))

	sync := func(ctx context.Context) error { return ctx.Err() }

	err := pterm.NewSpinner("Syncing").RunContext(ctx, sync)
	if err != nil {
		pterm.Warning.Println("Sync stopped")
	}

	// Output:
	// ○ Syncing
	// ✓ Syncing
}

// uptime is a component of the program's own. View makes it a Viewer.
type uptime struct {
	service string
	days    int
}

// View takes its colors, its glyphs and the width of text from the canvas.
func (u uptime) View(c pterm.Canvas) string {
	mark := c.Sprint(pterm.ToneSuccess, c.Glyph(pterm.GlyphSuccess))
	line := fmt.Sprint(mark, " ", u.service, "  ", c.Sprint(pterm.ToneFaint, "up ", u.days, " days"))

	return c.Truncate(line, c.Width())
}

func ExampleCanvas() {
	// A Viewer goes wherever a printer goes, at the width it is given.
	pterm.Println(uptime{service: "api", days: 41})
	fmt.Println(uptime{service: "scheduler", days: 3}.View(pterm.Default().Canvas().WithWidth(16)))

	// Output:
	// ✓ api  up 41 days
	// ✓ scheduler  up…
}

func ExampleClear() {
	// A slide show: each scene starts on an empty screen. In a pipe, in CI
	// or under a coding agent Clear does nothing, so a log keeps every
	// scene, one below the other.
	for _, scene := range []string{"Grind", "Brew", "Serve"} {
		pterm.Clear()
		pterm.NewSection(scene).Render()
		work()
	}

	// Output:
	// Grind
	//
	// Brew
	//
	// Serve
}
