---
name: writing-examples
description: Rules for PTerm's example programs under _examples/ and its godoc examples, including key tapes for interactive programs and how the example and screenshot scripts run them. Load when writing or changing anything in _examples/ or an Example function, and when reviewing one.
metadata:
  internal: true
---

# Write examples

PTerm has two kinds of example. Programs under `_examples/` are what people copy into their own tools and what the screenshots show. Godoc examples are the documentation that `go test` checks. Load `go-style` and `writing-comments` before writing either.

## Programs under `_examples/`

Each program reads top to bottom like a short tutorial that a newcomer understands.

`_examples/demo` is the one exception to the plain `main` and the key tape below: a self-playing tour needs a player that types its own answers and chapters that play one at a time. Every other program stays a plain `main` that its `keys.tape` drives.

- **One idea per program.** The `demo` of a printer shows it the way a README would; every other folder shows one notable variant.
- **Realistic data.** A deploy, a download, a package list, a region menu. Never `foo`, `bar` or `test`.
- **Plain `main`.** The calls in the order they print. No helper layers, no abstractions, no unused code. A small type for the data is fine (`type region struct`).
- **Blank lines.** A section gets one in front of it and a header one behind it, see "Blank lines" in the package doc; write no `pterm.Println()` there. Write one where the rule sets none and the reader needs a gap, such as between two boxes or two error blocks.
- **Errors as a real tool handles them.** A canceled prompt is no error. Every prompt program checks the answer the same way, with the comment on the first check only:

  ```go
  if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
  	// Esc or Ctrl+C: the prompt has printed its canceled line, so the
  	// program ends quietly.
  	return
  }

  if err != nil {
  	pterm.Error.Println(err)
  	os.Exit(1)
  }
  ```

  Any other error that ends `main` takes the same two lines, `pterm.Error.Println(err)` and `os.Exit(1)`. `pterm.Fatal` stays for its own godoc example.
- **A top comment** right above `package main` in the form `// Command <folder> shows ...`: one sentence on what the program shows. A variant adds a sentence on when to pick it: `Pick it when ...`.
- **Comments a reader cannot get from the call**: why an option is set, what happens in a pipe, in CI or under a coding agent (that phrase, in that order), when to pick this variant over another, a trap a newcomer walks into (an error that must be checked, a handle that must be ended, a surprising default). No comment that repeats the line below it.
- **Names.** A live handle is named after its work (`install`, `build`, `pull`, `download`), never `s` or `p`. A struct for the data is lowercase and local to the program.
- **Time.** A live example may sleep to stand in for real work, about one second per step, so that the whole program runs for 2 to 6 seconds and the GIF reads. Write durations as `time.Second` or `1200 * time.Millisecond`; a sleep that stands for named work says so: `// stands in for the build`.

### Folders

`_examples/<printer>/<variant>/main.go`, all lowercase, words joined by hyphens: `_examples/table/from-csv/`. `<printer>` is the type in lowercase; a printer that existed in v0.12 keeps the folder name v0.12 used where that is reasonable (`progressbar` for `Progress`, `bulletlist` for `List`, `slog` for `LogHandler`), so screenshots of both versions line up. Every printer has a `demo`.

### README files

Every example folder, every printer folder and `_examples/` itself have a generated `README.md` with the output and the code. Never edit one. After a change to an example run `task examples-readme -- <printer>/<variant>`, which renders its image and rewrites the files. CI fails on an outdated one. The first paragraph of the package comment becomes the description.

### Interactive programs

A program that asks gets a `keys.tape` beside its `main.go`: the key presses of a person answering it, in VHS syntax.

```
Sleep 1.5s
Down
Sleep 500ms
Type "ap"
Sleep 1s
Enter
Sleep 1s
```

The commands are `Sleep`, `Type "text"` and the named keys `Enter`, `Tab`, `Space`, `Backspace`, `Escape`, `Up`, `Down`, `Right`, `Left` and `Ctrl+C`, each with an optional `@<speed>` and a repeat count. Start with a pause so the prompt is on screen before the first key, and end with one so the answered line shows. The tape is the only automation: the program itself has no code that presses keys.

### How the scripts run them

- `task examples` (`scripts/examples.sh`, also in CI) builds every program. It runs each one that has no `keys.tape` with `PTERM_MODE=static NO_COLOR=1`, no input and a 60 s limit, and fails on a non-zero exit. So a program without a tape must finish in static mode: a prompt in it needs a default. A program that shows a failure exits like a real tool and declares its status with a line `//example:exit 1` at the end of its package comment.
- `task screenshots` (`scripts/screenshots.sh`) runs each program in a 100-column virtual terminal, dark and light, feeds `keys.tape` to it, renders PNGs and records a GIF of live and interactive programs. `scripts/screenshots.sh --help` says how it tells static, live and interactive apart and which screen each kind becomes.

Before you report, run the program in a terminal, piped through `cat`, with `NO_COLOR=1`, `PTERM_THEME=light`, `PTERM_GLYPHS=ascii` and `PTERM_WIDTH=40`, and read each output. A shell that sets `AI_AGENT` or `AGENT` makes PTerm static: unset both to see the interactive run.

## Godoc examples

- They live in the family file `example_<family>_test.go`, package `pterm_test`, named `ExampleTable`, `ExampleTable_WithColumnAlign` or `ExampleTable_fitting` (lowercase suffix for a scenario).
- Every exported type gets one, and its main paths one each. Prefer an example with `// Output:`: only those run, and they keep the doc honest.
- `TestMain` in `main_test.go` pins the default output for them: static, no color, Unicode glyphs, the dark theme, 80 columns, and stderr into stdout. Output is therefore plain text, also from `Warning` and `Error`.
- An `// Output:` comment cannot hold trailing spaces (gofmt strips them), so output with a trailing space never matches: printers end no line in spaces. Output that depends on time or randomness gets no `// Output:`.
- A prompt, a live printer that waits, or anything else that needs a terminal gets an example without `// Output:`; it still compiles and shows up in the docs.
- An example that changes the default output saves it first and puts it back: `old := pterm.Default()` and `defer pterm.SetDefault(old)`, so later examples keep the pinned output.
- Use every value a prompt returns: print the answer instead of discarding it with `_ = v`.
- A blank line stands before `// Output:`.
- Same rules as the programs: realistic data, comments that add something, the smallest code that shows the point.
