package pterm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

// barScreenIs is [screenIs] for running lines, whose mark is whatever
// frame of the spinner turns at the moment: every frame reads as the
// first, ⠋.
func barScreenIs(t *testing.T, vt *vttest.Terminal, when, want string) {
	t.Helper()

	synctest.Wait()

	if got := firstFrames(vt.Screen()); got != want {
		t.Errorf("screen %s:\n%s\nwant:\n%s", when, got, want)
	}
}

// barLastLineIs is [lastLineIs] for running lines, see [barScreenIs].
func barLastLineIs(t *testing.T, vt *vttest.Terminal, when, want string) {
	t.Helper()

	synctest.Wait()

	got := firstFrames(vt.Screen())
	if last := got[strings.LastIndex(got, "\n")+1:]; last != want {
		t.Errorf("last line %s = %q; want %q, the screen is:\n%s", when, last, want, got)
	}
}

// firstFrames returns screen with every braille frame at the start of a
// line replaced by the first frame.
func firstFrames(screen string) string {
	lines := strings.Split(screen, "\n")

	for i, line := range lines {
		if r, size := utf8.DecodeRuneInString(line); r >= 0x2800 && r <= 0x28ff {
			lines[i] = "⠋" + line[size:]
		}
	}

	return strings.Join(lines, "\n")
}

// taskbarClear is the sequence that takes the progress off the taskbar.
const taskbarClear = "\x1b]9;4;0;0\x1b\\"

// noTaskbar hides the variables that make a progress bar show itself on
// the taskbar, which the terminal running the tests may set.
func noTaskbar(t *testing.T) {
	t.Helper()

	for _, key := range []string{"WT_SESSION", "ConEmuANSI", "TERM_PROGRAM"} {
		t.Setenv(key, "")
	}
}

func TestProgressFrames(t *testing.T) {
	noTaskbar(t)

	for _, v := range []vttest.Variant{
		{Name: "truecolor-dark", Colors: vttest.TrueColor},
		{Name: "16color", Colors: vttest.Colors16},
		{Name: "ascii", ASCII: true},
	} {
		t.Run(v.Name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				vt := vttest.NewTerminal(t, 80, 6)
				out := variantOutput(vt, v).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false)

				bar := NewProgress("Downloading", 29_500_000).WithBytes(true).WithOutput(out).Start()

				synctest.Wait()
				vt.Frame("start")

				// 1.5 MB per second.
				for i := range 8 {
					synctest.Sleep(time.Second)
					bar.Add(1_500_000)
					synctest.Sleep(130 * time.Millisecond)
					vt.Frame(fmt.Sprint("after ", time.Duration(i+1)*1130*time.Millisecond))
				}

				bar.Set(29_500_000)
				synctest.Sleep(130 * time.Millisecond)
				vt.Frame("full")

				// The fill is in the accent tone, the track in the border
				// tone and the details are faint.
				if got := vt.StyledScreen(); v.Colors == vttest.TrueColor && !strings.Contains(got, "  ‹fg=#23cec5›▄▄▄") {
					t.Errorf("styled full bar = %q; want the fill in the accent tone", got)
				}

				bar.Set(14_750_000)
				synctest.Sleep(130 * time.Millisecond)

				if got := vt.StyledScreen(); v.Colors == vttest.TrueColor && !strings.Contains(got, "▄‹fg=#5b5e62›▁") {
					t.Errorf("styled half bar = %q; want the track in the border tone", got)
				}

				bar.Set(29_500_000)

				bar.Success("Downloaded acme-1.4.2.tar.gz")
				vt.Frame("success")

				if got := vt.StyledScreen(); v.Colors == vttest.TrueColor && !strings.HasPrefix(got, "‹fg=#6edf87 bold›✓‹›") {
					t.Errorf("styled final line = %q; want a bold success mark", got)
				}

				vttest.Golden(t, "frames", vt.Frames())
			})
		})
	}
}

