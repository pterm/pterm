package pterm

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime/pprof"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// flowText runs show on a static output without colors of the given width
// and returns what it printed. It runs in a bubble of its own, so a flow
// that takes no fake time shows no elapsed time.
func flowText(t *testing.T, width int, show func(out *Output)) string {
	t.Helper()

	var buf bytes.Buffer

	synctest.Test(t, func(*testing.T) {
		show(pinned(&buf).WithWidth(width))
	})

	return buf.String()
}

// flowScreenIs fails the test unless the terminal shows want once the
// next frame is drawn, without the empty rows below.
func flowScreenIs(t *testing.T, vt *vttest.Terminal, when, want string) {
	t.Helper()

	if got := frame(vt); got != want {
		t.Errorf("screen %s:\n%s\nwant:\n%s", when, got, want)
	}
}

// flowLines joins lines with a newline after each, as a flow prints them.
func flowLines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func TestFlowEndings(t *testing.T) {
	errDeploy := errors.New("readiness probe failed")

	tests := []struct {
		name    string
		flow    Flow
		run     func(out *Output) error
		wantErr error
		want    string
	}{
		{
			"success", NewFlow("Deploy api"),
			func(*Output) error { return nil }, nil,
			flowLines("┌ Deploy api", "│", "└ Deploy api done"),
		},
		{
			"success text", NewFlow("Deploy api").WithSuccessText("Deployed api 1.4.2"),
			func(*Output) error { return nil }, nil,
			flowLines("┌ Deploy api", "│", "└ Deployed api 1.4.2"),
		},
		{
			"error", NewFlow("Deploy api"),
			func(*Output) error { return errDeploy }, errDeploy,
			flowLines("┌ Deploy api", "│", "└ Deploy api failed"),
		},
		{
			"fail text", NewFlow("Deploy api").WithFailText("Deploy failed"),
			func(*Output) error { return errDeploy }, errDeploy,
			flowLines("┌ Deploy api", "│", "└ Deploy failed"),
		},
		{
			"canceled prompt", NewFlow("Deploy api"),
			func(*Output) error { return fmt.Errorf("confirm: %w", ErrCanceled) }, ErrCanceled,
			flowLines("┌ Deploy api", "│", "└ Canceled"),
		},
		{
			"interrupted prompt", NewFlow("Deploy api"),
			func(*Output) error { return ErrInterrupted }, ErrInterrupted,
			flowLines("┌ Deploy api", "│", "└ Canceled"),
		},
		{
			"canceled context", NewFlow("Deploy api"),
			func(*Output) error { return fmt.Errorf("push: %w", context.Canceled) }, context.Canceled,
			flowLines("┌ Deploy api", "│", "└ Canceled"),
		},
		{
			"deadline", NewFlow("Deploy api"),
			func(*Output) error { return fmt.Errorf("push: %w", context.DeadlineExceeded) }, context.DeadlineExceeded,
			flowLines("┌ Deploy api", "│", "└ Timed out"),
		},
		{
			"elapsed time", NewFlow("Deploy api"),
			func(*Output) error { synctest.Sleep(2*time.Minute + 9*time.Second); return nil }, nil,
			flowLines("┌ Deploy api", "│", "└ Deploy api done  2m 9s"),
		},
		{
			"under a second", NewFlow("Deploy api"),
			func(*Output) error { synctest.Sleep(999 * time.Millisecond); return nil }, nil,
			flowLines("┌ Deploy api", "│", "└ Deploy api done"),
		},
		{
			"hint", NewFlow("Deploy api").WithHint("production, eu-central-1"),
			func(*Output) error { return nil }, nil,
			flowLines("┌ Deploy api  production, eu-central-1", "│", "└ Deploy api done"),
		},
		{
			"no title", NewFlow(""),
			func(*Output) error { return errDeploy }, errDeploy,
			flowLines("┌", "│", "└ Failed"),
		},
		{
			"zero flow", Flow{},
			func(*Output) error { return nil }, nil,
			flowLines("┌", "│", "└ Done"),
		},
		{
			"nil function", NewFlow("Deploy api"),
			nil, nil,
			flowLines("┌ Deploy api", "│", "└ Deploy api done"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error

			got := flowText(t, 80, func(out *Output) {
				var fn func() error
				if tt.run != nil {
					fn = func() error { return tt.run(out) }
				}

				err = tt.flow.WithOutput(out).Run(fn)
			})

			if !errors.Is(err, tt.wantErr) || (tt.wantErr == nil && err != nil) {
				t.Errorf("Run = %v; want %v", err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("Run printed:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestFlowHandle(t *testing.T) {
	tests := []struct {
		name string
		end  func(rf *RunningFlow)
		want string
	}{
		{"success", func(rf *RunningFlow) { rf.Success() }, "└ Deployed api 1.4.2"},
		{"success with a message", func(rf *RunningFlow) { rf.Success("Deployed ", 3, " services") }, "└ Deployed 3 services"},
		{"fail", func(rf *RunningFlow) { rf.Fail() }, "└ Deploy failed"},
		{"fail with a message", func(rf *RunningFlow) { rf.Fail("Rollout failed") }, "└ Rollout failed"},
		{"cancel", func(rf *RunningFlow) { rf.Cancel() }, "└ Canceled"},
		{"cancel with a message", func(rf *RunningFlow) { rf.Cancel("Aborted by the user") }, "└ Aborted by the user"},
		{"stop", (*RunningFlow).Stop, "└"},
		{"hint", func(rf *RunningFlow) { rf.SetHint("nothing was changed"); rf.Cancel() }, "└ Canceled  nothing was changed"},
		{"hint replaces the time", func(rf *RunningFlow) {
			synctest.Sleep(time.Minute)
			rf.SetHint("production still runs 1.4.1")
			rf.Fail()
		}, "└ Deploy failed  production still runs 1.4.1"},
		{"empty hint removes the time", func(rf *RunningFlow) {
			synctest.Sleep(time.Minute)
			rf.SetHint("")
			rf.Success()
		}, "└ Deployed api 1.4.2"},
		{"stop shows no time", func(rf *RunningFlow) { synctest.Sleep(time.Minute); rf.Stop() }, "└"},
		{"first ending wins", func(rf *RunningFlow) { rf.Fail(); rf.Success(); rf.Stop(); rf.SetHint("late") }, "└ Deploy failed"},
		{"message is one line", func(rf *RunningFlow) { rf.Success("Deployed\napi\x1b[2J") }, "└ Deployed api"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := flowText(t, 80, func(out *Output) {
				rf := NewFlow("Deploy api").
					WithSuccessText("Deployed api 1.4.2").
					WithFailText("Deploy failed").
					WithOutput(out).
					Start()
				tt.end(rf)
			})

			if want := flowLines("┌ Deploy api", "│", tt.want); got != want {
				t.Errorf("the handle printed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestFlowContext(t *testing.T) {
	t.Run("run until canceled", func(t *testing.T) {
		var err error

		got := flowText(t, 80, func(out *Output) {
			ctx, cancel := context.WithCancel(context.Background())

			err = NewFlow("Sync").WithOutput(out).RunContext(ctx, func(context.Context) error {
				cancel()
				Info.WithOutput(out).Println("still on the rail")

				return nil
			})
		})

		// The flow closes once fn has returned, and as canceled however
		// fn ended.
		if want := flowLines("┌ Sync", "│", "● still on the rail", "│", "└ Canceled"); err != nil || got != want {
			t.Errorf("RunContext = %v and printed:\n%s\nwant nil and:\n%s", err, got, want)
		}
	})

	t.Run("run past the deadline", func(t *testing.T) {
		var err error

		got := flowText(t, 80, func(out *Output) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			err = NewFlow("Sync").WithOutput(out).RunContext(ctx, func(ctx context.Context) error {
				<-ctx.Done()

				return ctx.Err()
			})
		})

		if want := flowLines("┌ Sync", "│", "└ Timed out  10s"); !errors.Is(err, context.DeadlineExceeded) || got != want {
			t.Errorf("RunContext = %v and printed:\n%s\nwant context.DeadlineExceeded and:\n%s", err, got, want)
		}
	})

	t.Run("run with a nil context and function", func(t *testing.T) {
		var err error

		got := flowText(t, 80, func(out *Output) {
			err = NewFlow("Sync").WithOutput(out).RunContext(nil, nil) //nolint:staticcheck // a nil context is what the test is about
		})

		if want := flowLines("┌ Sync", "│", "└ Sync done"); err != nil || got != want {
			t.Errorf("RunContext(nil, nil) = %v and printed:\n%s\nwant nil and:\n%s", err, got, want)
		}
	})

	t.Run("start until canceled", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			ctx, cancel := context.WithCancel(context.Background())

			rf := NewFlow("Sync").WithOutput(out).StartContext(ctx)

			cancel()
			synctest.Wait()

			// The flow is closed, so this line has no rail.
			Info.WithOutput(out).Println("after the flow")
			rf.Success()
		})

		if want := flowLines("┌ Sync", "│", "└ Canceled", "● after the flow"); got != want {
			t.Errorf("StartContext printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("start past the deadline", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()

			rf := NewFlow("Sync").WithOutput(out).StartContext(ctx)
			defer rf.Stop()

			synctest.Sleep(2 * time.Minute)
		})

		if want := flowLines("┌ Sync", "│", "└ Timed out  1m 0s"); got != want {
			t.Errorf("StartContext printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("start with a done context", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			rf := NewFlow("Sync").WithOutput(out).StartContext(ctx)
			Info.WithOutput(out).Println("after the flow")
			rf.Success()
		})

		if want := flowLines("┌ Sync", "│", "└ Canceled", "● after the flow"); got != want {
			t.Errorf("StartContext printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("start with a nil context", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			NewFlow("Sync").WithOutput(out).StartContext(nil).Success() //nolint:staticcheck // a nil context is what the test is about
		})

		if want := flowLines("┌ Sync", "│", "└ Sync done"); got != want {
			t.Errorf("StartContext(nil) printed:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestFlowPanic(t *testing.T) {
	var (
		recovered any
		buf       bytes.Buffer
	)

	synctest.Test(t, func(*testing.T) {
		out := pinned(&buf)

		func() {
			defer func() { recovered = recover() }()

			_ = NewFlow("Deploy api").WithOutput(out).Run(func() error {
				NewFlow("Migrate").WithOutput(out).Start()
				Info.WithOutput(out).Println("migrating")
				panic("boom")
			})
		}()

		Info.WithOutput(out).Println("after the panic")
	})

	if recovered != "boom" {
		t.Errorf("recover() = %v; want the panic of fn", recovered)
	}

	want := flowLines(
		"┌ Deploy api",
		"│",
		"│ ┌ Migrate",
		"│ │",
		"│ ● migrating",
		"│ │",
		"│ └",
		"│",
		"└ Deploy api failed",
		"● after the panic",
	)
	if got := buf.String(); got != want {
		t.Errorf("a panic in fn printed:\n%s\nwant:\n%s", got, want)
	}
}

func TestFlowRhythm(t *testing.T) {
	plan := NewTable([][]string{{"Change", "From", "To"}, {"version", "1.4.1", "1.4.2"}}).WithHeader(true)

	tests := []struct {
		name string
		show func(out *Output)
		want []string
	}{
		{
			"steps stay together",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				Success.WithOutput(out).Println("Pushed image")
			},
			[]string{"✓ Built image", "✓ Pushed image"},
		},
		{
			"a block between steps",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				out.Println(plan)
				Success.WithOutput(out).Println("Deployed")
			},
			[]string{
				"✓ Built image", "│",
				"│ CHANGE     FROM      TO", "│ ───────────────────────", "│ version   1.4.1   1.4.2", "│",
				"✓ Deployed",
			},
		},
		{
			"two blocks",
			func(out *Output) {
				out.Println(NewParagraph("First."))
				out.Println(NewParagraph("Second."))
			},
			[]string{"│ First.", "│", "│ Second."},
		},
		{
			"a section",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				out.Println(NewSection("Plan", plan))
			},
			[]string{
				"✓ Built image", "│",
				"│ Plan", "│ CHANGE     FROM      TO", "│ ───────────────────────", "│ version   1.4.1   1.4.2",
			},
		},
		{
			"a heading over steps",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				out.Println(NewSection("Rollout"))
				Success.WithOutput(out).Println("Applied 2 migrations")
				Success.WithOutput(out).Println("Rolled out")
			},
			[]string{"✓ Built image", "│", "│ Rollout", "✓ Applied 2 migrations", "✓ Rolled out"},
		},
		{
			"a heading over a block",
			func(out *Output) {
				out.Println(NewSection("Plan"))
				out.Println(plan)
				out.Println(NewSection("Next"))
			},
			[]string{
				"│ Plan", "│ CHANGE     FROM      TO", "│ ───────────────────────", "│ version   1.4.1   1.4.2", "│",
				"│ Next",
			},
		},
		{
			"plain text",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				out.Println("layer 3f9a2c1 pushed")
				fmt.Fprintln(out, "layer 77b0e4d pushed")
				Success.WithOutput(out).Println("Pushed image")
			},
			[]string{"✓ Built image", "│ layer 3f9a2c1 pushed", "│ layer 77b0e4d pushed", "✓ Pushed image"},
		},
		{
			"empty lines of the caller",
			func(out *Output) {
				out.Println()
				Success.WithOutput(out).Println("Built image")
				out.Println()
				out.Println()
				out.Println(plan)
				out.Print("\n\n")
				Success.WithOutput(out).Println("Deployed")
			},
			[]string{
				"✓ Built image", "│",
				"│ CHANGE     FROM      TO", "│ ───────────────────────", "│ version   1.4.1   1.4.2", "│",
				"✓ Deployed",
			},
		},
		{
			"empty lines around a block",
			func(out *Output) {
				out.Println("\n\nfirst\n\nsecond\n")
				out.Println(NewParagraph("block"))
			},
			[]string{"│ first", "│", "│ second", "│", "│ block"},
		},
		{
			"a block that renders nothing",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				out.Println(NewList(nil))
				Success.WithOutput(out).Println("Deployed")
			},
			[]string{"✓ Built image", "│", "✓ Deployed"},
		},
		{
			"a multi-line status is a block",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				Warning.WithOutput(out).Println("Heads up\nMigration 0042 rewrites the orders table.")
				Success.WithOutput(out).Println("Deployed")
			},
			[]string{
				"✓ Built image", "│",
				"│ ┃ ▲ Heads up", "│ ┃ Migration 0042 rewrites the orders table.", "│",
				"✓ Deployed",
			},
		},
		{
			"an error block",
			func(out *Output) {
				Error.WithOutput(out).Println(fmt.Errorf("replica did not become ready: %w", errors.New("HTTP 503")))
			},
			[]string{"│ ┃ ✗ Error", "│ ┃ replica did not become ready", "│ ┃ caused by: HTTP 503"},
		},
		{
			"a printer written to the output",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")

				if _, err := NewParagraph("Written with WriteTo.").WriteTo(out); err != nil {
					panic(err)
				}

				if _, err := NewSection("Rollout").WriteTo(out); err != nil {
					panic(err)
				}

				Success.WithOutput(out).Println("Deployed")
			},
			[]string{"✓ Built image", "│", "│ Written with WriteTo.", "│", "│ Rollout", "✓ Deployed"},
		},
		{
			"a nested flow is a block",
			func(out *Output) {
				Success.WithOutput(out).Println("Built image")
				NewFlow("Migrate").WithOutput(out).Start().Success("Migrated")
				Success.WithOutput(out).Println("Deployed")
			},
			[]string{"✓ Built image", "│", "│ ┌ Migrate", "│ │", "│ └ Migrated", "│", "✓ Deployed"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := flowText(t, 80, func(out *Output) {
				_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
					tt.show(out)

					return nil
				})
			})

			lines := append([]string{"┌ Deploy", "│"}, tt.want...)
			if tt.want[len(tt.want)-1] != "│" {
				lines = append(lines, "│")
			}

			if want := flowLines(append(lines, "└ Deploy done")...); got != want {
				t.Errorf("the flow printed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestFlowSnapshots(t *testing.T) {
	plan := NewTable([][]string{
		{"Change", "From", "To"},
		{"version", "1.4.1", "1.4.2"},
		{"replicas", "3", "5"},
	}).WithHeader(true)

	snapshot(t, "deploy", func(out *Output) {
		flow := NewFlow("Deploy api").
			WithHint("production, eu-central-1").
			WithSuccessText("Deployed api 1.4.2").
			WithOutput(out)

		_ = flow.Run(func() error {
			_ = NewSpinner("Building image").WithTimer(false).WithOutput(out).Run(func() error { return nil })
			Success.WithOutput(out).WithHint("12s").Println("Pushed ghcr.io/acme/api:1.4.2")
			out.Println(NewSection("Plan", plan))
			Warning.WithOutput(out).Println("Heads up\nMigration 0042 rewrites the orders table. Writes to it wait for about 20 seconds.")
			_, _ = NewConfirm("Deploy api to production?").WithDefault(true).WithOutput(out).Show()
			out.Println(NewSection("Rollout"))
			Success.WithOutput(out).WithHint("21.8s").Println("Applied 2 migrations")
			Success.WithOutput(out).WithHint("48s").Println("Rolled out 5 replicas")
			out.Println(NewSummary([]Pair{{Key: "replicas", Value: 5}, {Key: "migrations", Value: 2}, {Key: "errors", Value: 0}}))

			return nil
		})
	})

	snapshot(t, "failed", func(out *Output) {
		flow := NewFlow("Deploy api").WithHint("production").WithOutput(out).Start()
		defer flow.Stop()

		Success.WithOutput(out).WithHint("21.8s").Println("Applied 2 migrations")

		err := NewSpinner("Rolling out").WithTimer(false).WithTail(3).WithOutput(out).Run(func() error {
			return errors.New("readiness probe failed: HTTP 503")
		})

		Error.WithOutput(out).Println(ErrorWithHint(fmt.Errorf("replica api-9wq1z did not become ready: %w", err), "Run acme logs api-9wq1z to see why"))
		Success.WithOutput(out).WithHint("9s").Println("Rolled back to 1.4.1")
		flow.SetHint("production still runs 1.4.1")
		flow.Fail("Deploy failed")
	})

	snapshot(t, "kit", func(out *Output) {
		_ = NewFlow("Component tour").WithHint("the rail is column 0, content starts at column 2").WithOutput(out).Run(func() error {
			Info.WithOutput(out).WithHint("hint").Println("Info status line")
			Success.WithOutput(out).WithHint("hint").Println("Success status line")
			Warning.WithOutput(out).WithHint("hint").Println("Warning status line")
			Debug.WithOutput(out).Println("Debug status line", slog.String("key", "value"))
			NewStatus(GlyphSkipped).WithOutput(out).WithHint("not needed").Println("Skipped step")
			NewStatus(GlyphPending).WithOutput(out).Println("Pending step")
			Success.WithOutput(out).WithHint("the hint wraps with it").Println("A step whose text is too long for one line wraps under its own text, at column 2, and the rail keeps running beside every continuation line")
			out.Println(NewSection("Section heading", "Plain text and paragraphs stand at column 2."))
			out.Println(NewSection("Second-level heading").WithLevel(2))
			out.Println(NewCallout("A callout keeps its own bar next to the rail. Long text wraps inside the callout, so the bar and the rail both continue down the left side.").WithTitle("Note"))
			Error.WithOutput(out).Println(ErrorWithHint(fmt.Errorf("could not reach the registry: %w", errors.New("dial tcp 140.82.121.34:443: i/o timeout")), "Check the network or pass --registry"))
			out.Println(NewTable([][]string{{"Name", "Status", "Replicas"}, {"api", "running", "5"}, {"worker", "running", "3"}}).WithHeader(true))
			out.Println(NewKeyValue([]Pair{{Key: "Version", Value: "1.4.2", Hint: "released 2 hours ago"}, {Key: "Commit", Value: "3f9a2c1"}}))
			out.Println(NewTreeFromIndented("api\n  cmd\n    server\n  internal\n    http"))
			out.Println(NewListFromIndented("Build the image\nRun the migrations\n  schema first\n    in batches of 500"))
			out.Println(NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2"))
			out.Println(NewChecklist([]CheckItem{
				{Text: "Lint", State: CheckDone},
				{Text: "A checklist item with a long text that wraps around the width of the rail", State: CheckRunning},
			}))
			out.Println(NewEmptyState("No deployments yet").WithHint("An empty state with a long hint that wraps around the width of the rail"))
			out.Println(NewMeter(2.1, 6.2).WithLabel("Disk"))
			out.Println(NewSparkline([]float64{3, 5, 2, 8, 6, 9, 4}))
			out.Println(NewBarChart([]DataPoint{{Label: "api", Value: 41}, {Label: "worker", Value: 67}}))
			out.Println(NewHeader("deploy").WithBadge("acme"))
			out.Println(NewSection("Live"))
			_ = NewSpinner("Finished spinner").WithTimer(false).WithOutput(out).Run(func() error { return nil })
			NewProgress("Progress", 4).WithTimer(false).WithOutput(out).Start().Success("Finished progress")
			out.Println(NewSection("Prompts"))
			_, _ = NewConfirm("Confirm?").WithDefault(true).WithOutput(out).Show()
			_, _ = NewInput("Input").WithDefault("my-app").WithOutput(out).Show()
			_, _ = NewNumberInput[int]("Number input").WithDefault(5).WithOutput(out).Show()
			_ = NewContinue().WithOutput(out).Show()
			_, err := NewConfirm("A prompt without a default").WithOutput(out).Show()
			Error.WithOutput(out).Println(err)

			slog.New(NewLogHandler().WithTime(false).WithOutput(out)).Info("Server listening", "addr", ":8080")

			return nil
		})
	})
}

// The endings of a flow that state no success or failure, in every
// variant: the warning tone and the words.
func TestFlowEndingSnapshots(t *testing.T) {
	snapshot(t, "endings", func(out *Output) {
		NewFlow("Canceled").WithOutput(out).Start().Cancel()

		expired, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
		defer cancel()

		NewFlow("Timed out").WithOutput(out).StartContext(expired)

		NewFlow("Interrupted").WithOutput(out).Start()
		openRails.endAll(railInterrupted)

		NewFlow("Stopped").WithOutput(out).Start().Stop()
	})
}

func TestFlowWidth(t *testing.T) {
	var widths []int

	got := flowText(t, 40, func(out *Output) {
		widths = append(widths, out.Width())

		rf := NewFlow("Outer").WithOutput(out).Start()
		widths = append(widths, out.Width(), out.WithStdout(io.Discard).Width())

		inner := NewFlow("Inner").WithOutput(out).Start()
		widths = append(widths, out.Width())

		// A box gets the width the rails leave, and its content the width
		// inside the box.
		out.Println(NewBox(NewRule()))

		inner.Stop()

		widths = append(widths, out.Width())

		rf.Stop()

		widths = append(widths, out.Width())
	})

	// An output on another writer has no rail.
	if want := []int{40, 38, 40, 36, 38, 40}; fmt.Sprint(widths) != fmt.Sprint(want) {
		t.Errorf("Output.Width outside, in a flow, on another writer, in a nested flow and after = %v; want %v", widths, want)
	}

	want := flowLines(
		"┌ Outer",
		"│",
		"│ ┌ Inner",
		"│ │",
		"│ │ ╭──────────────────────────────────╮",
		"│ │ │ ──────────────────────────────── │",
		"│ │ ╰──────────────────────────────────╯",
		"│ │",
		"│ └",
		"│",
		"└",
	)
	if got != want {
		t.Errorf("a box in a nested flow printed:\n%s\nwant:\n%s", got, want)
	}

	t.Run("unknown width", func(t *testing.T) {
		var width int

		got := flowText(t, 0, func(out *Output) {
			_ = NewFlow("Outer").WithOutput(out).Run(func() error {
				width = out.Width()
				Success.WithOutput(out).Println(strings.Repeat("long ", 19) + "long")

				return nil
			})
		})

		if width != 0 {
			t.Errorf("Output.Width in a flow of unknown width = %d; want 0", width)
		}

		if want := flowLines("┌ Outer", "│", "✓ "+strings.Repeat("long ", 19)+"long", "│", "└ Outer done"); got != want {
			t.Errorf("a long step at an unknown width printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("narrow", func(t *testing.T) {
		got := flowText(t, 12, func(out *Output) {
			_ = NewFlow("Deploy the api to production").WithHint("eu").WithOutput(out).Run(func() error {
				Success.WithOutput(out).Println("Built the image")
				out.Println(NewParagraph("Plain text wraps behind the rail."))

				return nil
			})
		})

		want := flowLines(
			"┌ Deploy the",
			"│ api to",
			"│ production",
			"│ eu",
			"│",
			"✓ Built the",
			"│ image",
			"│",
			"│ Plain text",
			"│ wraps",
			"│ behind the",
			"│ rail.",
			"│",
			"└ Deploy the",
			"  api to",
			"  production",
			"  done",
		)
		if got != want {
			t.Errorf("a flow 12 columns wide printed:\n%s\nwant:\n%s", got, want)
		}
	})
}

// Only what is printed straight onto the rail joins it. A section on the
// rail does not indent, a nested list keeps its steps, and content inside
// a container lays out as it does anywhere.
func TestFlowIndent(t *testing.T) {
	got := flowText(t, 40, func(out *Output) {
		_ = NewFlow("Indent").WithOutput(out).Run(func() error {
			out.Println(NewSection("Plan", NewSection("Steps", NewListFromIndented("Build\n  schema first\nRun"))))
			out.Println(NewBox(NewSection("Plan", "in a box")))
			Success.WithOutput(out).Println("Done")
			out.Println(NewBox(Success.WithOutput(out).Sprint("a status in a box")))

			return nil
		})
	})

	want := flowLines(
		"┌ Indent",
		"│",
		"│ Plan",
		"│ Steps",
		"│ • Build",
		"│   – schema first",
		"│ • Run",
		"│",
		"│ ╭────────────╮",
		"│ │ Plan       │",
		"│ │   in a box │",
		"│ ╰────────────╯",
		"│",
		"✓ Done",
		"│",
		"│ ╭─────────────────────╮",
		"│ │ ✓ a status in a box │",
		"│ ╰─────────────────────╯",
		"│",
		"└ Indent done",
	)
	if got != want {
		t.Errorf("containers in a flow printed:\n%s\nwant:\n%s", got, want)
	}
}

func TestFlowNesting(t *testing.T) {
	t.Run("outer closes inner", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			outer := NewFlow("Outer").WithOutput(out).Start()
			inner := NewFlow("Inner").WithOutput(out).Start()
			innermost := NewFlow("Innermost").WithOutput(out).Start()

			Info.WithOutput(out).Println("deep")
			outer.Success()

			// The inner flows closed with the outer one.
			inner.Success()
			innermost.Fail()
			Info.WithOutput(out).Println("after")
		})

		want := flowLines(
			"┌ Outer",
			"│",
			"│ ┌ Inner",
			"│ │",
			"│ │ ┌ Innermost",
			"│ │ │",
			"│ │ ● deep",
			"│ │ │",
			"│ │ └",
			"│ │",
			"│ └",
			"│",
			"└ Outer done",
			"● after",
		)
		if got != want {
			t.Errorf("closing the outer flow printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("inner closes alone", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			outer := NewFlow("Outer").WithOutput(out).Start()
			first := NewFlow("First").WithOutput(out).Start()
			second := NewFlow("Second").WithOutput(out).Start()

			// The first inner flow closes the second, which it holds.
			first.Cancel()
			second.Success()
			Info.WithOutput(out).Println("back on the outer rail")
			outer.Success()
		})

		want := flowLines(
			"┌ Outer",
			"│",
			"│ ┌ First",
			"│ │",
			"│ │ ┌ Second",
			"│ │ │",
			"│ │ └",
			"│ │",
			"│ └ Canceled",
			"│",
			"● back on the outer rail",
			"│",
			"└ Outer done",
		)
		if got != want {
			t.Errorf("closing the inner flows printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("other goroutine", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			outer := NewFlow("Outer").WithOutput(out).Start()
			done := make(chan struct{})

			go func() {
				defer close(done)

				_ = NewFlow("Worker").WithOutput(out).Run(func() error {
					Info.WithOutput(out).Println("from the worker")

					return nil
				})
			}()

			<-done
			outer.Success()
		})

		want := flowLines(
			"┌ Outer",
			"│",
			"│ ┌ Worker",
			"│ │",
			"│ ● from the worker",
			"│ │",
			"│ └ Worker done",
			"│",
			"└ Outer done",
		)
		if got != want {
			t.Errorf("a flow of another goroutine printed:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestFlowOutputs(t *testing.T) {
	t.Run("two writers", func(t *testing.T) {
		var mine, other bytes.Buffer

		synctest.Test(t, func(t *testing.T) {
			out := pinned(&mine)
			elsewhere := pinned(&other)

			_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
				Info.WithOutput(elsewhere).Println("not on the rail")
				elsewhere.Println(NewParagraph("full width"))

				return nil
			})

			if w := elsewhere.Width(); w != 80 {
				t.Errorf("Width of another output during a flow = %d; want 80", w)
			}
		})

		if want := flowLines("┌ Deploy", "│", "└ Deploy done"); mine.String() != want {
			t.Errorf("the flow printed:\n%s\nwant:\n%s", mine.String(), want)
		}

		if want := flowLines("● not on the rail", "full width"); other.String() != want {
			t.Errorf("the other output printed:\n%s\nwant:\n%s", other.String(), want)
		}
	})

	t.Run("derived outputs", func(t *testing.T) {
		got := flowText(t, 80, func(out *Output) {
			_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
				Info.WithOutput(out.WithDebug(false)).Println("derived")

				// Warnings take the stderr writer, which is the same here.
				Warning.WithOutput(out).Println("on stderr")

				return nil
			})
		})

		if want := flowLines("┌ Deploy", "│", "● derived", "▲ on stderr", "│", "└ Deploy done"); got != want {
			t.Errorf("derived outputs printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("same file", func(t *testing.T) {
		// Two handles of one file stand for stdout and stderr of a program
		// whose output goes to one log, as in CI.
		dir, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}

		defer dir.Close()

		stdout, err := dir.OpenFile("log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}

		defer stdout.Close()

		stderr, err := dir.OpenFile("log", os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}

		defer stderr.Close()

		synctest.Test(t, func(*testing.T) {
			out := pinned(stdout).WithStderr(stderr)

			_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
				Success.WithOutput(out).Println("Built image")
				Warning.WithOutput(out).Println("Heads up\nThe orders table is rewritten.")
				Error.WithOutput(out).Println("replica did not become ready")

				return nil
			})
		})

		got, err := dir.ReadFile("log")
		if err != nil {
			t.Fatal(err)
		}

		want := flowLines(
			"┌ Deploy",
			"│",
			"✓ Built image",
			"│",
			"│ ┃ ▲ Heads up",
			"│ ┃ The orders table is rewritten.",
			"│",
			"│ ┃ ✗ Error",
			"│ ┃ replica did not become ready",
			"│",
			"└ Deploy done",
		)
		if string(got) != want {
			t.Errorf("a flow with stdout and stderr in one file printed:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("same terminal", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			vt := vttest.NewTerminal(t, 40, 12)
			out := pinned(vt).WithWidth(0)

			// An output made by itself for the same terminal shares its
			// screen, so the rail runs past its lines too.
			own := pinned(vt).WithWidth(0)

			rf := NewFlow("Deploy").WithOutput(out).Start()
			Info.WithOutput(own).Println("another output")
			own.Println("plain text")

			// What reaches the terminal without PTerm knows no rail.
			fmt.Fprintln(vt, "raw")
			Info.WithOutput(out).Println("back on the rail")
			rf.Success()

			flowScreenIs(t, vt, "after the flow", "┌ Deploy\n│\n● another output\n│ plain text\nraw\n● back on the rail\n│\n└ Deploy done")
		})
	})
}

func TestFlowQuiet(t *testing.T) {
	var buf bytes.Buffer

	synctest.Test(t, func(t *testing.T) {
		out := pinned(&buf).WithQuiet(true)
		ran := false

		err := NewFlow("Deploy").WithOutput(out).Run(func() error {
			ran = true

			Info.WithOutput(out).Println("quiet")
			Warning.WithOutput(out).Println("loud")

			return ErrCanceled
		})
		if !errors.Is(err, ErrCanceled) || !ran {
			t.Errorf("Run on a quiet output = %v, ran %t; want ErrCanceled and the function called", err, ran)
		}

		rf := NewFlow("Deploy").WithOutput(out).Start()
		rf.SetHint("hint")
		rf.Success()
	})

	if want := "▲ loud\n"; buf.String() != want {
		t.Errorf("a quiet output printed %q; want only the warning, %q", buf.String(), want)
	}
}

func TestFlowZero(t *testing.T) {
	var rf RunningFlow

	rf.SetHint("hint")
	rf.Success("done")
	rf.Fail()
	rf.Cancel()
	rf.Stop()

	var nilFlow *RunningFlow

	nilFlow.SetHint("hint")
	nilFlow.Success()
	nilFlow.Stop()

	got := flowText(t, 80, func(out *Output) {
		Flow{}.WithOutput(out).Start().Stop()
	})

	if want := flowLines("┌", "│", "└"); got != want {
		t.Errorf("the zero Flow printed:\n%s\nwant:\n%s", got, want)
	}
}

func TestFlowFatal(t *testing.T) {
	code := -1

	got := flowText(t, 80, func(out *Output) {
		out = out.WithExit(func(c int) { code = c })

		_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
			NewFlow("Migrate").WithOutput(out).Start()
			Fatal.WithOutput(out).Println("disk full")

			return nil
		})
	})

	want := flowLines(
		"┌ Deploy",
		"│",
		"│ ┌ Migrate",
		"│ │",
		"│ │ ┃ ✗ Fatal",
		"│ │ ┃ disk full",
		"│ │",
		"│ └ Migrate failed",
		"│",
		"└ Deploy failed",
	)
	if code != 1 || got != want {
		t.Errorf("Fatal in a flow exited with %d and printed:\n%s\nwant 1 and:\n%s", code, got, want)
	}
}

func TestFlowLive(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 50, 24)

		rf := NewFlow("Deploy api").WithHint("production").WithOutput(out).Start()
		Success.WithOutput(out).WithHint("42s").Println("Built image")

		push := NewSpinner("Pushing image").WithTail(3).WithOutput(out).Start()

		synctest.Sleep(1500 * time.Millisecond)
		fmt.Fprintln(push, "layer 3f9a2c1 pushed")
		fmt.Fprintln(push, "layer 77b0e4d pushed")

		flowScreenIs(t, vt, "while the spinner runs", strings.Join([]string{
			"┌ Deploy api  production",
			"│",
			"✓ Built image  42s",
			"⠇ Pushing image  1.5s",
			"│   layer 3f9a2c1 pushed",
			"│   layer 77b0e4d pushed",
		}, "\n"))

		// Output during the animation lands above the live line, in the
		// rhythm of the rail.
		out.Println(NewParagraph("A block printed meanwhile."))
		push.Success("Pushed image")

		bar := NewProgress("Rolling out", 5).WithTimer(false).WithOutput(out).Start()
		check := NewSpinner("Health checks").WithTimer(false).WithOutput(out).Start()

		bar.Add(2)
		synctest.Sleep(time.Second)

		barLastLineIs(t, vt, "with two live lines", "⠋ Health checks")

		bar.Success("Rolled out")
		check.Fail("Health checks failed")

		area := NewArea().WithOutput(out).Start()
		area.Update("CPU   42%")
		synctest.Sleep(time.Second)
		area.Stop()

		synctest.Sleep(time.Second)
		rf.Success("Deployed api 1.4.2")

		flowScreenIs(t, vt, "after the flow", strings.Join([]string{
			"┌ Deploy api  production",
			"│",
			"✓ Built image  42s",
			"│",
			"│ A block printed meanwhile.",
			"│",
			"✓ Pushed image  1.5s",
			"✓ Rolled out  2 of 5",
			"✗ Health checks failed",
			"│",
			"│ CPU   42%",
			"│",
			"└ Deployed api 1.4.2  4.5s",
		}, "\n"))
	})
}

