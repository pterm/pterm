package vttest

import (
	"errors"
	"image/color"
	"io"
	"testing"
	"testing/synctest"
)

func write(t *testing.T, term *Terminal, s string) {
	t.Helper()

	if _, err := io.WriteString(term, s); err != nil {
		t.Fatalf("Write(%q) = %v; want nil", s, err)
	}
}

func TestTerminalScreen(t *testing.T) {
	tests := []struct {
		name   string
		out    string
		screen string
		cursor Cursor
	}{
		{"text", "hello\nworld", "hello\nworld", Cursor{5, 1, true}},
		{"trailing spaces", "a   \n   \n", "a", Cursor{0, 2, true}},
		{"carriage return overwrites", "loading\rdone", "doneing", Cursor{4, 0, true}},
		{"cursor movement", "a\x1b[3;5Hb\x1b[1;2Hc", "ac\n\n    b", Cursor{2, 0, true}},
		{"cursor up", "one\ntwo\x1b[1A\rONE", "ONE\ntwo", Cursor{3, 0, true}},
		{"erase line", "keep\nremove me\x1b[2K\rnew", "keep\nnew", Cursor{3, 1, true}},
		{"erase to end of line", "abcdef\x1b[3D\x1b[K", "abc", Cursor{3, 0, true}},
		{"erase display", "a\nb\nc\x1b[2J\x1b[H", "", Cursor{0, 0, true}},
		{"erase below", "a\nb\nc\x1b[2;1H\x1b[J", "a", Cursor{0, 1, true}},
		{"wrap", "0123456789abcdefghijklm", "0123456789\nabcdefghij\nklm", Cursor{3, 2, true}},
		{"wide characters", "中文 ok\n🙂x", "中文 ok\n🙂x", Cursor{3, 1, true}},
		{"hidden cursor", "\x1b[?25lspin", "spin", Cursor{4, 0, false}},
		{"synchronized output", "\x1b[?2026hframe\x1b[?2026l", "frame", Cursor{5, 0, true}},
		{"hyperlink", "\x1b]8;;https://pterm.sh\x1b\\docs\x1b]8;;\x1b\\ end", "docs end", Cursor{8, 0, true}},
		{"save and restore cursor", "ab\x1b7\ncd\x1b8X", "abX\ncd", Cursor{3, 0, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := NewTerminal(t, 10, 5)
			write(t, term, tt.out)

			if got := term.Screen(); got != tt.screen {
				t.Errorf("%s: Screen() after %q = %q; want %q", tt.name, tt.out, got, tt.screen)
			}

			if got := term.Cursor(); got != tt.cursor {
				t.Errorf("%s: Cursor() after %q = %v; want %v", tt.name, tt.out, got, tt.cursor)
			}
		})
	}
}

func TestTerminalRaw(t *testing.T) {
	term := NewTerminal(t, 10, 3)
	term.SetRaw(true)
	write(t, term, "ab\ncd\r\nef")

	if got, want := term.Screen(), "ab\n  cd\nef"; got != want {
		t.Errorf("Screen() in raw mode = %q; want %q", got, want)
	}

	if got, want := term.Output(), "ab\ncd\r\nef"; got != want {
		t.Errorf("Output() = %q; want %q", got, want)
	}
}

func TestTerminalScrollback(t *testing.T) {
	term := NewTerminal(t, 10, 2)
	write(t, term, "one\ntwo\nthree\nfour")

	if got, want := term.Scrollback(), "one\ntwo"; got != want {
		t.Errorf("Scrollback() = %q; want %q", got, want)
	}

	if got, want := term.Screen(), "three\nfour"; got != want {
		t.Errorf("Screen() = %q; want %q", got, want)
	}

	want := "── scrollback ──\none\ntwo\n── screen 10x2 · cursor 4,1 visible ──\nthree\nfour"
	if got := term.Snapshot(); got != want {
		t.Errorf("Snapshot() = %q; want %q", got, want)
	}
}