func TestProgressEndings(t *testing.T) {
	noTaskbar(t)

	tests := []struct {
		name string
		cfg  Progress
		end  func(p *RunningProgress)
		want string
	}{
		{"Success when full", NewProgress("Downloading", 50), func(p *RunningProgress) {
			p.Add(50)
			p.Success()
		}, "✓ Downloading  4.1s"},
		{"Success with operands", NewProgress("Downloading", 50), func(p *RunningProgress) {
			p.Set(50)
			p.Success("Downloaded 50 files")
		}, "✓ Downloaded 50 files  4.1s"},
		{"Success before the total", NewProgress("Downloading", 50), func(p *RunningProgress) {
			p.Add(7)
			p.Success()
		}, "✓ Downloading  7 of 50 in 4.1s"},
		{"Success of a byte bar", NewProgress("Downloading", 29_500_000).WithBytes(true).WithSuccessText("Downloaded acme"), func(p *RunningProgress) {
			p.Set(29_500_000)
			p.Success()
		}, "✓ Downloaded acme  29.5 MB in 4.1s"},
		{"Success without count and timer", NewProgress("Downloading", 50).WithCount(false).WithTimer(false), func(p *RunningProgress) {
			p.Add(7)
			p.Success("Downloaded 50 files")
		}, "✓ Downloaded 50 files"},
		{"Success with a hint", NewProgress("Downloading", 50).WithHint("mirror 2"), func(p *RunningProgress) {
			p.Add(7)
			p.Success()
		}, "✓ Downloading  mirror 2, 7 of 50 in 4.1s"},
		{"Fail", NewProgress("Downloading", 50).WithFailText("Download failed"), func(p *RunningProgress) {
			p.Add(7)
			p.Fail()
		}, "✗ Download failed  7 of 50 in 4.1s"},
		{"Fail with operands", NewProgress("Downloading", 50).WithFailText("Download failed"), func(p *RunningProgress) {
			p.Fail("No network")
		}, "✗ No network  0 of 50 in 4.1s"},
		{"Warning", NewProgress("Downloading", 1284).WithSuccessText("Downloaded"), func(p *RunningProgress) {
			p.Add(1000)
			p.Warning()
		}, "▲ Downloading  1,000 of 1,284 in 4.1s"},
		{"Stop", NewProgress("Uploading", 12), func(p *RunningProgress) {
			p.Add(7)
			p.Stop()
		}, "○ Uploading  stopped at 7 of 12 after 4.1s"},
		{"Stop without the count", NewProgress("Uploading", 12).WithCount(false), func(p *RunningProgress) {
			p.Add(7)
			p.Stop()
		}, "○ Uploading  stopped after 4.1s"},
		{"Stop without count and time", NewProgress("Uploading", 12).WithCount(false).WithTimer(false), func(p *RunningProgress) {
			p.Stop()
		}, "○ Uploading  stopped"},
		{"Stop of a full bar is a success", NewProgress("Uploading", 12).WithSuccessText("Uploaded"), func(p *RunningProgress) {
			p.Add(12)
			p.Stop()
		}, "✓ Uploaded  4.1s"},
		{"Stop of a byte bar", NewProgress("Copying", 2_000_000_000).WithBytes(true), func(p *RunningProgress) {
			p.Add(512_345_678)
			p.Stop()
		}, "○ Copying  stopped at 0.5 of 2.0 GB after 4.1s"},
		{"transient Success leaves nothing", NewProgress("Checking", 3).WithTransient(true), func(p *RunningProgress) { p.Success() }, ""},
		{"transient Stop of a full bar leaves nothing", NewProgress("Checking", 3).WithTransient(true), func(p *RunningProgress) {
			p.Add(3)
			p.Stop()
		}, ""},
		{"transient Fail stays", NewProgress("Checking", 3).WithTransient(true), func(p *RunningProgress) { p.Fail() }, "✗ Checking  0 of 3 in 4.1s"},
		{"without a total", NewProgress("Indexing", 0), func(p *RunningProgress) {
			p.Add(1284)
			p.Success()
		}, "✓ Indexing  1,284 in 4.1s"},
		{"without a total, nothing counted", NewProgress("Indexing", -5), func(p *RunningProgress) { p.Stop() }, "○ Indexing  stopped after 4.1s"},
		{"without a total, in bytes", NewProgress("Receiving", 0).WithBytes(true), func(p *RunningProgress) {
			p.Add(11_200_000)
			p.Success()
		}, "✓ Receiving  11.2 MB in 4.1s"},
		{"the first ending counts", NewProgress("Downloading", 50), func(p *RunningProgress) {
			p.Add(7)
			p.Fail()
			p.Add(43)
			p.Success()
			p.Stop()
			p.Update("late")
			p.SetHint("late")
			p.SetTotal(9)
		}, "✗ Downloading  7 of 50 in 4.1s"},
		{"updates before the end", NewProgress("Connecting", 10), func(p *RunningProgress) {
			p.Update("Uploading as ", "ada")
			p.SetHint("eu-west-1")
			p.Add(10)
			p.Success()
		}, "✓ Uploading as ada  eu-west-1, 4.1s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 60, 6)

				p := tt.cfg.WithOutput(out).Start()

				synctest.Sleep(4100 * time.Millisecond)
				tt.end(p)

				barScreenIs(t, vt, "after the ending", tt.want)

				if c := vt.Cursor(); !c.Visible {
					t.Errorf("cursor after the ending is hidden")
				}
			})
		})
	}
}

// The position stays between 0 and the total, whatever the bar is told.
func TestProgressRange(t *testing.T) {
	noTaskbar(t)

	tests := []struct {
		name string
		move func(p *RunningProgress)
		want string
	}{
		{"above the total", func(p *RunningProgress) { p.Add(70) }, "50 of 50"},
		{"below zero", func(p *RunningProgress) {
			p.Add(10)
			p.Add(-20)
		}, "0 of 50"},
		{"backwards", func(p *RunningProgress) {
			p.Set(30)
			p.Set(12)
		}, "12 of 50"},
		{"Set above the total", func(p *RunningProgress) { p.Set(999) }, "50 of 50"},
		{"Set below zero", func(p *RunningProgress) { p.Set(-1) }, "0 of 50"},
		{"no overflow", func(p *RunningProgress) {
			p.SetTotal(math.MaxInt64)
			p.Add(math.MaxInt64)
			p.Add(math.MaxInt64)
			p.Add(math.MinInt64)
			p.Add(math.MaxInt64)
		}, "9,223,372,036,854,775,807 of 9,223,372,036,854,775,807"},
		{"a smaller total moves the bar back", func(p *RunningProgress) {
			p.Set(40)
			p.SetTotal(20)
		}, "20 of 20"},
		{"a larger total keeps the position", func(p *RunningProgress) {
			p.Set(40)
			p.SetTotal(80)
		}, "40 of 80"},
		{"a total of 0 makes a spinner that keeps counting", func(p *RunningProgress) {
			p.Set(40)
			p.SetTotal(0)
			p.Add(60)
		}, "100"},
		{"a total after a spinner", func(p *RunningProgress) {
			p.SetTotal(-1)
			p.Add(80)
			p.SetTotal(60)
		}, "60 of 60"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, _ := liveOutput(t, 80, 4)

				p := NewProgress("Copying", 50).WithOutput(out).Start()
				defer p.Stop()

				tt.move(p)

				p.line.mu.Lock()

				got := p.line.bar.count()
				if p.line.bar.total <= 0 {
					got = p.line.bar.amountOf(p.line.bar.pos, p.line.bar.pos)
				}
				p.line.mu.Unlock()

				if got != tt.want {
					t.Errorf("count = %q; want %q", got, tt.want)
				}
			})
		})
	}
}