func TestFlowPrompts(t *testing.T) {
	t.Run("answered", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, 50, 12)

			done := make(chan error, 1)

			go func() {
				done <- NewFlow("Deploy api").WithOutput(out).Run(func() error {
					out.Println(NewParagraph("The plan."))

					ok, err := NewConfirm("Deploy api to production?").WithOutput(out).Show()
					if err != nil {
						return err
					}

					if !ok {
						return ErrCanceled
					}

					return NewContinue().WithOutput(out).Show()
				})
			}()

			if got, want := frame(vt), "┌ Deploy api\n│\n│ The plan.\n│\n? Deploy api to production?  y/n"; got != want {
				t.Errorf("the open prompt:\n%s\nwant:\n%s", got, want)
			}

			vt.Send("y")

			if got, want := frame(vt), "┌ Deploy api\n│\n│ The plan.\n│\n✓ Deploy api to production?  yes\n❯ Press enter to continue"; got != want {
				t.Errorf("after the answer:\n%s\nwant:\n%s", got, want)
			}

			vt.Send(vttest.Enter)

			if err := <-done; err != nil {
				t.Errorf("Run = %v; want nil", err)
			}

			if got, want := frame(vt), "┌ Deploy api\n│\n│ The plan.\n│\n✓ Deploy api to production?  yes\n│\n└ Deploy api done"; got != want {
				t.Errorf("after the flow:\n%s\nwant:\n%s", got, want)
			}
		})
	})

	for _, tt := range []struct {
		name string
		key  vttest.Keys
	}{
		{"esc", escKey},
		{"ctrl+c", vttest.CtrlC},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 50, 12)

				vt.Queue(tt.key)

				err := NewFlow("Deploy api").WithOutput(out).Run(func() error {
					_, err := NewConfirm("Deploy api to production?").WithOutput(out).Show()

					return err
				})
				if !errors.Is(err, ErrCanceled) && !errors.Is(err, ErrInterrupted) {
					t.Errorf("Run after %q = %v; want ErrCanceled or ErrInterrupted", tt.key, err)
				}

				if got, want := frame(vt), "┌ Deploy api\n│\n▲ Deploy api to production?  canceled\n│\n└ Canceled"; got != want {
					t.Errorf("after %q:\n%s\nwant:\n%s", tt.key, got, want)
				}
			})
		})
	}

	t.Run("invalid", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, 50, 12)

			rf := NewFlow("Configure").WithOutput(out).Start()
			defer rf.Stop()

			go func() {
				_, _ = NewNumberInput[int]("Replicas").WithRange(1, 10).WithOutput(out).Show() // ends with the input
			}()

			vt.Send("4", "2", vttest.Enter)

			if got, want := frame(vt), "┌ Configure\n│\n? Replicas  42\n│ ✗ Enter a number from 1 to 10"; got != want {
				t.Errorf("an invalid answer:\n%s\nwant:\n%s", got, want)
			}

			vt.CloseInput()
			synctest.Wait()
		})
	})

	t.Run("static", func(t *testing.T) {
		var err error

		got := flowText(t, 80, func(out *Output) {
			err = NewFlow("Deploy api").WithOutput(out).Run(func() error {
				if _, migrateErr := NewConfirm("Run the migrations?").WithDefault(true).WithOutput(out).Show(); migrateErr != nil {
					return migrateErr
				}

				_, deployErr := NewConfirm("Deploy api to production?").WithOutput(out).Show()

				return deployErr
			})
		})

		if want := flowLines("┌ Deploy api", "│", "✓ Run the migrations?  yes  default", "│", "└ Deploy api failed"); !errors.Is(err, ErrNotInteractive) || got != want {
			t.Errorf("Run on a static output = %v and printed:\n%s\nwant ErrNotInteractive and:\n%s", err, got, want)
		}
	})
}

