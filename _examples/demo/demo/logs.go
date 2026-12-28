package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

// logs shows the lines a program writes while it works: status lines,
// log/slog records and a value printed for debugging.
//
// The lines go into the log window of brewctl. It keeps the lines of the
// whole chapter and counts them by level.
func logs(st *stage, o *order) error {
	st.title("Status and logs", "Status lines and a handler for log/slog")

	w := newLogWindow(st)

	_ = w.scene("Info, Success, Warning, Debug", "One line for each message", func() error {
		// WithOutput sends a line to another output. Here it is the log
		// window. In a pipe it is the normal output.
		pterm.Info.WithOutput(w.as(levelInfo)).WithHint("since 06:58").Println("Kitchen is open")
		st.p.wait(0.8)
		pterm.Success.WithOutput(w.as(levelSuccess)).Printf("Served order #%d\n", o.Number)
		st.p.wait(0.8)
		pterm.Warning.WithOutput(w.as(levelWarning)).WithHint("0.4 l left").Println("Oat milk is low")
		st.p.wait(0.8)
		pterm.Debug.WithOutput(w.as(levelDebug)).WithHint("ratio=1:16 water=94°C").Println("Recipe loaded")

		return nil
	}) // nothing in it fails

	_ = w.scene("LogHandler", "A handler for log/slog", func() error {
		// A program usually calls slog.SetDefault(slog.New(...)) at the
		// start of main. The handler prints on stderr of the output, so it
		// does not break a spinner or a flow that runs at the same time.
		log := slog.New(counter{pterm.NewLogHandler().WithMinLevel(slog.LevelDebug).WithOutput(w.as(levelNone)), w})

		log.Info("Order served", "order", o.Number, "cups", o.Cups)
		st.p.wait(0.8)
		log.Debug("Grinder idle", "after", 3*time.Second)
		st.p.wait(0.8)
		log.Error("No mug", "err", errors.New("mug \"world's best dev\" is in a meeting"))

		return nil
	}) // nothing in it fails

	// Inspect prints any value for debugging, with its types and fields.
	// pterm.Inspect prints on the default output, and Output.Inspect on
	// another output.
	return w.scene("Inspect", "Prints any Go value", func() error {
		w.as(levelNone).Inspect(*o)
		st.p.wait(2.5)

		return nil
	})
}

// The log window is logCols wide and shows the last logRows lines.
// logHeight is the height with the frame.
const (
	logCols   = 76
	logRows   = 14
	logHeight = logRows + 2
)

// A level is the kind of line that the log window counts.
type level int

const (
	levelNone level = iota
	levelInfo
	levelSuccess
	levelWarning
	levelError
	levelDebug
)

// A logWindow is a box that shows the last lines of the log, with a count
// of the lines of each level in its footer. An area draws it again for
// every line.
//
// The window is an io.Writer. An Output made with pterm.New writes to it,
// so every printer that takes an Output can print into the window.
type logWindow struct {
	st     *stage
	area   *pterm.RunningArea
	lines  []string
	counts map[level]int
	next   level
}

func newLogWindow(st *stage) *logWindow {
	return &logWindow{st: st, counts: map[level]int{}}
}

// scene plays a scene of the chapter in the window. The window shows the
// lines so far, and fn adds new ones.
func (w *logWindow) scene(name, note string, fn func() error) error {
	err := w.st.scene(name, note, logCols, logHeight, w.open, func() error {
		defer w.close()

		return fn()
	})
	w.st.p.wait(2.5)

	return err
}

// open shows the window with the lines it has so far.
func (w *logWindow) open() {
	if !w.st.centered {
		return
	}

	w.area = pterm.NewArea().Start()
	w.draw()
}

// close ends the area, and the window stays on the screen.
func (w *logWindow) close() {
	if w.area != nil {
		w.area.Stop()
	}
}

// as returns an output that writes into the window and counts the next
// line as l. Where the stage is not centered, it is the normal output.
func (w *logWindow) as(l level) *pterm.Output {
	if !w.st.centered {
		return pterm.Default()
	}

	w.next = l

	// The new output takes the colors of the terminal. Debug lines need
	// WithDebug on every output that prints them.
	return pterm.New(w).
		WithColorLevel(pterm.Default().ColorLevel()).
		WithWidth(logCols - 4).
		WithDebug(true)
}

// Write adds the lines of p to the window, one after the other.
func (w *logWindow) Write(p []byte) (int, error) {
	text := strings.TrimSuffix(string(p), "\n")

	for i, line := range strings.Split(text, "\n") {
		w.lines = append(w.lines, line)

		if i == 0 && w.next != levelNone {
			w.counts[w.next]++
		}

		w.draw()
		w.st.p.wait(0.08)
	}

	w.next = levelNone

	return len(p), nil
}

func (w *logWindow) draw() {
	shown := w.lines[max(0, len(w.lines)-logRows):]

	content := make([]any, 0, logRows)
	for _, line := range shown {
		content = append(content, line)
	}

	for range logRows - len(shown) {
		content = append(content, "")
	}

	c := pterm.Default().Canvas()
	count := func(l level, g pterm.Glyph, tone pterm.Tone, name string) string {
		return c.Sprint(tone, c.Glyph(g)) + fmt.Sprintf(" %d %s", w.counts[l], name)
	}

	footer := strings.Join([]string{
		count(levelInfo, pterm.GlyphInfo, pterm.ToneInfo, "info"),
		count(levelSuccess, pterm.GlyphSuccess, pterm.ToneSuccess, "success"),
		count(levelWarning, pterm.GlyphWarning, pterm.ToneWarning, "warning"),
		count(levelError, pterm.GlyphError, pterm.ToneDanger, "error"),
		count(levelDebug, pterm.GlyphDebug, pterm.ToneMuted, "debug"),
	}, "  ")

	w.area.Update(pterm.NewBox(pterm.NewStack(content...)).
		WithTitle("brewctl.log").
		WithFooter(footer).
		WithExpand(true).
		WithWidth(logCols))
}

// A counter is a slog.Handler that counts the records of each level in the
// log window and passes them on. It shows how a handler can wrap another.
type counter struct {
	slog.Handler

	w *logWindow
}

func (c counter) Handle(ctx context.Context, r slog.Record) error {
	switch {
	case r.Level >= slog.LevelError:
		c.w.next = levelError
	case r.Level >= slog.LevelWarn:
		c.w.next = levelWarning
	case r.Level >= slog.LevelInfo:
		c.w.next = levelInfo
	default:
		c.w.next = levelDebug
	}

	return c.Handler.Handle(ctx, r)
}
