package pterm_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/pterm/pterm"
)

// work stands for what a program does between two updates.
func work() {}

func ExampleSpinner() {
	build := func() error { return nil }

	// Run shows the spinner while build runs and ends with a success or a
	// failure line. It does not print the error.
	err := pterm.NewSpinner("Building").WithSuccessText("Built the image").Run(build)
	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}
}

func ExampleSpinner_WithTransient() {
	// A short wait that leaves no line when it went well.
	s := pterm.NewSpinner("Checking for updates").WithTransient(true).Start()
	defer s.Stop()

	work()
	s.Success()
}

func ExampleRunningSpinner_SetHint() {
	s := pterm.NewSpinner("Installing dependencies").Start()
	defer s.Stop()

	for i := range 214 {
		s.SetHint(fmt.Sprint(i+1, " of 214 packages"))
		work()
	}

	s.Success("Installed 214 packages")
}

func ExampleSpinner_Start() {
	s := pterm.NewSpinner("Connecting").Start()
	defer s.Stop()

	work()
	s.Update("Authenticating")
	work()

	s.Success("Connected to ", "eu-west-1")
}

func ExampleSpinner_RunContext() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// When the 30 seconds are over, the spinner ends with the line
	// "▲ Waiting for the database  timed out".
	err := pterm.NewSpinner("Waiting for the database").RunContext(ctx, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if errors.Is(err, context.DeadlineExceeded) {
		pterm.Warning.Println("The database did not come up in time")
	}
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
}

func ExampleSpinner_WithTail() {
	// The last three lines of the command's output scroll under the
	// spinner. They go away on success and stay on failure.
	s := pterm.NewSpinner("Installing dependencies").WithTail(3).Start()
	defer s.Stop()

	cmd := exec.Command("go", "mod", "download", "-x")

	cmd.Stdout, cmd.Stderr = s, s
	if err := cmd.Run(); err != nil {
		s.Fail()
		pterm.Error.Println(err)

		return
	}

	s.Success("Installed dependencies")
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

	// A full bar does not end by itself.
	bar.Success("Uploaded ", len(files), " files")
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

func ExampleArea() {
	area := pterm.NewArea().Start()
	defer area.Stop()

	for i := range 5 {
		area.Update(
			pterm.NewMeter(float64(i+1), 5).WithLabel("Cache").WithHint("warming up"),
			pterm.Muted("refresh ", i+1, " of 5"),
		)
		work()
	}
}
