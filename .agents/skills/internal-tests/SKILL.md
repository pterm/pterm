---
name: internal-tests
description: How PTerm's own tests are built, from golden files and the snapshot matrix to the virtual terminal under synctest, contract and fuzz tests, signal subprocesses and the leak check. Load when writing, fixing or reviewing a test in this repository, when a golden file or a fuzz seed changes, and when a test hangs or flakes.
metadata:
  internal: true
---

# Tests in this repository

The harness is `internal/vttest`; its package doc and `example_test.go` show each kind of test in a few lines. The root package's helpers live in `main_test.go`. Load `go-style` first: its rules R46 to R50 (table tests, no assertion library, `got` before `want`, the input in every failure message) hold for every test here.

## The layers

| Layer | Where | What it proves |
|---|---|---|
| Unit | `<printer>_test.go`: a table test of `View` on `Canvas{}.WithWidth(w)` | every option, edge input, the fit order |
| Snapshot | `Test<Printer>Snapshots` with `snapshot` or `snapshotView` | the look in every variant of the matrix |
| Contract | `contract_test.go` | every printer keeps the promises of a Viewer and of the verbs |
| Fuzz | `Fuzz<Printer>` | no caller text breaks a view |
| Live, prompt | a virtual terminal inside `testing/synctest` | frames, final lines, keys, cancel, timeout |
| Signal | a subprocess of the test binary | what a real SIGINT leaves on the terminal |
| Leaks | `TestMain` of each package | no goroutine outlives the tests |

## Environment

`TestMain` in the root package clears the process environment except for what the toolchain needs (`keptEnv`) and pins the default output: static, no color, dark theme, Unicode glyphs, 80 columns. No test depends on the machine that runs it. A test that needs a variable sets it with `t.Setenv`; detection tests start from `cleanEnv(t, env)` in `detect_test.go`. Every other output in a test is pinned through `variantOutput(w, v)` or `pinned(w)`, so detection never runs. Detection on a pipe can block on Windows while another read or write on the same pipe handle is in flight; pinned outputs avoid it.

## Golden files and the snapshot matrix

`snapshot(t, name, show)` calls `show` with an output pinned to each variant of `vttest.Variants()` (true color dark and light, 256, 16, no color, ASCII, 40 columns) and compares with `testdata/<TestName>/<name>/<variant>.golden`. `vttest.Golden(t, name, got)` does the same for one string. Escape and control characters are stored as control pictures, so `␛[1m` is bold.

- Rewrite after an intended change: `go test . -run TestTableSnapshots -update` for one package, `task update-snapshots` (sets `PTERM_UPDATE_GOLDEN=1`) for all. Both are ignored when `CI` is set.
- Read every changed golden file before committing it. A golden file that is wrong is worse than none.

## Live printers and prompts

A live or interactive test runs inside `synctest.Test`, where time is fake. `synctest.Sleep(d)` moves time forward and waits until every goroutine of the test is idle; `synctest.Wait()` only waits. Never `time.Sleep`, never the wall clock.

```go
synctest.Test(t, func(t *testing.T) {
	vt := vttest.NewTerminal(t, 40, 6)
	out := variantOutput(vt, vttest.Variant{Name: "nocolor"}).
		WithMode(ModeInteractive).WithSignalReraise(false)

	s := NewSpinner("Installing").WithOutput(out).Start()
	synctest.Wait()
	vt.Frame("start")
	synctest.Sleep(time.Second)
	vt.Frame("a second later")
	s.Success("Installed 214 packages")
	vt.Frame("success")

	vttest.Golden(t, "frames", vt.Frames())
})
```

- The `Terminal` is the writer and the reader. `Screen`, `StyledScreen`, `Scrollback` and `Cursor` describe what a person sees; `Frame` records it at a step worth reviewing.
- `vt.Send(keys...)` feeds key presses and returns when the program has handled them; outside a bubble, `Queue` and `CloseInput`. Write keys with the named `vttest` constants and `vttest.Type`.
- Scripted input is decoded without timers, so a lone ESC is the Escape key only at the end of the input. An Escape that more keys follow is `"\x1b[27u"` (see the `escKey` constant in `prompt_test.go`).
- `WithSignalReraise(false)` on every interactive output, so a Ctrl+C in a test returns `ErrInterrupted` and does not signal the test process.
- Cover, for each live printer and prompt: the frames, every final line, other output printed while it runs, a resize, static mode, cancel, timeout, and no goroutine left in any ending.

## Contract tests

`contract_test.go` runs every printer in `contractViewers` through each variant at widths down to 1 and checks: no line wider than the canvas, no trailing newline, no escape sequence without color and only well-formed SGR and hyperlinks with color, nothing cut at width 0; `Render` prints `String` plus a newline; `WriteTo` a buffer writes plain text. `zeroViewers` renders every zero value to nothing. A new printer joins by being added to both maps; add what is special about it in its own test file.

## Fuzz targets

One `Fuzz<Printer>` per printer that takes caller text. Seeds cover wide characters, styled text, line breaks, tabs, control bytes and invalid UTF-8. The invariants are those of the contract: `vttest.NoEscapes` on a plain canvas, `checkView` on the canvases of `fuzzCanvases(width)`, no line wider than a known width, and `bounded` for a panic, a hang or an unbounded result. Measure width with `layout.Ruler`, never with `displaywidth` directly: `internal/layout` works around a width bug of that module.

```sh
go test . -run '^$' -fuzz '^FuzzTable$' -fuzztime 30s -parallel 2
```

Commit a seed that found a bug: it lands in `testdata/fuzz/Fuzz<Printer>/`.

## Signal tests in a subprocess

A real signal needs a process of its own; `live_signal_unix_test.go` is the model.

- The test binary runs itself: `exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLiveSignal$", "-pterm.live-signal-child="+mode)`.
- The child learns its role from a test flag, never from an environment variable: the root `TestMain` clears the environment, and a child that lost its role would run the test again and start a child of its own.
- Each child gets a deadline (`context.WithTimeout`) and its stdin as a pipe that closes with the test, so a child that missed the signal ends.
- The file carries `//go:build unix`; Windows needs its own test.

## Goroutine leaks

Every package that starts goroutines ends its `TestMain` with `os.Exit(vttest.VerifyNoLeaks(m))`. A leak fails the whole run and names the goroutine; fix the cause (a missing `Stop`, an unclosed input), never the check.

## Running

`task test` runs `go test -race ./...`. On a shared machine, run tests in the foreground with a deadline and the scope the task gives you; never leave a test or a fuzz run behind.
