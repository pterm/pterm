//go:build !unix && !windows

package pterm

import "os"

// sameFile reports whether a and b are one regular file. Nothing else has
// an identity that this system reports.
func sameFile(a, b *os.File) bool {
	ia, errA := a.Stat()
	ib, errB := b.Stat()

	return errA == nil && errB == nil && ia.Mode().IsRegular() && ib.Mode().IsRegular() && os.SameFile(ia, ib)
}
