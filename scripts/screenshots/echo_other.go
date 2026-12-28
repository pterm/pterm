//go:build !linux && !darwin

package main

import "os"

// echoes reports false: without a way to read the pty's modes, every reply
// goes to the program.
func echoes(*os.File) bool { return false }