func TestFlowInterrupted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 12)

		outer := NewFlow("Deploy").WithOutput(out).Start()
		inner := NewFlow("Upload").WithOutput(out).Start()

		first := NewSpinner("Uploading").WithTimer(false).WithOutput(out).Start()
		second := NewProgress("Indexing", 4).WithTimer(false).WithOutput(out).Start()

		synctest.Sleep(time.Second)

		// What the screen does when SIGINT arrives, without the signal:
		// each live printer runs its callback.
		for _, r := range []interface{ finish(ending, []any) }{first.line, second.line} {
			r.finish(endInterrupted, nil)
			out.target(streamOut).shared.interrupted()
		}

		first.Success()
		inner.Success()
		outer.Success()

		flowScreenIs(t, vt, "after the interrupt", strings.Join([]string{
			"┌ Deploy",
			"│",
			"│ ┌ Upload",
			"│ │",
			"│ ▲ Uploading  interrupted",
			"│ ▲ Indexing  interrupted",
			"│ │",
			"│ └ Interrupted  1.0s",
			"│",
			"└ Interrupted  1.0s",
		}, "\n"))
	})
}

func TestFlowLeavesNoGoroutine(t *testing.T) {
	// synctest fails the test for a goroutine of the bubble that is still
	// blocked when the function returns.
	for _, end := range []func(context.CancelFunc, *RunningFlow){
		func(_ context.CancelFunc, rf *RunningFlow) { rf.Success() },
		func(_ context.CancelFunc, rf *RunningFlow) { rf.Fail() },
		func(_ context.CancelFunc, rf *RunningFlow) { rf.Cancel() },
		func(_ context.CancelFunc, rf *RunningFlow) { rf.Stop() },
		func(cancel context.CancelFunc, _ *RunningFlow) { cancel() },
		func(_ context.CancelFunc, _ *RunningFlow) { synctest.Sleep(time.Hour) },
	} {
		synctest.Test(t, func(t *testing.T) {
			out, _ := liveOutput(t, 40, 6)

			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			rf := NewFlow("Deploy").WithOutput(out).StartContext(ctx)
			s := NewSpinner("Working").WithOutput(out).Start()

			synctest.Sleep(300 * time.Millisecond)
			s.Success()
			end(cancel, rf)
			synctest.Wait()
			rf.Stop()
		})
	}
}

