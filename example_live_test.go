package pterm_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/pterm/pterm"
)

// work stands for what a program does between two updates.
func work() {}

func ExampleSpinner() {
	build := func() error { return nil }

	// Run shows the spinner while build runs and ends with a success or a
	// failure line. It does not print the error. Where nothing can be
	// redrawn, as here, a spinner is a start line and a final line.
	err := pterm.NewSpinner("Building").WithSuccessText("Built the image").Run(build)
	if err != nil {
		pterm.Error.Println(err)
		return
	}

	// Output:
	// ○ Building
	// ✓ Built the image
}

func ExampleSpinner_WithTransient() {
	// A short wait that leaves no line when it went well.
	s := pterm.NewSpinner("Checking for updates").WithTransient(true).Start()
	defer s.Stop()

	work()
	s.Success()
	pterm.Info.Println("Version 1.4.2 is the latest")

	// Output:
	// ● Version 1.4.2 is the latest
}

func ExampleRunningSpinner_SetHint() {
	s := pterm.NewSpinner("Installing dependencies").Start()
	defer s.Stop()

	for i := range 214 {
		s.SetHint(fmt.Sprint(i+1, " of 214 packages"))
		work()
	}

	s.SetHint("")
	s.Success("Installed 214 packages")

	// Output:
	// ○ Installing dependencies
	// ✓ Installed 214 packages
}

func ExampleSpinner_Start() {
	s := pterm.NewSpinner("Connecting").Start()
	defer s.Stop()

	work()
	s.Update("Authenticating")
	work()

	s.Success("Connected to ", "eu-west-1")

	// Output:
	// ○ Connecting
	// ✓ Connected to eu-west-1
}

func ExampleSpinner_RunContext() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	// When the time is over, the spinner ends with the line
	// "▲ Waiting for the database  timed out".
	err := pterm.NewSpinner("Waiting for the database").RunContext(ctx, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if errors.Is(err, context.DeadlineExceeded) {
		pterm.Warning.Println("The database did not come up in time")
	}

	// Output:
	// ○ Waiting for the database
	// ▲ Waiting for the database  timed out
	// ▲ The database did not come up in time
}

func ExampleSpinner_WithFailText() {
	build := func() error { return errors.New("exit status 1") }

	// Run words both endings: "✓ Built 12 packages" or "✗ Build failed".
	err := pterm.NewSpinner("Building").
		WithSuccessText("Built 12 packages").
		WithFailText("Build failed").
		Run(build)
	if err != nil {
		pterm.Error.Println(err)
	}

	// Output:
	// ○ Building
	// ✗ Build failed
	// ┃ ✗ Error
	// ┃ exit status 1
}

func ExampleSpinner_WithTail() {
	// install stands for a command whose output goes to the spinner, as
	// with cmd.Stdout, cmd.Stderr = s, s.
	install := func(w io.Writer) error {
		fmt.Fprintln(w, "go: downloading golang.org/x/term v0.30.0")
		fmt.Fprintln(w, "go: downloading golang.org/x/sys v0.31.0")
		fmt.Fprintln(w, "verifying golang.org/x/sys: checksum mismatch")

		return errors.New("exit status 1")
	}

	// The last three lines of the command's output scroll under the
	// spinner. They go away on success and stay on failure.
	s := pterm.NewSpinner("Installing dependencies").WithTail(3).WithTimer(false).Start()
	defer s.Stop()

	if err := install(s); err != nil {
		s.Fail()
		pterm.Error.Println(err)

		return
	}

	s.Success("Installed dependencies")

	// Output:
	// ○ Installing dependencies
	//   go: downloading golang.org/x/term v0.30.0
	//   go: downloading golang.org/x/sys v0.31.0
	//   verifying golang.org/x/sys: checksum mismatch
	// ✗ Installing dependencies
	// ┃ ✗ Error
	// ┃ exit status 1
}

func ExampleProgress() {
	files := []string{"a.png", "b.png", "c.png"}

	bar := pterm.NewProgress("Uploading", int64(len(files))).Start()
	defer bar.Stop()

	for _, f := range files {
		bar.SetHint(f)
		work()
		bar.Add(1)
	}

	// The hint stays in the final line, unless it goes first. A full bar
	// does not end by itself. Where nothing can be redrawn, as here, a bar
	// is a start line and a final line.
	bar.SetHint("")
	bar.Success("Uploaded ", len(files), " files")

	// Output:
	// ○ Uploading
	// ✓ Uploaded 3 files
}

func ExampleProgress_exactText() {
	// Without the count and the time, the final line is the text alone:
	// "✓ Downloaded 50 files".
	bar := pterm.NewProgress("Downloading", 50).
		WithCount(false).
		WithTimer(false).
		Start()
	defer bar.Stop()

	for range 50 {
		work()
		bar.Add(1)
	}

	bar.Success("Downloaded 50 files")

	// Output:
	// ○ Downloading
	// ✓ Downloaded 50 files
}

func ExampleProgress_WithBytes() {
	// A byte bar counts in decimal units and keeps the amount in its final
	// line.
	bar := pterm.NewProgress("Downloading", 29_500_000).WithBytes(true).Start()
	defer bar.Stop()

	bar.Add(29_500_000)
	bar.Success("Downloaded acme-1.4.2.tar.gz")

	// Output:
	// ○ Downloading
	// ✓ Downloaded acme-1.4.2.tar.gz  29.5 MB
}

