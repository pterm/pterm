package pterm

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/pterm/pterm/internal/screen"
)

// The blank lines of the top level of an output, on a pipe and on a
// terminal: in front of a section, behind a header, and never one more
// where the caller printed one.
func TestTopLevelBlankLines(t *testing.T) {
	rule := strings.Repeat("─", 40)

	tests := []struct {
		name      string
		print     func(o *Output)
		pipe, tty string
	}{
		{
			"two sections",
			func(o *Output) { o.Println(NewSection("One")); o.Println(NewSection("Two", "body")) },
			"One\n\nTwo\n  body\n", "",
		},
		{
			"text then a section, then text",
			func(o *Output) { o.Println("before"); o.Println(NewSection("One")); o.Println("text") },
			"before\n\nOne\ntext\n", "",
		},
		{
			"a header then text",
			func(o *Output) { o.Println(NewHeader("Title")); o.Println("text") },
			"Title\n" + rule + "\n\ntext\n", "",
		},
		{
			"a header then a section, one blank line",
			func(o *Output) { o.Println(NewHeader("Title")); o.Println(NewSection("One")) },
			"Title\n" + rule + "\n\nOne\n", "",
		},
		{
			"a header at the end owes nothing",
			func(o *Output) { o.Println("a"); o.Println(NewHeader("Title")) },
			"a\nTitle\n" + rule + "\n", "",
		},
		{
			"blank lines of the caller count",
			func(o *Output) {
				o.Println("a")
				o.Println()
				o.Println(NewSection("One"))
				o.Println(NewHeader("T"))
				o.Println()
				o.Println("x")
			},
			"a\n\nOne\nT\n" + rule + "\n\nx\n", "",
		},
		{
			"stderr and stdout are one destination",
			func(o *Output) { Warning.WithOutput(o).Println("w"); o.Println(NewSection("One")) },
			"▲ w\n\nOne\n", "",
		},
		{
			"Print, Printf and Write",
			func(o *Output) {
				o.Print("a")
				o.Println(NewSection("One"))
				o.Printf("x\n\n")
				o.Println(NewSection("Two"))
				fmt.Fprint(o, "y\n")
				o.Println(NewSection("Three"))
			},
			"a\n\nOne\nx\n\nTwo\ny\n\nThree\n", "",
		},
		{
			"WriteTo an output",
			func(o *Output) { o.Println("a"); _, _ = NewSection("One").WriteTo(o) },
			"a\n\nOne\n", "",
		},
		{
			"inside and after a flow",
			func(o *Output) {
				o.Println(NewHeader("T"))
				f := NewFlow("Deploy").WithOutput(o).Start()
				o.Println(NewSection("Inside"))
				o.Println("x")
				f.Success()
				o.Println(NewSection("After"))
			},
			"T\n" + rule + "\n\n┌ Deploy\n│\n│ Inside\n│ x\n│\n└ Deploy done\n\nAfter\n", "",
		},
		{
			"with a live printer open",
			func(o *Output) {
				o.Println("before")
				s := NewSpinner("work").WithOutput(o).Start()
				o.Println(NewSection("One"))
				s.Success()
				o.Println(NewHeader("H"))
				NewSpinner("more").WithOutput(o).Start().Success()
			},
			"before\n○ work\n\nOne\n✓ work\nH\n" + rule + "\n\n○ more\n✓ more\n",
			"before\n\nOne\n✓ work\nH\n" + rule + "\n\n✓ more",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			tt.print(pinned(&buf).WithWidth(40).WithStderr(&buf))

			if got := buf.String(); got != tt.pipe {
				t.Errorf("on a pipe:\n%s\nwant:\n%s", got, tt.pipe)
			}

			want := tt.tty
			if want == "" {
				want = strings.TrimSuffix(tt.pipe, "\n")
			}

			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 40, 30)

				tt.print(out.WithStderr(vt))
				synctest.Sleep(screen.DefaultFrameInterval)
				screenIs(t, vt, "on a terminal", want)
			})
		})
	}
}

// A destination that printed nothing gets no blank line in front of a
// section, and String and WriteTo to another writer render as at the top.
func TestTopLevelFirstPrint(t *testing.T) {
	var buf bytes.Buffer

	o := pinned(&buf)
	o.Println(NewSection("One"))

	other := pinned(&bytes.Buffer{})
	other.Println("text on another destination")

	o.Println(NewSection("Two"))

	if got, want := buf.String(), "One\n\nTwo\n"; got != want {
		t.Errorf("printed %q; want %q", got, want)
	}

	var plain bytes.Buffer

	_, _ = NewSection("Three").WriteTo(&plain)

	if got := plain.String(); got != "Three\n" {
		t.Errorf("WriteTo(buffer) wrote %q; want %q", got, "Three\n")
	}
}
