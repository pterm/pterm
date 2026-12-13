//go:build !unix && !windows

package term

import "io"

// Platforms other than Unix and Windows, such as js/wasm and plan9, have no
// terminal this package can detect, so their output is static.

func inspect(io.Writer) device {
	return device{}
}

func isTerminal(any) bool {
	return false
}

func sameTerminal(io.Writer, io.Writer) bool {
	return false
}
