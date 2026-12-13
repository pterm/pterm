package screen

import "os"

// exit ends the process. Tests replace it.
var exit = os.Exit //nolint:forbidigo // Exit is the one way out of the process that the library has

// Exit restores every terminal as [Restore] does and ends the process with
// the given status.
//
// Nothing else in the library ends the process. Exit exists for the two
// callers that have to: Fatal of the root package, and the handling of an
// interrupt on Windows, see [Config.NoReraise].
func Exit(code int) {
	Restore()
	exit(code)
}
