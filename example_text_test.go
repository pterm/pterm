package pterm_test

import (
	"errors"
	"fmt"
	"os"

	"github.com/pterm/pterm"
)

func ExampleStatus() {
	pterm.Info.WithHint("pid 4821").Println("Listening on :8080")
	pterm.Success.WithHint("1m 12s").Println("Deployed api to production")
	pterm.Warning.Printf("Certificate expires in %d days", 6)
	pterm.Debug.WithHint("key=build/3f9a2c1 age=41s").Println("Cache hit")
}

func ExampleStatus_error() {
	_, err := os.Open("config.yaml")
	if err != nil {
		// Error prints a block with the message, the hint and the chain of
		// wrapped errors.
		err = fmt.Errorf("could not read config.yaml: %w", err)
		pterm.Error.WithHint("Run acme doctor to see where acme looks for it").Println(err)
	}
}

func ExampleStatus_fatal() {
	if err := errors.New("no database configured"); err != nil {
		pterm.Fatal.Println(err) // prints the error block and exits with code 1
	}
}

func ExampleErrorWithHint() {
	load := func() error {
		_, err := os.Open("config.yaml")
		if err != nil {
			// The hint travels with the error to wherever it is printed.
			return pterm.ErrorWithHint(err, "Run acme init to create one")
		}

		return nil
	}

	if err := load(); err != nil {
		pterm.Error.Println(err)
	}
}

func ExampleNewStatus() {
	skipped := pterm.NewStatus(pterm.GlyphSkipped).WithHint("skipped")
	skipped.Println("Smoke tests")

	pending := pterm.NewStatus(pterm.GlyphPending)
	pending.Println("Deploy")

	// A failure in one line. pterm.Error prints a block.
	failed := pterm.NewStatus(pterm.GlyphError).WithHint("2 of 86 failed")
	failed.Println("Integration tests")
}

func ExampleStatus_WithMark() {
	starred := pterm.NewStatus(pterm.GlyphInfo).WithMark("★", "*").WithTone(pterm.ToneAccent)
	starred.Println("Pinned to the dashboard")
}

func ExampleStatus_Sprint() {
	// A status as content of a container.
	pterm.NewBox(
		pterm.Success.Sprint("5 of 5 replicas healthy"),
		pterm.Warning.Sprint("Certificate expires in 6 days"),
	).WithTitle("api").Render()
}

func ExampleParagraph() {
	pterm.NewParagraph("PTerm wraps this text at word boundaries so that it fits the terminal, " +
		"however narrow the window is. Styled words keep their style across line breaks.").
		WithWidth(60).
		Render()
}

func ExampleBadge() {
	pterm.Println(pterm.NewBadge("BETA").WithTone(pterm.ToneWarning), "Live reload")
}

func ExampleChip() {
	pterm.Println("api", pterm.NewChip("go"), pterm.NewChip("stable").WithTone(pterm.ToneSuccess))
}

func ExampleKeyHints() {
	pterm.NewKeyHints([]pterm.Pair{
		{Key: "up down", Value: "move"}, // drawn as ↑↓
		{Key: "enter", Value: "select"},
		{Key: "q", Value: "quit"},
		{Value: "updated 14:03:12"},
	}).Render()
}

func ExampleSummary() {
	pterm.NewSummary([]pterm.Pair{
		{Value: 3, Key: "removed"},
		{Value: 1, Key: "skipped"},
		{Value: "12.4 MB", Key: "freed"},
	}).Render()
}