func TestTerminalStyledScreen(t *testing.T) {
	tests := []struct {
		name, out, want string
	}{
		{"plain", "text", "text"},
		{"truecolor and bold", "\x1b[1;38;2;126;224;138m✔\x1b[0m Saved", "‹fg=#7ee08a bold›✔‹› Saved"},
		{"basic colors", "\x1b[31mr\x1b[92mg\x1b[0m", "‹fg=red›r‹fg=bright-green›g‹›"},
		{"256 colors", "\x1b[38;5;208mo\x1b[48;5;17m \x1b[m", "‹fg=208›o‹bg=17› ‹›"},
		{"reset placement on a space", "\x1b[32m✔ \x1b[0mok", "‹fg=green›✔‹› ok"},
		{"attributes", "\x1b[2;3;9mx\x1b[7m \x1b[m", "‹faint italic strike›x‹reverse strike› ‹›"},
		{"underline styles", "\x1b[4mu\x1b[4:3;58;2;255;0;0mc\x1b[m", "‹underline›u‹underline=curly ul=#ff0000›c‹›"},
		{"hyperlink", "\x1b]8;id=1;https://pterm.sh\x1b\\go\x1b]8;;\x1b\\", "‹link=https://pterm.sh link-params=id=1›go‹›"},
		{"trailing styled blank", "a\x1b[44m  \x1b[m  ", "a‹bg=blue›  ‹›"},
		{"wide characters", "\x1b[36m中\x1b[m文", "‹fg=cyan›中‹›文"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := NewTerminal(t, 20, 2)
			write(t, term, tt.out)

			if got := term.StyledScreen(); got != tt.want {
				t.Errorf("%s: StyledScreen() after %q = %q; want %q", tt.name, tt.out, got, tt.want)
			}
		})
	}
}

func TestTerminalResize(t *testing.T) {
	term := NewTerminal(t, 10, 3)
	write(t, term, "0123456789\nab")
	term.Resize(5, 4)

	if cols, rows := term.Size(); cols != 5 || rows != 4 {
		t.Errorf("Size() after Resize(5, 4) = %d, %d; want 5, 4", cols, rows)
	}

	if got, want := term.Screen(), "01234\nab"; got != want {
		t.Errorf("Screen() after Resize(5, 4) = %q; want %q", got, want)
	}
}

func TestTerminalFrames(t *testing.T) {
	term := NewTerminal(t, 10, 2)
	write(t, term, "\x1b[?25l⠋ wait")
	term.Frame("start")
	write(t, term, "\r\x1b[2K✔ done\n\x1b[?25h")
	term.Frame("done")

	want := "── start · cursor 6,0 hidden ──\n⠋ wait\n── done · cursor 0,1 visible ──\n✔ done"
	if got := term.Frames(); got != want {
		t.Errorf("Frames() = %q; want %q", got, want)
	}
}

func TestTerminalReplies(t *testing.T) {
	tests := []struct {
		name, query, want string
	}{
		{"cursor position report", "ab\x1b[6n", "\x1b[1;3R"},
		{"background color", "\x1b]11;?\x07", "\x1b]11;rgb:0000/0000/0000\x07"},
		{"primary device attributes", "\x1b[c", "\x1b[?62;1;6;22c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := NewTerminal(t, 10, 2)
			write(t, term, tt.query)

			buf := make([]byte, 64)

			n, err := term.Read(buf)
			if got := string(buf[:n]); err != nil || got != tt.want {
				t.Errorf("%s: Read after %q = %q, %v; want %q, nil", tt.name, tt.query, got, err, tt.want)
			}
		})
	}
}

func TestTerminalSetColors(t *testing.T) {
	term := NewTerminal(t, 10, 2)
	term.SetColors(color.RGBA{0x10, 0x10, 0x10, 0xff}, color.RGBA{0xff, 0xff, 0xff, 0xff})
	write(t, term, "\x1b]11;?\x1b\\")

	buf := make([]byte, 64)
	n, _ := term.Read(buf)

	// The emulator ends OSC replies with BEL even when the query ended with ST.
	if got, want := string(buf[:n]), "\x1b]11;rgb:ffff/ffff/ffff\x07"; got != want {
		t.Errorf("reply to OSC 11 after SetColors(dark, white) = %q; want %q", got, want)
	}
}