func TestProgressRunningLine(t *testing.T) {
	noTaskbar(t)

	tests := []struct {
		name string
		cfg  Progress
		move func(p *RunningProgress)
		want string
	}{
		{"at zero", NewProgress("Uploading", 12), func(*RunningProgress) {}, "⠋ Uploading  ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁    0%  0 of 12"},
		{"half", NewProgress("Uploading", 12), func(p *RunningProgress) { p.Add(6) }, "⠋ Uploading  ▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁   50%  6 of 12"},
		{"full", NewProgress("Uploading", 12), func(p *RunningProgress) { p.Add(12) }, "⠋ Uploading  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  100%  12 of 12"},
		{"99.9% is not 100%", NewProgress("Uploading", 1000), func(p *RunningProgress) { p.Add(999) }, "⠋ Uploading  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄   99%  999 of 1,000"},
		{"with a hint", NewProgress("Uploading", 12).WithHint("a.png"), func(p *RunningProgress) { p.Add(3) }, "⠋ Uploading  ▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   25%  3 of 12  a.png"},
		{"without the percentage", NewProgress("Uploading", 12).WithPercentage(false), func(p *RunningProgress) { p.Add(3) }, "⠋ Uploading  ▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁  3 of 12"},
		{"without the count", NewProgress("Uploading", 12).WithCount(false), func(p *RunningProgress) { p.Add(3) }, "⠋ Uploading  ▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   25%"},
		{"a bar of its own width", NewProgress("Uploading", 12).WithBarWidth(8).WithBarWidth(-3).WithBarWidth(12), func(p *RunningProgress) { p.Add(3) }, "⠋ Uploading  ▄▄▄▁▁▁▁▁▁▁▁▁   25%  3 of 12"},
		{"bytes", NewProgress("Downloading", 900).WithBytes(true), func(p *RunningProgress) { p.Add(512) }, "⠋ Downloading  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁   56%  512 of 900 B"},
		{"kilobytes", NewProgress("Downloading", 999_999).WithBytes(true), func(p *RunningProgress) { p.Add(99_999) }, "⠋ Downloading  ▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁    9%  99.9 of 999.9 kB"},
		{"megabytes", NewProgress("Downloading", 1_284_000).WithBytes(true), func(p *RunningProgress) { p.Add(99_999) }, "⠋ Downloading  ▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁    7%  0.0 of 1.2 MB"},
		{"terabytes", NewProgress("Backing up", 4_500_000_000_000_000).WithBytes(true), func(p *RunningProgress) { p.Add(1_000_000_000_000_000) }, "⠋ Backing up  ▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   22%  1,000.0 of 4,500.0 TB"},
		{"without a total", NewProgress("Indexing", 0).WithHint("src/"), func(p *RunningProgress) { p.Add(1284) }, "⠋ Indexing  1,284  src/"},
		{"without a total, nothing counted", NewProgress("Indexing", 0), func(*RunningProgress) {}, "⠋ Indexing"},
		{"a wide text", NewProgress("日本語のファイル", 4), func(p *RunningProgress) { p.Add(1) }, "⠋ 日本語のファイル  ▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   25%  1 of 4"},
		{"a styled text", NewProgress("\x1b[1mBold\x1b[0m\ttext\nhere", 4), func(*RunningProgress) {}, "⠋ Bold    text here  ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁    0%  0 of 4"},
		{"the zero Progress", Progress{}, func(*RunningProgress) {}, "⠋"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 100, 4)

				p := tt.cfg.WithOutput(out).Start()
				defer p.Stop()

				tt.move(p)
				synctest.Sleep(130 * time.Millisecond)

				barScreenIs(t, vt, "while it runs", tt.want)
			})
		})
	}
}

// A narrow terminal takes room from the bar first, then from the details,
// then from the text, and drops the bar before the text gets too short.
func TestProgressFitsTheTerminal(t *testing.T) {
	noTaskbar(t)

	tests := []struct {
		cols int
		want string
	}{
		{80, "⠋ Downloading  ▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁   50%  6 of 12  mirror 2"},
		{60, "⠋ Downloading  ▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁   50%  6 of 12  mirror 2"},
		{48, "⠋ Downloading  ▄▄▄▄▁▁▁▁   50%  6 of 12  mirror 2"},
		{47, "⠋ Downloading  ▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁   50%"},
		{40, "⠋ Downloading  ▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁   50%"},
		{29, "⠋ Downloading  ▄▄▄▄▁▁▁▁   50%"},
		{28, "⠋ Downloadi…  ▄▄▄▄▁▁▁▁   50%"},
		{27, "⠋ Downloading"},
		{10, "⠋ Downloa…"},
		{3, "⠋ …"},
		{2, "⠋"},
		{1, "⠋"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.cols), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, tt.cols, 4)

				p := NewProgress("Downloading", 12).WithHint("mirror 2").WithOutput(out).Start()
				defer p.Stop()

				p.Add(6)
				synctest.Sleep(130 * time.Millisecond)

				barScreenIs(t, vt, fmt.Sprintf("at %d columns", tt.cols), tt.want)
			})
		})
	}

	// Without a total the details go before the text is cut.
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 24, 4)

		p := NewProgress("Indexing the workspace", 0).WithHint("src/").WithOutput(out).Start()
		defer p.Stop()

		p.Add(1284)
		synctest.Sleep(130 * time.Millisecond)

		barScreenIs(t, vt, "at 24 columns", "⠋ Indexing the workspace")

		// A layout width pinned below the terminal limits the line.
		vt.Resize(60, 4)

		pinnedOut := out.WithWidth(30)
		short := NewProgress("Compiling", 10).WithOutput(pinnedOut).Start()

		defer short.Stop()

		synctest.Sleep(130*time.Millisecond + screen.DefaultFrameInterval)
		barLastLineIs(t, vt, "with a layout width of 30", "⠋ Compiling  ▁▁▁▁▁▁▁▁▁▁▁    0%")
	})
}