func ExampleRunningProgress_Reader() {
	resp, err := http.Get("https://example.com/big.iso")
	if err != nil {
		pterm.Error.Println(err)
		return
	}
	defer resp.Body.Close()

	// The reader counts the bytes that pass through it.
	bar := pterm.NewProgress("Downloading", resp.ContentLength).
		WithBytes(true).
		Start()
	defer bar.Stop()

	if _, err := io.Copy(io.Discard, bar.Reader(resp.Body)); err != nil {
		bar.Fail("Download failed")
		pterm.Error.Println(err)

		return
	}

	bar.Success("Downloaded big.iso")
}

func ExampleRunningProgress_Fail() {
	bar := pterm.NewProgress("Uploading", 50).WithFailText("Upload failed").Start()
	defer bar.Stop()

	bar.Add(7)

	// The final line says how far the bar came.
	bar.Fail()

	// Output:
	// ○ Uploading
	// ✗ Upload failed  7 of 50
}

func ExampleRunningProgress_Stop() {
	bar := pterm.NewProgress("Uploading", 12).Start()

	bar.Add(7)

	// Stop before the total ends the bar without a verdict. Stop on a full
	// bar is a success.
	bar.Stop()

	// Output:
	// ○ Uploading
	// ○ Uploading  stopped at 7 of 12
}

func ExampleRunningProgress_SetTotal() {
	// Without a total the bar runs as a spinner that counts.
	bar := pterm.NewProgress("Indexing", 0).Start()
	defer bar.Stop()

	bar.Add(1284)

	// Once the length of the work is known, the bar shows it.
	bar.SetTotal(5000)
	bar.Set(5000)
	bar.Success("Indexed 5,000 files")

	// Output:
	// ○ Indexing
	// ✓ Indexed 5,000 files
}

func ExampleArea() {
	area := pterm.NewArea().Start()
	defer area.Stop()

	// Each update replaces what the area shows. Where nothing can be
	// redrawn, as here, only the last content is printed, when the area
	// stops.
	for i := range 5 {
		area.Update(
			pterm.NewTable([][]string{
				{"Requests", fmt.Sprint(1280 + i)},
				{"Errors", "0.02%"},
			}),
			pterm.Muted("refresh ", i+1, " of 5"),
		)
		work()
	}

	// Output:
	// Requests    1284
	// Errors     0.02%
	// refresh 5 of 5
}

func ExampleArea_WithTransient() {
	// A transient area leaves nothing when it stops.
	area := pterm.NewArea().WithTransient(true).Start()

	area.Update("Waiting for the first request")
	work()
	area.Stop()

	pterm.Success.Println("Served the first request")

	// Output:
	// ✓ Served the first request
}

func ExampleRunningSpinner_Write() {
	// Without a tail, what is written to the handle is printed above the
	// spinner, like any other output.
	s := pterm.NewSpinner("Compiling").Start()
	defer s.Stop()

	fmt.Fprintln(s, "main.go:12: unused variable")
	s.Warning("Compiled with 1 warning")

	// Output:
	// ○ Compiling
	// main.go:12: unused variable
	// ▲ Compiled with 1 warning
}

func ExampleRunningSpinner_Stop() {
	s := pterm.NewSpinner("Watching for changes").WithHint("3 builds").Start()

	work()

	// Stop ends the spinner without a verdict.
	s.Stop()

	// Output:
	// ○ Watching for changes
	// ○ Watching for changes  3 builds, stopped
}

func ExampleRunningSpinner_Fail() {
	// The last lines of the log stay under a failed spinner. On a static
	// output they are printed before its final line.
	s := pterm.NewSpinner("Running the migrations").WithTail(3).Start()
	defer s.Stop()

	fmt.Fprintln(s, "apply 0041")
	fmt.Fprintln(s, `apply 0042: relation "orders" does not exist`)
	s.Fail("Migration 0042 failed")

	// Output:
	// ○ Running the migrations
	//   apply 0041
	//   apply 0042: relation "orders" does not exist
	// ✗ Migration 0042 failed
}

func ExampleInset() {
	// On a terminal of 100 columns, everything below starts in column 20:
	// a centered column of 60.
	brewing := pterm.NewInset().WithWidth(60).Start()
	defer brewing.Stop()

	pterm.NewSection("Order 4711").Render()

	// The spinner, the table and the prompt know nothing about the
	// column. The table gets its width as its own.
	_ = pterm.NewSpinner("Grinding Kenya AA").WithSuccessText("Ground 36 g").Run(func() error {
		work()

		return nil
	}) // nothing in it fails

	pterm.NewTable([][]string{{"Cups", "2"}, {"Milk", "oat"}}).Render()

	// Where nothing is centered, as here and in a pipe, the output starts
	// at the left edge as always.

	// Output:
	// Order 4711
	// ○ Grinding Kenya AA
	// ✓ Ground 36 g
	// Cups   2
	// Milk   oat
}

func ExampleInset_Run() {
	// Run closes the column when the function returns, with or without an
	// error.
	err := pterm.NewInset().WithWidth(40).Run(func() error {
		return pterm.NewSpinner("Frothing oat milk").Run(func() error {
			work()

			return nil
		})
	})
	if err != nil {
		pterm.Error.Println(err)
	}

	// Output:
	// ○ Frothing oat milk
	// ✓ Frothing oat milk
}
