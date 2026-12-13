package term

import (
	"io"

	"golang.org/x/term"
)

// Size is a terminal size in character cells. A zero field means the
// dimension is unknown.
type Size struct {
	Width  int
	Height int
}

// SizeOf returns the size to lay out output for w. The width comes from
// PTERM_WIDTH, then from the terminal, then from COLUMNS. The height comes
// from the terminal, then from LINES. A dimension that none of them provides
// stays 0: callers treat it as unknown instead of guessing 80 columns.
func SizeOf(w io.Writer, env Env) Size {
	return resolveSize(terminalSize(w), env)
}

func resolveSize(terminal Size, env Env) Size {
	size := Size{Width: env.cells("PTERM_WIDTH"), Height: max(terminal.Height, 0)}

	if size.Width == 0 {
		size.Width = max(terminal.Width, 0)
	}

	if size.Width == 0 {
		size.Width = env.cells("COLUMNS")
	}

	if size.Height == 0 {
		size.Height = env.cells("LINES")
	}

	return size
}

func terminalSize(w io.Writer) Size {
	var size Size

	withFD(w, func(fd uintptr) {
		size = sizeOfFD(fd)
	})

	return size
}

// sizeOfFD returns the window size of the terminal behind fd. It is zero when
// fd is no terminal, and for a Cygwin or MSYS2 pty on Windows, whose size
// Windows does not know.
func sizeOfFD(fd uintptr) Size {
	width, height, err := term.GetSize(fdInt(fd))
	if err != nil {
		return Size{}
	}

	return Size{Width: width, Height: height}
}
