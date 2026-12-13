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
// rewrites a golden file.
//
// # Static output
//
// [NoEscapes] and [OnlySGR] check a raw output stream and report the offending
// sequence with its byte offset.
package vttest