// Several bars line up, other output appears above them, and each ends
// where it stands.
func TestProgressStack(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 90, 10)

		redis := NewProgress("Pulling redis:8", 43_000_000).WithBytes(true).WithETA(false).WithOutput(out).Start()
		api := NewProgress("Pulling acme/api:1.4.2", 121_000_000).WithBytes(true).WithETA(false).WithOutput(out).Start()
		wait := NewSpinner("Waiting for acme/worker:1.4.2").WithHint("queued").WithTimer(false).WithOutput(out).Start()

		redis.Set(31_000_000)
		api.Set(22_000_000)

		synctest.Sleep(130*time.Millisecond + screen.DefaultFrameInterval)
		barScreenIs(t, vt, "with two bars and a spinner", strings.Join([]string{
			"⠋ Pulling redis:8         ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁   72%  31.0 of 43.0 MB",
			"⠋ Pulling acme/api:1.4.2  ▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   18%  22.0 of 121.0 MB",
			"⠋ Waiting for acme/worker:1.4.2  queued",
		}, "\n"))

		// Output of other code appears above the bars.
		out.Println("Using the layer cache")
		fmt.Fprintln(api, "layer 3 of 7 verified")

		// A longer text moves every bar.
		redis.Update("Pulling redis:8 from the mirror")
		synctest.Sleep(130*time.Millisecond + screen.DefaultFrameInterval)

		barScreenIs(t, vt, "after output and a longer text", strings.Join([]string{
			"Using the layer cache",
			"layer 3 of 7 verified",
			"⠋ Pulling redis:8 from the mirror  ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁   72%  31.0 of 43.0 MB",
			"⠋ Pulling acme/api:1.4.2           ▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   18%  22.0 of 121.0 MB",
			"⠋ Waiting for acme/worker:1.4.2  queued",
		}, "\n"))

		// The bar with the longest text ends where it stands, and the rest
		// line up again.
		redis.Set(43_000_000)
		redis.Success("Pulled redis:8")
		synctest.Sleep(130*time.Millisecond + screen.DefaultFrameInterval)

		barScreenIs(t, vt, "after the first bar ended", strings.Join([]string{
			"Using the layer cache",
			"layer 3 of 7 verified",
			"✓ Pulled redis:8  43.0 MB",
			"⠋ Pulling acme/api:1.4.2  ▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   18%  22.0 of 121.0 MB",
			"⠋ Waiting for acme/worker:1.4.2  queued",
		}, "\n"))

		api.Stop()
		wait.Stop()
	})
}

// The estimate follows the speed of the last seconds and does not jump with
// a burst.
func TestProgressEstimate(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 100, 4)

		p := NewProgress("Copying", 1000).WithOutput(out).Start()
		defer p.Stop()

		estimate := func() string {
			p.line.mu.Lock()
			defer p.line.mu.Unlock()

			return p.line.bar.estimate()
		}

		// Nothing is known before the bar moved.
		synctest.Sleep(3 * time.Second)

		if got := estimate(); got != "" {
			t.Errorf("estimate before the first step = %q; want none", got)
		}

		// 10 steps per second, in steps of one every 100ms.
		var seen []string

		for i := range 300 {
			p.Add(1)
			synctest.Sleep(100 * time.Millisecond)

			if i%10 == 9 {
				seen = append(seen, estimate())
			}

			if i == 150 {
				// A burst of 100 steps.
				p.Add(100)
			}
		}

		// The speed is known within two seconds of the first step, and
		// the estimate counts down with a steady speed.
		if seen[1] == "" {
			t.Errorf("estimate 2s after the first step = %q; want one", seen[1])
		}

		for i := 2; i < 15; i++ {
			if d := secondsLeft(t, seen[i-1]) - secondsLeft(t, seen[i]); d < 0 || d > 2 {
				t.Errorf("estimate went from %q to %q in a second of steady speed", seen[i-1], seen[i])
			}
		}

		// The burst shortens the estimate over a few seconds, not at once.
		for i := 15; i < len(seen); i++ {
			if d := secondsLeft(t, seen[i-1]) - secondsLeft(t, seen[i]); d < -10 || d > 20 {
				t.Errorf("estimate jumped from %q to %q after a burst", seen[i-1], seen[i])
			}
		}
	})
}

// secondsLeft returns the seconds that an estimate such as "1m 7s left"
// stands for.
func secondsLeft(t *testing.T, estimate string) int {
	t.Helper()

	var minutes, seconds int

	if _, err := fmt.Sscanf(estimate, "%dm %ds left", &minutes, &seconds); err == nil {
		return minutes*60 + seconds
	}

	if _, err := fmt.Sscanf(estimate, "%ds left", &seconds); err != nil {
		t.Fatalf("estimate %q has no time", estimate)
	}

	return seconds
}

// A static output prints the start line and the final line, and nothing in
// between.
func TestProgressStatic(t *testing.T) {
	snapshot(t, "static", func(out *Output) {
		synctest.Test(t, func(*testing.T) {
			p := NewProgress("Downloading", 29_500_000).WithBytes(true).WithOutput(out).Start()

			p.Add(15_000_000)
			p.Update("Downloading acme-1.4.2.tar.gz")
			synctest.Sleep(7400 * time.Millisecond)
			p.Add(14_500_000)
			p.Success("Downloaded acme-1.4.2.tar.gz")

			failing := NewProgress("Uploading", 50).WithOutput(out).WithTail(1).Start()
			fmt.Fprintln(failing, "upload 7: connection reset")
			failing.Add(7)
			synctest.Sleep(4100 * time.Millisecond)
			failing.Fail()

			NewProgress("Checking", 3).WithOutput(out).WithTransient(true).Start().Success()
			NewProgress("Waiting", 12).WithOutput(out).Start().Stop()

			plain := NewProgress("Indexing", 0).WithOutput(out).Start()
			fmt.Fprintln(plain, "skipped vendor/")
			plain.Add(1284)
			plain.Warning("Indexed with 1 warning")
		})
	})
}