func TestFlowThreads(t *testing.T) {
	noTaskbar(t)

	threads := pprof.Lookup("threadcreate")
	before := threads.Count()

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 60, 6)

		for range 200 {
			_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
				return NewSpinner("Building").WithOutput(out).Run(func() error {
					synctest.Sleep(100 * time.Millisecond)

					return nil
				})
			})
		}
	})

	if grown := threads.Count() - before; grown > 20 {
		t.Errorf("200 flows created %d OS threads; want at most 20", grown)
	}
}

func FuzzFlow(f *testing.F) {
	f.Add("Deploy api", "production", "Built image", 40)
	f.Add("", "", "", 0)
	f.Add("界界界界界界", "\x1b[31mred\x1b[0m", "line\nbreak\ttab", 3)
	f.Add(strings.Repeat("long ", 30), "hint", strings.Repeat("x", 200), 1)

	f.Fuzz(func(t *testing.T, title, hint, text string, width int) {
		width = max(min(width, 200), 0)

		var buf bytes.Buffer

		out := pinned(&buf).WithWidth(width)
		rf := NewFlow(title).WithHint(hint).WithOutput(out).Start()
		Success.WithOutput(out).Println(text)
		out.Println(NewParagraph(text))
		NewFlow(text).WithOutput(out).Start().Fail(text)
		rf.Success(text)

		// Caller text reaches an output without colors as text.
		if !vttest.NoEscapes(t, buf.String()) || strings.ContainsAny(buf.String(), "\x07\r\u009b") {
			t.Errorf("the flow of %q printed control characters: %q", title, buf.String())
		}

		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		if !strings.HasPrefix(lines[0], "┌") || !strings.HasPrefix(lines[len(lines)-1], "└") && !strings.HasPrefix(lines[len(lines)-1], "  ") {
			t.Errorf("the flow of %q printed:\n%s\nwant a start line and an end line", title, buf.String())
		}

		// Each of the two rails takes two cells, and the text keeps one.
		limit := max(width, 2*railWidth+1)

		for _, line := range lines {
			if width > 0 && out.Canvas().Cells(line) > limit {
				t.Errorf("line %q is %d cells wide; want at most %d", line, out.Canvas().Cells(line), limit)
			}
		}
	})
}

