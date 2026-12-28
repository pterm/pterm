package vttest_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pterm/pterm/internal/vttest"
)

// The three tests below show how printer tests read. The printers are toys
// written for this file: a status line, a spinner and a text prompt.

// status renders a success line for the output environment v.
func status(v vttest.Variant, text string) string {
	glyph := "✔"
	if v.ASCII {
		glyph = "+"
	}

	var color string

	switch {
	case v.Colors == vttest.NoColor:
		return glyph + " " + text
	case v.Colors < vttest.TrueColor:
		color = "\x1b[32m"
	case v.Light:
		color = "\x1b[38;2;30;130;60m"
	default:
		color = "\x1b[38;2;126;224;138m"
	}

	return color + glyph + "\x1b[0m " + text
}

// A static printer is rendered in every variant of the matrix, and its
// output must not contain anything but color sequences.
func TestExampleStatic(t *testing.T) {
	vttest.Matrix(t, "saved", func(t *testing.T, v vttest.Variant) string {
		out := status(v, "Saved 3 files")
		vttest.OnlySGR(t, out)

		return out
	})
}

// spinner draws a frame every 100ms until stop is closed, then prints a
// final status line in place of the animation.
func spinner(w io.Writer, text string, stop <-chan struct{}) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		defer close(done)

		frames := []string{"⠋", "⠙", "⠹", "⠸"}
		tick := time.NewTicker(100 * time.Millisecond)

		defer tick.Stop()

		fmt.Fprintf(w, "\x1b[?25l%s %s", frames[0], text)

		for i := 1; ; i++ {
			select {
			case <-tick.C:
				fmt.Fprintf(w, "\r%s %s", frames[i%len(frames)], text)
			case <-stop:
				fmt.Fprintf(w, "\r\x1b[2K✔ %s\n\x1b[?25h", text)
				return
			}
		}
	}()

	return done
}

// A live printer runs in a synctest bubble, where time is fake.
// synctest.Sleep moves it forward and waits until the spinner has drawn, and
// Frame records the screen at the steps worth reviewing.
func TestExampleLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := vttest.NewTerminal(t, 30, 3)
		stop := make(chan struct{})
		done := spinner(term, "Loading", stop)

		synctest.Wait()
		term.Frame("start")
		synctest.Sleep(250 * time.Millisecond)
		term.Frame("after 250ms")

		close(stop)
		<-done
		term.Frame("stopped")

		vttest.Golden(t, "frames", term.Frames())
	})
}

// prompt asks for a line of text. It echoes what is typed, handles
// Backspace and returns the answer on Enter.
func prompt(term *vttest.Terminal, question string) (string, error) {
	fmt.Fprintf(term, "%s ", question)

	var answer []rune

	buf := make([]byte, 64)

	for {
		n, err := term.Read(buf)
		if err != nil {
			return "", err
		}

		switch key := string(buf[:n]); key {
		case string(vttest.Enter):
			fmt.Fprintf(term, "\r\x1b[2K✔ %s %s\n", question, string(answer))
			return string(answer), nil
		case string(vttest.Backspace):
			if len(answer) > 0 {
				answer = answer[:len(answer)-1]

				fmt.Fprint(term, "\b \b")
			}

		default:
			if !strings.HasPrefix(key, "\x1b") {
				answer = append(answer, []rune(key)...)
				fmt.Fprint(term, key)
			}
		}
	}
}

// A prompt runs in its own goroutine and reads from the terminal. Send
// returns once the prompt has handled the keys, so the screen can be checked
// between them.
func TestExamplePrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := vttest.NewTerminal(t, 30, 3)
		answer := make(chan string, 1)

		go func() {
			// The only error is io.EOF when the test ends without Enter,
			// which the answer check below reports.
			a, _ := prompt(term, "Name?")
			answer <- a
		}()

		term.Send(vttest.Type("Adx"), vttest.Backspace)
		term.Frame("typed")
		term.Send(vttest.Type("a"), vttest.Left, vttest.Enter)
		term.Frame("answered")

		if got := <-answer; got != "Ada" {
			t.Errorf("prompt answer = %q; want %q", got, "Ada")
		}

		vttest.Golden(t, "frames", term.Frames())
	})
}

func ExampleVisible() {
	fmt.Println(vttest.Visible("\x1b[1mbold\x1b[0m\r\n"))
	// Output: ␛[1mbold␛[0m␍
}

func ExampleDiff() {
	fmt.Print(vttest.Diff("✔ Saved\n\x1b[32mdone", "✔ Saved\n\x1b[31mdone"))
	// Output:
	// @@ -1,2 +1,2 @@
	//  ✔ Saved
	// -␛[32mdone
	// +␛[31mdone
}

func ExampleVariants() {
	for _, v := range vttest.Variants() {
		fmt.Printf("%-16s colors=%-8d light=%-5v ascii=%-5v width=%d\n", v.Name, v.Colors, v.Light, v.ASCII, v.Width)
	}
	// Output:
	// truecolor-dark   colors=16777216 light=false ascii=false width=80
	// truecolor-light  colors=16777216 light=true  ascii=false width=80
	// 256color         colors=256      light=false ascii=false width=80
	// 16color          colors=16       light=false ascii=false width=80
	// nocolor          colors=0        light=false ascii=false width=80
	// ascii            colors=0        light=false ascii=true  width=80
	// narrow           colors=16777216 light=false ascii=false width=40
}

func ExampleType() {
	fmt.Printf("%q\n", vttest.Type("hi\n")+vttest.Up+vttest.Ctrl('c'))
	// Output: "hi\r\x1b[A\x03"
}
