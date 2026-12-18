//go:build windows

package pterm

import (
	"os"

	"golang.org/x/sys/windows"
)

// compareObjectHandles reports whether two handles refer to the same
// kernel object. Windows 10 1607 and later have it.
var compareObjectHandles = windows.NewLazySystemDLL("kernelbase.dll").NewProc("CompareObjectHandles")

// sameFile reports whether a and b are one regular file, or one pipe.
// Windows reports no identity for a pipe in what Stat returns, so
// os.SameFile holds every two pipes the same; the handles tell. A console
// is the same terminal as another, see [sameScreen], and a device such as
// NUL is never the same as anything: it shows nothing of what it gets.
func sameFile(a, b *os.File) bool {
	ha, hb := windows.Handle(a.Fd()), windows.Handle(b.Fd())

	ta, err := windows.GetFileType(ha)
	if err != nil {
		return false
	}

	tb, err := windows.GetFileType(hb)
	if err != nil || ta != tb {
		return false
	}

	switch ta {
	case windows.FILE_TYPE_DISK:
		ia, errA := a.Stat()
		ib, errB := b.Stat()

		return errA == nil && errB == nil && ia.Mode().IsRegular() && ib.Mode().IsRegular() && os.SameFile(ia, ib)

	case windows.FILE_TYPE_PIPE:
		if ha == hb {
			return true
		}

		if compareObjectHandles.Find() != nil {
			return false
		}

		same, _, _ := compareObjectHandles.Call(uintptr(ha), uintptr(hb))

		return same != 0
	}

	return false
}