func TestProgressContext(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 8)
		cfg := NewProgress("Downloading", 50).WithOutput(out)

		timeout, cancelTimeout := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancelTimeout()

		cfg.StartContext(timeout).Add(7)
		synctest.Sleep(31 * time.Second)

		canceled, cancel := context.WithCancel(t.Context())
		p := cfg.StartContext(canceled)

		synctest.Sleep(2 * time.Second)
		cancel()
		synctest.Wait()

		// The handle of a bar that the context ended does nothing more.
		p.Add(50)
		p.Success("too late")

		done, stopDone := context.WithCancel(t.Context())
		stopDone()
		cfg.StartContext(done).Success("too late")

		live, stopLive := context.WithCancel(t.Context())
		cfg.StartContext(live).Success("Downloaded")
		stopLive()

		cfg.StartContext(nil).Stop() //nolint:staticcheck // a nil context must not panic

		barScreenIs(t, vt, "after the contexts ended", strings.Join([]string{
			"▲ Downloading  timed out",
			"▲ Downloading  canceled",
			"▲ Downloading  canceled",
			"✓ Downloaded  0 of 50",
			"○ Downloading  stopped at 0 of 50",
		}, "\n"))
	})
}

// A signal ends the bar with the interrupted line, and a panic that a
// deferred Stop sees leaves the terminal in order.
func TestProgressInterrupted(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 6)

		first := NewProgress("Uploading", 10).WithOutput(out).Start()
		second := NewProgress("Indexing", 0).WithOutput(out).WithTransient(true).Start()

		synctest.Sleep(2 * time.Second)

		// What the screen does when SIGINT arrives, without the signal.
		first.line.finish(endInterrupted, nil)
		second.line.finish(endInterrupted, nil)

		first.Success()
		second.Stop()

		barScreenIs(t, vt, "after the interrupt", "▲ Uploading  interrupted\n▲ Indexing  interrupted")
	})

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 6)

		p := NewProgress("Uploading", 10).WithETA(false).WithOutput(out).Start()
		p.Add(4)

		synctest.Sleep(1300 * time.Millisecond)
		screen.Restore()
		synctest.Wait()

		// Restore closes the region with what it showed. The handle still
		// ends, and its goroutine is gone.
		p.Stop()
		barScreenIs(t, vt, "after the screen closed the region", "⠋ Uploading  ▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁   40%  4 of 10")
	})

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 6)

		func() {
			defer func() {
				if r := recover(); r != "kaboom" {
					t.Errorf("recovered %v; want the panic", r)
				}
			}()

			p := NewProgress("Uploading", 10).WithOutput(out).Start()
			defer p.Stop()

			p.Add(3)
			synctest.Sleep(1300 * time.Millisecond)
			panic("kaboom")
		}()

		barScreenIs(t, vt, "after the panic", "○ Uploading  stopped at 3 of 10 after 1.3s")

		if c := vt.Cursor(); !c.Visible {
			t.Errorf("cursor after the panic is hidden")
		}
	})
}

// The taskbar of a terminal that knows OSC 9;4 shows the percentage while
// the bar runs, and nothing once it ended, in every ending.
func TestProgressTaskbar(t *testing.T) {
	noTaskbar(t)
	t.Setenv("WT_SESSION", "f6a2a9c0")

	tests := []struct {
		name string
		end  func(p *RunningProgress)
	}{
		{"Success", func(p *RunningProgress) { p.Success() }},
		{"Fail", func(p *RunningProgress) { p.Fail() }},
		{"Warning", func(p *RunningProgress) { p.Warning() }},
		{"Stop", (*RunningProgress).Stop},
		{"interrupted", func(p *RunningProgress) { p.line.finish(endInterrupted, nil) }},
		{"Restore", func(*RunningProgress) {
			screen.Restore()
			synctest.Wait()
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 60, 6)

				p := NewProgress("Uploading", 10).WithOutput(out).Start()

				// The screen shows the state of each frame, so every step
				// gets a frame of its own.
				for _, step := range []func(){
					func() { p.Add(3) },
					func() { p.Add(1) },
					func() { p.Add(0) },
					func() { p.SetTotal(0) },
					func() { p.SetTotal(10) },
				} {
					step()
					synctest.Sleep(screen.DefaultFrameInterval)
				}

				synctest.Sleep(300 * time.Millisecond)
				tt.end(p)
				synctest.Wait()

				parts := strings.Split(vt.Output(), "\x1b]9;4;")[1:]
				got := make([]string, 0, len(parts))

				for _, part := range parts {
					state, _, _ := strings.Cut(part, "\x1b\\")
					got = append(got, state)
				}

				want := []string{"1;0", "1;30", "1;40", "3;0", "1;40", "0;0"}
				if strings.Join(got, " ") != strings.Join(want, " ") {
					t.Errorf("taskbar states = %q; want %q", got, want)
				}

				p.Stop()
			})
		})
	}

	// Other terminals get no sequence, and a static output never does.
	for _, env := range []string{"", "static"} {
		synctest.Test(t, func(t *testing.T) {
			if env == "" {
				t.Setenv("WT_SESSION", "")
			}

			out, vt := liveOutput(t, 60, 6)
			if env == "static" {
				out = out.WithMode(ModeStatic)
			}

			p := NewProgress("Uploading", 10).WithOutput(out).Start()
			p.Add(5)
			p.Success()

			if strings.Contains(vt.Output(), "\x1b]9;") {
				t.Errorf("%q output wrote OSC 9: %q", env, vt.Output())
			}
		})
	}

	for env, want := range map[string]bool{
		"WT_SESSION=1":           true,
		"ConEmuANSI=ON":          true,
		"ConEmuANSI=OFF":         false,
		"TERM_PROGRAM=ghostty":   true,
		"TERM_PROGRAM=iTerm.app": false,
		"":                       false,
	} {
		key, value, _ := strings.Cut(env, "=")
		lookup := func(k string) (string, bool) {
			if k != key {
				return "", false
			}

			return value, true
		}

		if got := taskbarProgress(lookup); got != want {
			t.Errorf("taskbarProgress(%s) = %t; want %t", env, got, want)
		}
	}
}