// unfinishedChild makes the test binary print a line without its newline
// inside a flow and exit without closing the flow, for
// TestFlowUnfinishedLine. It is a flag and not a variable of the
// environment, which TestMain clears.
var unfinishedChild = flag.Bool("pterm.unfinished-child", false, "print an unfinished line in a flow and exit")

// A line without its newline shows at once behind the rail, as a question
// before a read of the input does, and stays when the program ends with
// the flow open.
func TestFlowUnfinishedLine(t *testing.T) {
	if *unfinishedChild {
		NewFlow("Deploy").WithOutput(New(os.Stdout).WithEnvLook(false)).Start()
		New(os.Stdout).Print("Enter the name: ")
		os.Exit(0)
	}

	var buf bytes.Buffer

	synctest.Test(t, func(t *testing.T) {
		out := pinned(&buf)

		rf := NewFlow("Deploy").WithOutput(out).Start()
		out.Print("Enter the name: ")

		if got, want := buf.String(), "┌ Deploy\n│\n│ Enter the name: "; got != want {
			t.Errorf("the flow shows %q before the newline; want %q", got, want)
		}

		out.Println("api")
		rf.Stop()
	})

	if got, want := buf.String(), flowLines("┌ Deploy", "│", "│ Enter the name: api", "│", "└"); got != want {
		t.Errorf("the flow printed:\n%s\nwant:\n%s", got, want)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	got, err := exec.CommandContext(ctx, self, "-test.run=^TestFlowUnfinishedLine$", "-pterm.unfinished-child").Output() //nolint:gosec // the test binary runs itself
	if err != nil {
		t.Fatalf("child: %v", err)
	}

	if want := "┌ Deploy\n│\n│ Enter the name: "; string(got) != want {
		t.Errorf("a program that ends with the flow open leaves %q; want %q", got, want)
	}
}

func TestFlowText(t *testing.T) {
	tests := []struct {
		name string
		show func(out *Output)
		want []string
	}{
		{
			"a write that starts with a line break",
			func(out *Output) {
				fmt.Fprint(out, "line one")
				fmt.Fprint(out, "\nline two\n")
			},
			[]string{"│ line one", "│ line two"},
		},
		{
			"a line ended by a write of its own",
			func(out *Output) {
				out.Print("x")
				out.Print("\n")
				out.Println(NewParagraph("block"))
			},
			[]string{"│ x", "│", "│ block"},
		},
		{
			"an unfinished line before a block",
			func(out *Output) {
				out.Print("partial ")
				out.Println(NewParagraph("block"))
			},
			[]string{"│ partial ", "│", "│ block"},
		},
		{
			"an unfinished line before a status",
			func(out *Output) {
				out.Print("partial")
				Success.WithOutput(out).Println("done")
			},
			[]string{"│ partial", "✓ done"},
		},
		{
			"an unfinished line when the flow closes",
			func(out *Output) {
				out.Print("partial")
			},
			[]string{"│ partial"},
		},
		{
			"empty lines between two writes of text",
			func(out *Output) {
				fmt.Fprint(out, "one\n")
				fmt.Fprint(out, "\n\n")
				fmt.Fprint(out, "two\n")
			},
			[]string{"│ one", "│", "│", "│ two"},
		},
		{
			"an empty line between two steps",
			func(out *Output) {
				Success.WithOutput(out).Println("one")
				out.Println()
				Success.WithOutput(out).Println("two")
			},
			[]string{"✓ one", "│", "✓ two"},
		},
		{
			"empty lines in front of text after a step",
			func(out *Output) {
				Success.WithOutput(out).Println("one")
				fmt.Fprint(out, "\n\ntext\n")
			},
			[]string{"✓ one", "│", "│ text"},
		},
		{
			"log records stay together",
			func(out *Output) {
				log := slog.New(NewLogHandler().WithTime(false).WithOutput(out))
				log.Info("one")
				log.Info("two")
				out.Println(NewParagraph("block"))
			},
			[]string{"│ INFO  one", "│ INFO  two", "│", "│ block"},
		},
		{
			"a status after a flow inside",
			func(out *Output) {
				NewFlow("Inner").WithOutput(out).Start().Stop()
				Success.WithOutput(out).Println("after")
			},
			[]string{"│ ┌ Inner", "│ │", "│ └", "│", "✓ after"},
		},
		{
			"a section after a heading",
			func(out *Output) {
				out.Println(NewSection("Rollout"))
				out.Println(NewSection("Phase one", "content"))
			},
			[]string{"│ Rollout", "│", "│ Phase one", "│ content"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := flowText(t, 80, func(out *Output) {
				rf := NewFlow("F").WithOutput(out).Start()
				tt.show(out)
				rf.Stop()
			})

			lines := append([]string{"┌ F", "│"}, tt.want...)
			if want := flowLines(append(lines, "│", "└")...); got != want {
				t.Errorf("the flow printed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// Text that reaches the output in pieces, as through io.Copy, shows the
// same wherever the pieces are cut: inside a line, a sequence or a
// character.
func TestFlowTextInPieces(t *testing.T) {
	const stream = "\n\nfirst line\nsecond \x1b[1mbold\x1b[0m line 日本語\n\n\nafter two empty lines\nunfinished"

	show := func(writes ...string) string {
		var got string

		synctest.Test(t, func(t *testing.T) {
			vt := vttest.NewTerminal(t, 40, 20)
			out := pinned(vt).WithWidth(0).WithColorLevel(color.Level16)

			rf := NewFlow("Copy").WithOutput(out).Start()

			readers := make([]io.Reader, len(writes))
			for i, w := range writes {
				readers[i] = strings.NewReader(w)
			}

			if _, err := io.Copy(out, io.MultiReader(readers...)); err != nil {
				t.Fatal(err)
			}

			rf.Stop()

			got = vt.StyledScreen()
		})

		return got
	}

	whole := show(stream)

	for _, want := range []string{"‹› first line\n", "‹bold›bold‹› line 日本語\n", "‹›\n‹faint›│‹›\n‹faint›│‹› after two empty lines\n", "‹› unfinished\n‹faint›│‹›\n‹faint›└‹›"} {
		if !strings.Contains(whole, want) {
			t.Fatalf("the stream in one write shows:\n%s\nwant it to contain %q", whole, want)
		}
	}

	for cut := 1; cut < len(stream); cut++ {
		if got := show(stream[:cut], stream[cut:]); got != whole {
			t.Errorf("the stream cut at byte %d shows:\n%s\nwant:\n%s", cut, got, whole)
		}
	}
}

// Write reports every byte it took, also the empty lines that the flow
// sets itself.
func TestFlowWriteCount(t *testing.T) {
	flowText(t, 40, func(out *Output) {
		rf := NewFlow("F").WithOutput(out).Start()
		defer rf.Stop()

		for _, p := range []string{"\n\ntext\n\n", "\n", "unfinished", " goes on\n"} {
			if n, err := out.Write([]byte(p)); n != len(p) || err != nil {
				t.Errorf("Write(%q) in a flow = %d, %v; want %d, nil", p, n, err, len(p))
			}
		}
	})
}

// Every static printer prints the same text inside a flow as outside of
// one at the width the rail leaves, behind the rail. A section stands on
// the rail without an indent.
func TestFlowStaticPrinters(t *testing.T) {
	for name, v := range contractViewers() {
		for _, width := range []int{12, 30, 60} {
			got := flowText(t, width, func(out *Output) {
				rf := NewFlow("F").WithOutput(out).Start()
				out.Println(v)
				rf.Stop()
			})

			c := pinned(io.Discard).WithWidth(width - railWidth).Canvas()
			if _, ok := v.(Section); ok {
				c.flat = true
			}

			lines := []string{"┌ F", "│"}

			if text := v.View(c); text != "" {
				for line := range strings.SplitSeq(text, "\n") {
					if line == "" {
						lines = append(lines, "│")
					} else {
						lines = append(lines, "│ "+line)
					}
				}

				lines = append(lines, "│")
			}

			if want := flowLines(append(lines, "└")...); got != want {
				t.Errorf("%s at %d columns in a flow printed:\n%s\nwant:\n%s", name, width, got, want)
			}
		}
	}
}

// A status printed into a container looks the same inside a flow as
// outside of one.
func TestFlowSprint(t *testing.T) {
	var outside string

	got := flowText(t, 30, func(out *Output) {
		outside = Info.WithOutput(out).Sprint("A status whose text wraps inside a box")

		rf := NewFlow("F").WithOutput(out).Start()
		defer rf.Stop()

		if inside := Info.WithOutput(out).Sprint("A status whose text wraps inside a box"); inside != outsideAt(out, 28) {
			t.Errorf("Info.Sprint in a flow = %q; want %q", inside, outsideAt(out, 28))
		}
	})

	if outside == "" || got == "" {
		t.Fatal("nothing printed")
	}
}

// outsideAt returns what Info.Sprint gives outside of a flow on an output
// like out at width columns.
func outsideAt(out *Output, width int) string {
	return Info.WithOutput(pinned(io.Discard).WithWidth(width).WithColorLevel(out.ColorLevel())).Sprint("A status whose text wraps inside a box")
}

// callbackViewer calls back into its output while it renders, as a view
// that asks for its width does.
type callbackViewer struct {
	out *Output
}

func (v callbackViewer) View(c Canvas) string {
	_ = v.out.Width()
	_ = v.out.Canvas()

	return Success.WithOutput(v.out).Sprint("api is up") + fmt.Sprint(" ", c.Width() > 0)
}

// A view that calls into its output never waits for a flow that opens,
// prints or closes, wherever it renders.
func TestFlowViewCallsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 12)
		v := callbackViewer{out}

		area := NewArea().WithOutput(out).Start()
		area.Update(v)
		synctest.Sleep(time.Second)

		rf := NewFlow("Deploy").WithOutput(out).Start()
		out.Println(v)
		out.Println(NewBox(v))
		Info.WithOutput(out).Println(v)

		synctest.Sleep(time.Second)

		inner := NewFlow("Inner").WithOutput(out).Start()

		synctest.Sleep(time.Second)
		inner.Success()
		rf.Success()

		synctest.Sleep(time.Second)
		area.Stop()

		if got := frame(vt); !strings.Contains(got, "└ Deploy done") {
			t.Errorf("screen after the flow:\n%s\nwant the end line of the flow", got)
		}
	})
}

// A panic in the function of Run ends what runs inside the flow, closes
// the flow with its failure line, gives the terminal back and goes on.
func TestFlowPanicWithLivePrinters(t *testing.T) {
	noTaskbar(t)

	tests := []struct {
		name string
		open func(out *Output)
		want string
	}{
		{"spinner", func(out *Output) { NewSpinner("Working").WithTimer(false).WithOutput(out).Start() }, "│ ✗ Working"},
		{"progress", func(out *Output) { NewProgress("Copying", 4).WithTimer(false).WithOutput(out).Start().Add(1) }, "│ ✗ Copying  1 of 4"},
		{"area", func(out *Output) { NewArea().WithOutput(out).Start().Update("CPU   42%") }, "│ │ CPU   42%"},
		{"prompt", func(out *Output) {
			go func() {
				_, err := NewConfirm("Go on?").WithOutput(out).Show()
				if !errors.Is(err, context.Canceled) {
					panic(fmt.Sprintf("Show after the panic = %v; want context.Canceled", err))
				}
			}()
		}, "│ ▲ Go on?  canceled"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 12)

				var recovered any

				func() {
					defer func() { recovered = recover() }()

					_ = NewFlow("Deploy").WithOutput(out).Run(func() error {
						return NewFlow("Inner").WithOutput(out).Run(func() error {
							tt.open(out)
							synctest.Sleep(time.Second)

							panic("boom")
						})
					})
				}()

				synctest.Wait()

				if recovered != "boom" {
					t.Errorf("recover() = %v; want the panic of fn", recovered)
				}

				got := frame(vt)
				if !strings.Contains(got, tt.want+"\n│ │\n│ └ Inner failed  1.0s\n│\n└ Deploy failed  1.0s") {
					t.Errorf("screen after the panic:\n%s\nwant %q, then both failure lines", got, tt.want)
				}

				if !vt.Cursor().Visible {
					t.Error("the cursor is hidden after the panic")
				}

				if out.target(streamOut).shared.live.Load() != 0 {
					t.Error("a live printer still runs after the panic")
				}
			})
		})
	}
}

