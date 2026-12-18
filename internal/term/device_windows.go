//go:build windows

package term

import (
	"io"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func inspect(w io.Writer) device {
	var d device

	withFD(w, func(fd uintptr) {
		h := windows.Handle(fd)

		var mode uint32
		if windows.GetConsoleMode(h, &mode) != nil {
			_, d.terminal = ptyName(h)
			d.vt = d.terminal

			return
		}

		d.terminal = true
		d.console = true
		d.vt = enableVT(h)
		d.size = sizeOfFD(fd)

		// The code page is a hint for the glyph set only; 0 means unknown.
		d.codePage, _ = windows.GetConsoleOutputCP()
	})

	return d
}

func isTerminal(v any) bool {
	var ok bool

	withFD(v, func(fd uintptr) {
		h := windows.Handle(fd)

		var mode uint32
		if windows.GetConsoleMode(h, &mode) == nil {
			ok = true

			return
		}

		_, ok = ptyName(h)
	})

	return ok
}

func sameTerminal(a, b io.Writer) bool {
	idA, ok := terminalID(a)
	if !ok {
		return false
	}

	idB, ok := terminalID(b)

	return ok && idA == idB
}

// terminalID names the terminal behind v: the pipe name of a Cygwin or MSYS2
// pty, or "console" for a console, because a process has at most one.
func terminalID(v any) (string, bool) {
	var (
		id string
		ok bool
	)

	withFD(v, func(fd uintptr) {
		h := windows.Handle(fd)

		var mode uint32
		if windows.GetConsoleMode(h, &mode) == nil {
			id, ok = "console", true

			return
		}

		id, ok = ptyName(h)
	})

	return id, ok
}

// vtConsoles maps a console handle to a func() bool that enables virtual
// terminal processing once and reports whether the console has it.
var vtConsoles sync.Map

// enableVT turns on virtual terminal processing for the console behind h and
// reports whether it is on. It reports false for consoles older than
// Windows 10 and for consoles set to legacy mode, which cannot interpret
// escape sequences.
func enableVT(h windows.Handle) bool {
	enable, _ := vtConsoles.LoadOrStore(h, sync.OnceValue(func() bool {
		var mode uint32
		if windows.GetConsoleMode(h, &mode) != nil {
			return false
		}

		if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
			return true
		}

		return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
	}))

	return enable.(func() bool)()
}

// ptyName returns the pipe name behind h and reports whether it belongs to a
// Cygwin or MSYS2 pty.
func ptyName(h windows.Handle) (string, bool) {
	kind, err := windows.GetFileType(h)
	if err != nil || kind != windows.FILE_TYPE_PIPE {
		return "", false
	}

	// FILE_NAME_INFO holds the name length in bytes followed by the name in
	// UTF-16. Pty names are short, so a longer name fails and is no pty. The
	// struct keeps the buffer 4-byte aligned: Windows may fail the call with
	// ERROR_NOACCESS for a buffer that is not, and Windows Server 2025 does.
	var info struct {
		length uint32
		name   [windows.MAX_PATH]uint16
	}

	err = windows.GetFileInformationByHandleEx(h, windows.FileNameInfo,
		(*byte)(unsafe.Pointer(&info)), //nolint:gosec // the call fills the struct through this pointer
		uint32(unsafe.Sizeof(info)))
	if err != nil {
		return "", false
	}

	n := info.length / 2
	if n > windows.MAX_PATH {
		return "", false
	}

	s := windows.UTF16ToString(info.name[:n])

	return s, isPtyName(s)
}