// Every ending leaves no goroutine behind, which the leak check of the
// package verifies, and Stop returns when the redraw goroutine has stopped.
func TestProgressLeavesNoGoroutine(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 6)

		for _, end := range []func(*RunningProgress){
			(*RunningProgress).Stop,
			func(p *RunningProgress) { p.Success() },
			func(p *RunningProgress) { p.Fail() },
			func(p *RunningProgress) { p.Warning() },
		} {
			p := NewProgress("Working", 4).WithOutput(out).Start()

			synctest.Sleep(300 * time.Millisecond)
			end(p)

			select {
			case <-p.line.gone:
			default:
				t.Errorf("the redraw goroutine still runs after the ending returned")
			}
		}

		lineup := &out.shared.bars

		lineup.mu.Lock()
		defer lineup.mu.Unlock()

		if len(lineup.members) != 0 {
			t.Errorf("bars left in their lineup: %v", lineup.members)
		}
	})
}

// Many bars one after the other start no more OS threads than a few: a
// bar leaves no goroutine blocked in a system call behind.
func TestProgressThreads(t *testing.T) {
	noTaskbar(t)

	threads := pprof.Lookup("threadcreate")
	before := threads.Count()

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 60, 6)

		for range 200 {
			p := NewProgress("Uploading", 10).WithOutput(out).Start()
			p.Add(5)
			synctest.Sleep(100 * time.Millisecond)
			p.Stop()
		}
	})

	if grown := threads.Count() - before; grown > 20 {
		t.Errorf("200 bars created %d OS threads; want at most 20", grown)
	}
}

func TestProgressReader(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 80, 4)

		data := strings.Repeat("x", 2_500_000)
		p := NewProgress("Downloading", int64(len(data))).WithBytes(true).WithTimer(false).WithOutput(out).Start()

		var copied bytes.Buffer

		n, err := io.Copy(&copied, p.Reader(strings.NewReader(data)))
		if n != int64(len(data)) || err != nil || copied.String() != data {
			t.Errorf("io.Copy through Reader = %d, %v; want %d, nil and the data", n, err, len(data))
		}

		p.Success("Downloaded")
		barScreenIs(t, vt, "after the copy", "✓ Downloaded  2.5 MB")

		// A nil reader is at its end, and a bar that ended still reads.
		if n, err := p.Reader(nil).Read(make([]byte, 4)); n != 0 || !errors.Is(err, io.EOF) {
			t.Errorf("Reader(nil).Read = %d, %v; want 0, io.EOF", n, err)
		}

		if got, err := io.ReadAll(p.Reader(strings.NewReader("abc"))); string(got) != "abc" || err != nil {
			t.Errorf("Reader of an ended bar read %q, %v; want %q, nil", got, err, "abc")
		}
	})
}

func TestProgressTone(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 80, 4)
		out := variantOutput(vt, vttest.Variant{Colors: vttest.TrueColor}).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false)

		p := NewProgress("Migrating", 4).WithTone(ToneWarning).WithOutput(out).Start()
		defer p.Stop()

		p.Add(2)
		synctest.Sleep(130 * time.Millisecond)

		want := "‹› Migrating  ‹fg=#f4b63d›▄▄▄▄▄▄▄▄▄▄▄▄‹fg=#5b5e62›▁"
		if got := vt.StyledScreen(); !strings.HasPrefix(got, "‹fg=#f4b63d bold›") || !strings.Contains(got, want) {
			t.Errorf("styled line = %q; want it to start with %q", got, want)
		}
	})
}

// A speed that promises more than maxEstimate shows no estimate.
func TestProgressSlowEstimate(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 80, 4)

		p := NewProgress("Archiving", 1_000_000_000).WithCount(false).WithOutput(out).Start()
		defer p.Stop()

		for range 3 {
			p.Add(1)
			synctest.Sleep(time.Second)
		}

		barScreenIs(t, vt, "at one step a second", "⠋ Archiving  ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁    0%")
	})
}

func TestProgressQuiet(t *testing.T) {
	var buf bytes.Buffer

	out := pinned(&buf).WithQuiet(true)

	p := NewProgress("Downloading", 10).WithOutput(out).WithTail(2).Start()
	p.Add(5)
	fmt.Fprintln(p, "log line")

	if got, err := io.ReadAll(p.Reader(strings.NewReader("data"))); string(got) != "data" || err != nil {
		t.Errorf("Reader on a quiet output read %q, %v; want %q, nil", got, err, "data")
	}

	p.Fail()

	if buf.Len() != 0 {
		t.Errorf("a quiet output got %q from progress bars; want nothing", buf.String())
	}
}

func TestSizeText(t *testing.T) {
	tests := []struct {
		n, scale int64
		want     string
	}{
		{0, 0, "0 B"},
		{999, 999, "999 B"},
		{1000, 1000, "1.0 kB"},
		{29_500_000, 29_500_000, "29.5 MB"},
		{29_599_999, 29_599_999, "29.5 MB"},
		{0, 29_500_000, "0 MB"},
		{11_200_000, 29_500_000, "11.2 MB"},
		{999_999, 29_500_000, "0.9 MB"},
		{2_000_000_000_000, 2_000_000_000_000, "2.0 TB"},
		{math.MaxInt64, math.MaxInt64, "9,223,372.0 TB"},
	}

	b := &barState{cfg: Progress{bytes: true}}

	for _, tt := range tests {
		if got := b.amountOf(tt.n, tt.scale); got != tt.want {
			t.Errorf("amountOf(%d, %d) = %q; want %q", tt.n, tt.scale, got, tt.want)
		}
	}
}

