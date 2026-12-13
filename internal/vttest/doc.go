// Package vttest is the test harness for PTerm's printers.
//
// It works on plain inputs (bytes written to an [io.Writer], strings and
// callbacks) and never imports the root package, so it can test any printer in
// any output mode. A failing assertion reports a readable unified diff with
// escape sequences made visible.
//
// # Golden files
//
// [Golden] compares output against testdata/<TestName>/<name>.golden. Escape
// and control characters are stored as Unicode control pictures, so ESC
// appears as ␛ and a styled golden file reads like
//
//	␛[38;2;139;140;249m✔␛[0m Saved
//
// Run the tests with -update, or with PTERM_UPDATE_GOLDEN=1 when the run
// covers packages that do not import vttest, to rewrite golden files after an
// intended change, then review the diff:
//
//	go test . -update
//	PTERM_UPDATE_GOLDEN=1 go test ./...
//
// Both are ignored when the CI environment variable is set, so CI never
// rewrites a golden file. [Matrix] renders one case in every [Variant] of the
// standard output matrix and goldens each one.
//
// # Static output
//
// [NoEscapes] and [OnlySGR] check a raw output stream and report the offending
// sequence with its byte offset.
//
// # Virtual terminal
//
// [NewTerminal] returns a [Terminal] backed by a terminal emulator. It is the
// writer for live printers and the reader for prompts. [Terminal.Screen],
// [Terminal.StyledScreen], [Terminal.Scrollback] and [Terminal.Cursor] describe
// what a user would see, and [Terminal.Frame] records the screen at marked
// points of an animation.
//
// # Input
//
// [Terminal.Send] feeds [Keys] to the program reading from the terminal, one
// key press per read. It runs inside a [testing/synctest] bubble and returns
// once the program has handled the keys, so the test can check the screen
// between them:
//
//	term.Send(vttest.Type("Ada"), vttest.Enter)
//
// [Terminal.Queue] only queues keys, for tests outside a bubble.
//
// # Goroutine leaks
//
// [VerifyNoLeaks] runs the tests of a package and fails the run when
// goroutines are still alive afterwards:
//
//	func TestMain(m *testing.M) {
//		os.Exit(vttest.VerifyNoLeaks(m))
//	}
package vttest
