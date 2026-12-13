//go:build !unix

package screen

// signalHelper is the child of the signal tests, which only Unix has.
func signalHelper(string) {}