func FuzzProgress(f *testing.F) {
	f.Add("Downloading", "mirror 2", int64(50), int64(7), 40)
	f.Add("日本語のファイル", "", int64(0), int64(1284), 12)
	f.Add("\x1b[31mred\x1b[0m\ttab\nline", "\x1b]8;;http://x\x1b\\link", int64(-3), int64(-9), 1)
	f.Add("a\x07b\rc\x1b[2J\u009bd", "\x00\x08", int64(10), int64(5), 30)

	f.Fuzz(func(t *testing.T, text, hint string, total, pos int64, cols int) {
		cols = min(max(cols, 1), 200)

		synctest.Test(t, func(t *testing.T) {
			// The terminal is wider than the layout, so a line that is too
			// long shows as one instead of wrapping.
			vt := vttest.NewTerminal(t, 260, 4)
			out := pinned(vt).WithWidth(cols).WithMode(ModeInteractive).WithSignalReraise(false)

			p := NewProgress(text, total).WithHint(hint).WithBytes(pos%2 == 0).WithOutput(out).Start()
			p.Set(pos)
			p.Add(pos)

			synctest.Sleep(1300 * time.Millisecond)
			synctest.Wait()

			screenText := vt.Screen()
			if rows := strings.Count(screenText, "\n") + 1; rows != 1 {
				t.Errorf("the running bar takes %d rows; want 1:\n%s", rows, screenText)
			}

			for line := range strings.SplitSeq(screenText, "\n") {
				// A wide character takes two cells even at one column.
				if w := (Canvas{}).Cells(line); w > max(cols, 2) {
					t.Errorf("a line of %d cells at %d columns: %q", w, cols, line)
				}
			}

			p.Stop()

			if !vt.Cursor().Visible {
				t.Errorf("cursor hidden after Stop")
			}

			noInputControls(t, vt.Output(), text+hint)
		})
	})
}

// Bars start and end from many goroutines at once, on one output and on
// two: none of them sees a bar of its group before that bar is drawn.
func TestProgressConcurrentStarts(t *testing.T) {
	noTaskbar(t)

	out, _ := liveOutput(t, 80, 24)
	other := pinned(io.Discard).WithWidth(80).WithMode(ModeInteractive).WithSignalReraise(false)

	for range 20 {
		var wg sync.WaitGroup

		for i := range 50 {
			wg.Go(func() {
				o := out
				if i%5 == 0 {
					o = other
				}

				p := NewProgress(strings.Repeat("x", i%7+1), 10).WithOutput(o).Start()
				p.Add(int64(i % 10))
				p.Update(strings.Repeat("y", i%11+1))
				p.Stop()
			})
		}

		wg.Wait()
	}

	for _, o := range []*Output{out, other} {
		lineup := &o.shared.bars

		lineup.mu.Lock()
		left := len(lineup.members)
		lineup.mu.Unlock()

		if left != 0 {
			t.Errorf("%d bars left in their lineup after all ended", left)
		}
	}
}

// The bars of one output take one bar width and one decision whether the
// details show, so their percentages stand in one column.
func TestProgressGroupFits(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 4)

		small := NewProgress("Pulling redis", 43_000_000).WithBytes(true).WithETA(false).WithOutput(out).Start()
		large := NewProgress("Pulling api", 1_200_000_000).WithBytes(true).WithETA(false).WithOutput(out).Start()

		small.Set(9_000_000)
		large.Set(500_000_000)

		// The first frames report the details, the next ones fit to them.
		synctest.Sleep(300 * time.Millisecond)

		lastLines := func(when string, want ...string) {
			t.Helper()

			synctest.Wait()

			lines := strings.Split(firstFrames(vt.Screen()), "\n")
			if got := strings.Join(lines[max(len(lines)-len(want), 0):], "\n"); got != strings.Join(want, "\n") {
				t.Errorf("last lines %s:\n%s\nwant:\n%s", when, got, strings.Join(want, "\n"))
			}
		}

		lastLines("with details of different widths",
			"⠋ Pulling redis  ▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   20%  9.0 of 43.0 MB",
			"⠋ Pulling api    ▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁   41%  0.5 of 1.2 GB",
		)

		// Too narrow for the widest details: no bar shows details.
		vt.Resize(46, 4)
		synctest.Sleep(300 * time.Millisecond)

		lastLines("at 46 columns",
			"⠋ Pulling redis  ▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   20%",
			"⠋ Pulling api    ▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁   41%",
		)

		small.Stop()
		large.Stop()
	})
}

// A bar that gave up its details takes back the room they leave.
func TestBarPartsFit(t *testing.T) {
	c := Canvas{}.WithWidth(80)

	tests := []struct {
		name  string
		parts barParts
		room  int
		want  string
	}{
		{
			"details too wide",
			barParts{text: "Downloading", pad: 11, width: 24, percent: "40%", ratio: 0.4, details: strings.Repeat("d", 50)},
			78,
			"Downloading  ▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁   40%",
		},
		{
			"details of the group too wide",
			barParts{text: "Downloading", pad: 11, width: 24, percent: "40%", ratio: 0.4, details: "1 of 2", wideDetails: 50},
			78,
			"Downloading  ▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁   40%",
		},
		{
			"room for a part of the bar",
			barParts{text: "Downloading", pad: 11, width: 24, percent: "40%", ratio: 0.5, details: strings.Repeat("d", 50)},
			31,
			"Downloading  ▄▄▄▄▄▄▁▁▁▁▁▁   40%",
		},
	}

	for _, tt := range tests {
		if got := tt.parts.fit(c, tt.room); got != tt.want {
			t.Errorf("%s: fit(%d) = %q; want %q", tt.name, tt.room, got, tt.want)
		}
	}
}

// The taskbar shows a bar that still runs when another one ends, and
// nothing once the last has ended.
func TestProgressTaskbarOfSeveral(t *testing.T) {
	noTaskbar(t)
	t.Setenv("WT_SESSION", "f6a2a9c0")

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 6)

		first := NewProgress("First", 10).WithOutput(out).Start()
		first.Add(5)
		synctest.Sleep(screen.DefaultFrameInterval)

		second := NewProgress("Second", 10).WithOutput(out).Start()
		second.Add(2)
		synctest.Sleep(screen.DefaultFrameInterval)

		second.Success()
		synctest.Sleep(5 * time.Second)

		first.Success()

		parts := strings.Split(vt.Output(), "\x1b]9;4;")[1:]
		got := make([]string, 0, len(parts))

		for _, part := range parts {
			state, _, _ := strings.Cut(part, "\x1b\\")
			got = append(got, state)
		}

		want := []string{"1;0", "1;50", "1;20", "1;50", "0;0"}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("taskbar states = %q; want %q", got, want)
		}
	})
}