func TestTerminalClosed(t *testing.T) {
	var term *Terminal

	t.Run("inner", func(t *testing.T) {
		term = NewTerminal(t, 10, 2)
	})

	if _, err := term.Write([]byte("late")); !errors.Is(err, errClosed) {
		t.Errorf("Write after the test ended = %v; want %v", err, errClosed)
	}

	if _, err := term.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("Read after the test ended = %v; want %v", err, io.EOF)
	}
}

func TestTerminalReadSend(t *testing.T) {
	term := NewTerminal(t, 10, 2)
	term.Queue(Type("hé"), Enter, Up, Paste("a b"))
	term.CloseInput()

	var got []string

	buf := make([]byte, 16)
	for {
		n, err := term.Read(buf)
		if err != nil {
			break
		}

		got = append(got, string(buf[:n]))
	}

	want := []string{"h", "é", "\r", "\x1b[A", "a b"}
	if len(got) != len(want) {
		t.Fatalf("reads = %q; want %q", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("read %d = %q; want %q", i, got[i], want[i])
		}
	}
}

func TestTerminalReadShortBuffer(t *testing.T) {
	term := NewTerminal(t, 10, 2)
	term.Queue(Delete)

	buf := make([]byte, 2)

	n, _ := term.Read(buf)
	if got := string(buf[:n]); got != "\x1b[" {
		t.Errorf("first Read with 2-byte buffer = %q; want %q", got, "\x1b[")
	}

	n, _ = term.Read(buf)
	if got := string(buf[:n]); got != "3~" {
		t.Errorf("second Read with 2-byte buffer = %q; want %q", got, "3~")
	}
}

func TestTerminalModes(t *testing.T) {
	term := NewTerminal(t, 10, 2)
	write(t, term, "\x1b[?1h\x1b[?2004h")
	term.Queue(Up, Home, Paste("x"))
	write(t, term, "\x1b[?1l\x1b[?2004l")
	term.Queue(Up)

	want := []string{"\x1bOA", "\x1bOH", "\x1b[200~x\x1b[201~", "\x1b[A"}
	buf := make([]byte, 16)

	for _, w := range want {
		n, _ := term.Read(buf)
		if got := string(buf[:n]); got != w {
			t.Errorf("Read after mode changes = %q; want %q", got, w)
		}
	}
}

// echo is a toy program that echoes every key press it reads until EOF.
func echo(term *Terminal) <-chan int {
	done := make(chan int, 1)

	go func() {
		buf := make([]byte, 16)
		reads := 0

		for {
			n, err := term.Read(buf)
			if err != nil {
				done <- reads
				return
			}

			reads++

			_, _ = term.Write(buf[:n]) // writes only fail after the test
		}
	}()

	return done
}

func TestTerminalSendSettles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := NewTerminal(t, 20, 2)
		done := echo(term)

		term.Send(Type("ab"))

		if got, want := term.Screen(), "ab"; got != want {
			t.Errorf("Screen() after Send(Type(%q)) = %q; want %q", "ab", got, want)
		}

		term.Send(Type("c"))

		if got, want := term.Screen(), "abc"; got != want {
			t.Errorf("Screen() after Send(Type(%q)) = %q; want %q", "c", got, want)
		}

		term.CloseInput()

		if got := <-done; got != 3 {
			t.Errorf("echo read %d key presses; want 3", got)
		}
	})
}

func TestTerminalCleanupUnblocksReader(t *testing.T) {
	// The reader is still blocked when the bubble ends. Closing the terminal
	// at cleanup releases it, so synctest.Test returns instead of reporting
	// a deadlock.
	synctest.Test(t, func(t *testing.T) {
		term := NewTerminal(t, 10, 2)
		_ = echo(term) // never finishes; cleanup closes its input
	})
}