// Fatal ends what runs in the open flows first, as failed, then prints
// its error and closes the flows.
func TestFlowFatalWithLivePrinter(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 12)
		code := -1
		out = out.WithExit(func(c int) { code = c })

		NewFlow("Deploy").WithOutput(out).Start()
		NewSpinner("Working").WithTimer(false).WithOutput(out).Start()
		synctest.Sleep(time.Second)

		Fatal.WithOutput(out).Println("disk full")

		want := strings.Join([]string{
			"┌ Deploy",
			"│",
			"✗ Working",
			"│",
			"│ ┃ ✗ Fatal",
			"│ ┃ disk full",
			"│",
			"└ Deploy failed  1.0s",
		}, "\n")
		if got := frame(vt); code != 1 || got != want {
			t.Errorf("Fatal with a spinner exited with %d and shows:\n%s\nwant 1 and:\n%s", code, got, want)
		}
	})
}

// A live region is no piece of the rhythm while it is open: the bare
// piece of rail above it stands once, whatever prints meanwhile.
func TestFlowRegionRhythm(t *testing.T) {
	noTaskbar(t)

	t.Run("a block while a spinner runs", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			out, vt := liveOutput(t, 50, 12)

			rf := NewFlow("Deploy").WithOutput(out).Start()
			out.Println(NewParagraph("Block one."))
			s := NewSpinner("Working").WithTimer(false).WithOutput(out).Start()
			out.Println(NewParagraph("Block two, printed meanwhile."))
			synctest.Sleep(time.Second)
			s.Success()
			rf.Stop()

			want := "┌ Deploy\n│\n│ Block one.\n│\n│ Block two, printed meanwhile.\n│\n✓ Working\n│\n└"
			if got := frame(vt); got != want {
				t.Errorf("screen:\n%s\nwant:\n%s", got, want)
			}
		})
	})

	t.Run("text while an area is open", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			out, vt := liveOutput(t, 50, 12)

			rf := NewFlow("Deploy").WithOutput(out).Start()
			a := NewArea().WithOutput(out).Start()
			a.Update("CPU   42%")
			out.Println(NewParagraph("Printed meanwhile."))
			synctest.Sleep(time.Second)
			a.Stop()
			rf.Stop()

			want := "┌ Deploy\n│\n│ Printed meanwhile.\n│\n│ CPU   42%\n│\n└"
			if got := frame(vt); got != want {
				t.Errorf("screen:\n%s\nwant:\n%s", got, want)
			}
		})
	})

	t.Run("a flow that closes over a spinner", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			out, vt := liveOutput(t, 30, 12)

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			rf := NewFlow("Deploy").WithOutput(out).StartContext(ctx)
			out.Println(NewParagraph("Block."))
			s := NewSpinner("A spinner text that is as long as the line").WithTimer(false).WithOutput(out).Start()

			synctest.Sleep(6 * time.Second)

			// The spinner outlives the flow and takes the width without
			// the rail.
			want := "┌ Deploy\n│\n│ Block.\n│\n└ Timed out  5.0s\n⠋ A spinner text that is as l…"
			if got := firstFrames(frame(vt)); got != want {
				t.Errorf("screen:\n%s\nwant:\n%s", got, want)
			}

			s.Stop()
			rf.Stop()
		})
	})

	t.Run("a prompt that outlives its flow", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, 30, 12)

			rf := NewFlow("Deploy").WithOutput(out).Start()

			done := make(chan error, 1)

			go func() {
				_, err := NewInput("A question as long as a row").WithOutput(out).Show()
				done <- err
			}()

			synctest.Sleep(time.Second)
			rf.Stop()

			want := "┌ Deploy\n│\n└\n? A question as l…"
			if got := frame(vt); got != want {
				t.Errorf("screen:\n%s\nwant one row of the prompt:\n%s", got, want)
			}

			vt.Send(escKey)
			<-done
		})
	})
}