// A stall hides the estimate instead of letting it grow, and the speed
// after it is that of the steps after it.
func TestProgressEstimateAfterStall(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 100, 4)

		p := NewProgress("Copying", 1000).WithOutput(out).Start()
		defer p.Stop()

		estimate := func() string {
			p.line.mu.Lock()
			defer p.line.mu.Unlock()

			return p.line.bar.estimate()
		}

		steps := func(n int) {
			for range n {
				p.Add(1)
				synctest.Sleep(100 * time.Millisecond)
			}
		}

		// 10 steps per second up to 100.
		steps(100)

		if got := secondsLeft(t, estimate()); got < 85 || got > 95 {
			t.Errorf("estimate at 100 of 1000 = %ds; want about 90s", got)
		}

		// A minute without a step.
		for i := range 60 {
			synctest.Sleep(time.Second)

			if got := estimate(); i >= 10 && got != "" {
				t.Fatalf("estimate %ds into a stall = %q; want none", i+1, got)
			}
		}

		// 10 steps per second again: within a few seconds the estimate
		// is about right.
		steps(30)

		if got := secondsLeft(t, estimate()); got < 75 || got > 100 {
			t.Errorf("estimate 3s after the stall = %ds; want about 87s", got)
		}
	})
}

// A first speed is measured from the first step on: coarse steps give the
// speed of the steps, not twice that.
func TestProgressFirstEstimate(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 100, 4)

		p := NewProgress("Copying", 100).WithOutput(out).Start()
		defer p.Stop()

		// One step of 10 every second.
		for range 3 {
			p.Add(10)
			synctest.Sleep(time.Second)
		}

		p.line.mu.Lock()
		rate := p.line.bar.rate
		p.line.mu.Unlock()

		if rate < 8 || rate > 11 {
			t.Errorf("speed after three steps of 10 a second = %.1f steps per second; want about 10", rate)
		}
	})
}

// Every text a caller hands to a progress bar is cleaned: no control
// character or escape sequence of it reaches the terminal.
func TestProgressCleansCallerText(t *testing.T) {
	noTaskbar(t)

	// run starts a bar of p, moves it, calls during and ends it with end.
	run := func(p Progress, during func(rp *RunningProgress), end func(rp *RunningProgress)) {
		rp := p.Start()
		rp.Add(3)
		synctest.Sleep(300 * time.Millisecond)

		if during != nil {
			during(rp)
			synctest.Sleep(300 * time.Millisecond)
		}

		end(rp)
	}

	stop := (*RunningProgress).Stop
	fail := func(rp *RunningProgress) { rp.Fail() }

	checkCleaned(t, []cleanCase{
		{"text", true, func(out *Output, h string) { run(NewProgress(h, 10).WithOutput(out), nil, stop) }},
		{"text without a total", true, func(out *Output, h string) { run(NewProgress(h, 0).WithOutput(out), nil, stop) }},
		{"hint", true, func(out *Output, h string) { run(NewProgress("Work", 10).WithHint(h).WithOutput(out), nil, stop) }},
		{"Update", true, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithOutput(out), func(rp *RunningProgress) { rp.Update(h) }, stop)
		}},
		{"SetHint", true, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithOutput(out), func(rp *RunningProgress) { rp.SetHint(h) }, stop)
		}},
		{"Write", false, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithOutput(out), func(rp *RunningProgress) { fmt.Fprintln(rp, h) }, stop)
		}},
		{"Write with a tail", false, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithTail(2).WithOutput(out), func(rp *RunningProgress) { fmt.Fprint(rp, h) }, fail)
		}},
		{"Success", true, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithOutput(out), nil, func(rp *RunningProgress) { rp.Success(h) })
		}},
		{"Fail", true, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithOutput(out), nil, func(rp *RunningProgress) { rp.Fail(h) })
		}},
		{"Warning", true, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithOutput(out), nil, func(rp *RunningProgress) { rp.Warning(h) })
		}},
		{"success text", true, func(out *Output, h string) {
			run(NewProgress("Work", 10).WithSuccessText(h).WithOutput(out), nil, func(rp *RunningProgress) { rp.Success() })
		}},
		{"fail text", true, func(out *Output, h string) { run(NewProgress("Work", 10).WithFailText(h).WithOutput(out), nil, fail) }},
	})
}

// A position never wraps around past the largest int64.
func TestAddClamped(t *testing.T) {
	tests := []struct {
		pos, n, want int64
	}{
		{0, 5, 5},
		{10, -3, 7},
		{math.MaxInt64 - 1, 1, math.MaxInt64},
		{math.MaxInt64 - 1, 2, math.MaxInt64},
		{math.MaxInt64, math.MaxInt64, math.MaxInt64},
		{1, math.MaxInt64, math.MaxInt64},
	}

	for _, tt := range tests {
		if got := addClamped(tt.pos, tt.n); got != tt.want {
			t.Errorf("addClamped(%d, %d) = %d; want %d", tt.pos, tt.n, got, tt.want)
		}
	}
}

// shortReader reads at most n bytes at a time.
type shortReader struct {
	r io.Reader
	n int
}

func (s shortReader) Read(p []byte) (int, error) {
	return s.r.Read(p[:min(len(p), s.n)])
}

// The reader of a bar counts the bytes it read, not the room it got.
func TestProgressReaderCounts(t *testing.T) {
	noTaskbar(t)

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 80, 4)

		p := NewProgress("Downloading", 1000).WithOutput(out).Start()
		defer p.Stop()

		r := p.Reader(shortReader{r: strings.NewReader(strings.Repeat("x", 100)), n: 7})

		if _, err := r.Read(make([]byte, 64)); err != nil {
			t.Fatal(err)
		}

		p.line.mu.Lock()
		pos := p.line.bar.pos
		p.line.mu.Unlock()

		if pos != 7 {
			t.Errorf("position after a read of 7 bytes into 64 = %d; want 7", pos)
		}
	})
}
