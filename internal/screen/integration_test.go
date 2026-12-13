package screen

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/term"
)

// termConfig builds a Config from the term and layout packages, the way an
// output of the root package does.
func termConfig(out io.Writer, env term.Env) Config {
	caps := term.Detect(out, nil, env)

	// The screen counts rows the way the terminal wraps them. A width from
	// PTERM_WIDTH or COLUMNS is a layout decision and must stay out of it.
	physical := func(string) (string, bool) { return "", false }

	return withLayout(Config{
		Live: caps.Mode == term.Interactive && caps.VT,
		Same: term.SameTerminal,
		// Typed characters come in through standard input.
		DisableEcho: func() func() { return term.DisableEcho(nil) },
		Size: func() (cols, rows int) {
			size := term.SizeOf(out, physical)

			return size.Width, size.Height
		},
		WatchSize: func() (func(quit <-chan struct{}) bool, func()) {
			watcher := term.WatchSize(out, env)

			wait := func(quit <-chan struct{}) bool {
				select {
				case <-watcher.C:
					return true
				case <-quit:
					return false
				}
			}

			return wait, watcher.Stop
		},
	})
}

// withLayout sets the layout seams of cfg to the layout package.
func withLayout(cfg Config) Config {
	var ruler layout.Ruler

	cfg.Rows = ruler.Rows
	cfg.Width = ruler.Width
	cfg.Wrap = func(line string, cols int) string { return ruler.Wrap(line, cols, layout.KeepSpaces) }
	cfg.Sanitize = func(text string) string { return ruler.Sanitize(text, 0) }

	return cfg
}

// The seams of Config take the term and layout packages as they are.
func TestTermAndLayoutSeams(t *testing.T) {
	env := func(key string) (string, bool) {
		if key == "PTERM_WIDTH" {
			return "30", true
		}

		return "", false
	}

	var buf bytes.Buffer

	cfg := termConfig(&buf, env)
	if cfg.Live {
		t.Fatal("Config for a buffer is live; want static")
	}

	if cols, rows := cfg.Size(); cols != 0 || rows != 0 {
		t.Errorf("Size of a buffer = %d, %d; want 0, 0", cols, rows)
	}

	w := NewWriter(&buf, cfg)

	pop := w.Push(Decorator{Prefix: "│  "})
	r := w.Open(Options{Announce: true})
	r.Set(Text("Capturing"))
	fmt.Fprintln(w, "漢字 and text")
	r.Finish(Text("Captured"))
	pop()

	if got, want := buf.String(), "│  Capturing\n│  漢字 and text\n│  Captured\n"; got != want {
		t.Errorf("static output with the real seams = %q; want %q", got, want)
	}

	// A live region starts and stops the size watcher of the term package.
	buf.Reset()

	cfg.Live = true
	w = NewWriter(&buf, cfg)
	r = w.Open(Options{})
	r.Set(Text("frame"))
	r.Finish(Text("done"))

	if !strings.Contains(buf.String(), "done") {
		t.Errorf("live output with the real seams = %q; want it to contain the final content", buf.String())
	}

	if got := openScreens(); got != 0 {
		t.Errorf("screens with regions or decorators = %d; want 0", got)
	}
}

// Characters that take two cells wrap earlier than their count suggests:
// one that does not fit into the rest of a row moves to the next row whole.
// With the row count of the layout package the regions are still erased
// exactly.
func TestWideCharacters(t *testing.T) {
	contents := []string{
		"漢字かな交じり文の長い行です",
		"a漢字かな交じり文の長い行です",
		"mixed 漢字 and latin text, 日本語 too",
		"rocket 🚀 launch 🚀🚀🚀 done",
		"one\n二行目はとても長い行になります\nthree",
	}

	for _, cols := range []int{5, 6, 9, 14, 31} {
		t.Run(fmt.Sprintf("cols=%d", cols), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(cols, 60)
				w := NewWriter(v, withLayout(v.config()))

				fmt.Fprintln(w, "head")

				r := w.Open(Options{})
				defer r.Erase()

				for _, content := range contents {
					r.Set(Text(content))
					synctest.Sleep(DefaultFrameInterval)
					r.Set(Text("x"))
					synctest.Sleep(DefaultFrameInterval)

					if got, want := v.text(), "head\nx"; got != want {
						t.Errorf("text after replacing %q = %q; want %q", content, got, want)

						return
					}
				}

				// The same under a decorator, where the screen wraps.
				pop := w.Push(Decorator{Prefix: "│ "})
				defer pop()

				for _, content := range contents {
					r.Set(Text(content))
					synctest.Sleep(DefaultFrameInterval)
					r.Set(Text("x"))
					synctest.Sleep(DefaultFrameInterval)

					if got, want := v.text(), "head\n│ x"; got != want {
						t.Errorf("text after replacing %q under a decorator = %q; want %q", content, got, want)

						return
					}
				}

				// Final content with wide characters lands below the head
				// and nothing of the region stays behind it.
				r.Set(Text(contents[0]))
				synctest.Sleep(DefaultFrameInterval)
				r.Finish(Text("終"))

				if got, want := v.text(), "head\n│ 終"; got != want {
					t.Errorf("text after Finish = %q; want %q", got, want)
				}
			})
		})
	}
}