// The mark of a live line and of a prompt takes the place of the rail, so
// their text has the whole width behind it.
func TestFlowMarksAtTheEdge(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 20, 12)

		rf := NewFlow("F").WithOutput(out).Start()
		s := NewSpinner("Eighteen cells ok").WithTimer(false).WithOutput(out).Start()

		synctest.Sleep(time.Second)

		if got, want := firstFrames(frame(vt)), "┌ F\n│\n⠋ Eighteen cells ok"; got != want {
			t.Errorf("a spinner of 18 cells on a rail of 20 columns:\n%s\nwant:\n%s", got, want)
		}

		s.Success()

		done := make(chan error, 1)

		go func() {
			_, err := NewConfirm("Proceed").WithOutput(out).Show()
			done <- err
		}()

		synctest.Sleep(time.Second)

		// The question keeps all of its 7 cells next to the room of the
		// field.
		if got := frame(vt); !strings.HasSuffix(got, "? Proceed  y/n") {
			t.Errorf("a prompt on a rail of 20 columns:\n%s\nwant the whole question", got)
		}

		vt.Send(escKey)
		<-done
		rf.Stop()
	})
}

// The rail belongs to the terminal: every output on it follows the rhythm,
// gets the width that is left and nests its flows on the same stack.
func TestFlowSameTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 20)
		out := pinned(vt).WithWidth(0)
		other := pinned(vt).WithWidth(0)

		outer := NewFlow("Deploy").WithOutput(out).Start()

		if got := other.Width(); got != 38 {
			t.Errorf("Width of another output on the terminal = %d; want 38", got)
		}

		other.Println(NewParagraph("A block of the other output."))
		other.Println(NewSection("Plan", "content"))
		NewFlow("Other").WithOutput(other).Start()
		Success.WithOutput(out).Println("inside the other flow")
		outer.Success()
		Success.WithOutput(other).Println("after both")

		want := strings.Join([]string{
			"┌ Deploy",
			"│",
			"│ A block of the other output.",
			"│",
			"│ Plan",
			"│ content",
			"│",
			"│ ┌ Other",
			"│ │",
			"│ ✓ inside the other flow",
			"│ │",
			"│ └",
			"│",
			"└ Deploy done",
			"✓ after both",
		}, "\n")
		if got := frame(vt); got != want {
			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
		}
	})
}

