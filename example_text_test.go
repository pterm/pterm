package pterm_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pterm/pterm"
)

func ExampleStatus() {
	pterm.Info.WithHint("pid 4821").Println("Listening on :8080")
	pterm.Success.WithHint("1m 12s").Println("Deployed api to production")
	pterm.Warning.Printf("Certificate expires in %d days", 6)
	pterm.Debug.WithHint("key=build/3f9a2c1 age=41s").Println("Cache hit") // not printed without WithDebug

	// Output:
	// ● Listening on :8080  pid 4821
	// ✓ Deployed api to production  1m 12s
	// ▲ Certificate expires in 6 days
}

// openConfig fails like os.Open does for a file that is missing, with a
// message that is the same on every system.
func openConfig() error {
	return &fs.PathError{Op: "open", Path: "config.yaml", Err: fs.ErrNotExist}
}

func ExampleStatus_error() {
	if err := openConfig(); err != nil {
		// Error prints a block with the message, the hint and the chain of
		// wrapped errors.
		err = fmt.Errorf("could not read config.yaml: %w", err)
		pterm.Error.WithHint("Run acme doctor to see where acme looks for it").Println(err)
	}

	// Output:
	// ┃ ✗ Error
	// ┃ could not read config.yaml
	// ┃ → Run acme doctor to see where acme looks for it
	// ┃ caused by: open config.yaml
	// ┃ caused by: file does not exist
}

func ExampleStatus_fatal() {
	// A program ends here. The example swaps the exit function to go on.
	out := pterm.Default().WithExit(func(code int) { fmt.Println("exit code", code) })

	if err := errors.New("no database configured"); err != nil {
		pterm.Fatal.WithOutput(out).Println(err) // prints the error block and exits with code 1
	}

	// Output:
	// ┃ ✗ Fatal
	// ┃ no database configured
	// exit code 1
}

func ExampleErrorWithHint() {
	load := func() error {
		if err := openConfig(); err != nil {
			// The hint travels with the error to wherever it is printed.
			return pterm.ErrorWithHint(err, "Run acme init to create one")
		}

		return nil
	}

	if err := load(); err != nil {
		pterm.Error.Println(err)
	}

	// Output:
	// ┃ ✗ Error
	// ┃ open config.yaml
	// ┃ → Run acme init to create one
	// ┃ caused by: file does not exist
}

func ExampleNewStatus() {
	skipped := pterm.NewStatus(pterm.GlyphSkipped).WithHint("skipped")
	skipped.Println("Smoke tests")

	pending := pterm.NewStatus(pterm.GlyphPending)
	pending.Println("Deploy")

	// A failure in one line. pterm.Error prints a block.
	failed := pterm.NewStatus(pterm.GlyphError).WithHint("2 of 86 failed")
	failed.Println("Integration tests")

	// Output:
	// – Smoke tests  skipped
	// ○ Deploy
	// ✗ Integration tests  2 of 86 failed
}

func ExampleStatus_WithMark() {
	starred := pterm.NewStatus(pterm.GlyphInfo).WithMark("★", "*").WithTone(pterm.ToneAccent)
	starred.Println("Pinned to the dashboard")

	// Output:
	// ★ Pinned to the dashboard
}

func ExampleStatus_Sprint() {
	// A status as content of a container.
	pterm.NewBox(
		pterm.Success.Sprint("5 of 5 replicas healthy"),
		pterm.Warning.Sprint("Certificate expires in 6 days"),
	).WithTitle("api").Render()

	// Output:
	// ╭─ api ───────────────────────────╮
	// │ ✓ 5 of 5 replicas healthy       │
	// │ ▲ Certificate expires in 6 days │
	// ╰─────────────────────────────────╯
}

func ExampleParagraph() {
	pterm.NewParagraph("PTerm wraps this text at word boundaries so that it fits the terminal, " +
		"however narrow the window is. Styled words keep their style across line breaks.").
		WithWidth(60).
		Render()

	// Output:
	// PTerm wraps this text at word boundaries so that it fits the
	// terminal, however narrow the window is. Styled words keep
	// their style across line breaks.
}

func ExampleBadge() {
	// Without colors, as here, a badge is its label in capitals.
	pterm.Println(pterm.NewBadge("beta").WithTone(pterm.ToneWarning), "Live reload")

	// Output:
	// BETA Live reload
}

func ExampleChip() {
	pterm.Println("api", pterm.NewChip("go"), pterm.NewChip("stable").WithTone(pterm.ToneSuccess))

	// Output:
	// api [go] [stable]
}

func ExampleKeyHints() {
	pterm.NewKeyHints([]pterm.Pair{
		{Key: "up down", Value: "move"}, // drawn as ↑↓
		{Key: "enter", Value: "select"},
		{Key: "q", Value: "quit"},
		{Value: "updated 14:03:12"},
	}).Render()

	// Output:
	// ↑↓ move · enter select · q quit · updated 14:03:12
}

func ExampleSummary() {
	pterm.NewSummary([]pterm.Pair{
		{Value: 3, Key: "removed"},
		{Value: 1, Key: "skipped"},
		{Value: "12.4 MB", Key: "freed"},
	}).Render()

	// Output:
	// 3 removed · 1 skipped · 12.4 MB freed
}

func ExampleStatus_WithTitle() {
	// Text of several lines prints as a block. Its first line is the title,
	// unless the status has one.
	pterm.Warning.Println("Disk almost full\n/var is at 96%.")
	pterm.Info.WithTitle("Note").Println("Migrations run before the new version\nreceives traffic.")

	// Output:
	// ┃ ▲ Disk almost full
	// ┃ /var is at 96%.
	// ┃ ● Note
	// ┃ Migrations run before the new version
	// ┃ receives traffic.
}

func ExampleStatus_WithOutput() {
	var buf bytes.Buffer

	// A status for another output, kept as a value.
	saved := pterm.Success.WithOutput(pterm.New(&buf)).WithHint("cached")
	saved.Println("Saved")

	fmt.Print(buf.String())

	// Output:
	// ✓ Saved  cached
}