// Text of the caller reaches the output clean wherever a flow takes it.
func TestFlowCleansCallerText(t *testing.T) {
	const dirty = "a\x07b\rc\x1b[2Jd\u009be"

	for name, show := range map[string]func(out *Output){
		"title":        func(out *Output) { NewFlow(dirty).WithOutput(out).Start().Stop() },
		"hint":         func(out *Output) { NewFlow("F").WithHint(dirty).WithOutput(out).Start().Stop() },
		"SetHint":      func(out *Output) { rf := NewFlow("F").WithOutput(out).Start(); rf.SetHint(dirty); rf.Cancel() },
		"Success":      func(out *Output) { NewFlow("F").WithOutput(out).Start().Success(dirty) },
		"Fail":         func(out *Output) { NewFlow("F").WithOutput(out).Start().Fail(dirty) },
		"Cancel":       func(out *Output) { NewFlow("F").WithOutput(out).Start().Cancel(dirty) },
		"success text": func(out *Output) { _ = NewFlow("F").WithSuccessText(dirty).WithOutput(out).Run(nil) },
		"fail text": func(out *Output) {
			_ = NewFlow("F").WithFailText(dirty).WithOutput(out).Run(func() error { return errors.New("x") })
		},
	} {
		got := flowText(t, 40, show)

		if !vttest.NoEscapes(t, got) || strings.ContainsAny(got, "\x07\r\u009b") {
			t.Errorf("%s with control characters printed %q; want none of them", name, got)
		}
	}
}

func TestRailMark(t *testing.T) {
	for _, tt := range []struct{ mark, want string }{
		{"✓ ", "✓ "},
		{"x", "x "},
		{"", "  "},
		{"界 ", "界 "},
	} {
		if got := railMark(layout.Ruler{}, tt.mark); got != tt.want {
			t.Errorf("railMark(%q) = %q; want %q", tt.mark, got, tt.want)
		}
	}
}
