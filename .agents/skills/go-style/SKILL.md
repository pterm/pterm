---
name: go-style
description: Binding Go rules and numbered review checks for the PTerm repository. Load before writing, changing or reviewing any Go code in this repo, tests and examples included.
metadata:
  internal: true
---

# Go style for PTerm

Every Go file in this repo follows these rules. They distill Effective Go, the Go code review comments, Google's Go style guide and the Go module compatibility guidance. Where PTerm decided differently, the [deviations](#pterm-deviations) say so and win.

- **Writing code:** apply the rules of every section your change touches.
- **Reviewing:** run all [review checks](#review-checks) against the diff, then the rules of each touched section. Cite every finding by number: `R30` for a rule, `C5` for a check, `D2` for a deviation.

## Naming

1. Never repeat the package name or the kind of thing: `pterm.Table`, not `pterm.TablePrinter`. No `XManager`, `XHelper`, `XData`.
2. Constructors start with `New` and take the required input: `NewTable(rows)`. Put the input type into the name only to disambiguate: `NewTableFromCSV(r)`.
3. No `Get` prefix. Getter `Owner()`, setter `SetOwner()`.
4. Methods that return a value get noun names, methods that act get verb names.
5. A one-method interface is the method name plus `-er`. No `-able`, no `I` prefix.
6. `String`, `Write`, `Read`, `Close`, `Flush`, `WriteTo` only with their standard library signature and meaning. A string conversion is `String()`, never `ToString()`.
7. Initialisms keep one case: `CSV`, `ID`, `ANSI`, `RGB`, `parseURL`.
8. Receiver names are one or two letters and the same on every method of a type. Never `this` or `self`.
9. `MustX` only for setup at program start, never on runtime input.

## Files and packages

10. Group code so a maintainer can guess the file from its name. There is no one-type-per-file rule; avoid both swarms of tiny files and files past roughly 1200 lines.
11. Keep tightly coupled types in one package. Split out only what is conceptually distinct, under `internal/<subject>`.
12. No `util`, `common` or `helper` packages.
13. The package comment lives in `doc.go` and nowhere else.

## Receivers and values

14. One receiver kind per type.
15. Pointer receiver when the method mutates, the type holds a mutex, or the type is large. Value receiver only for small, immutable types, which includes every PTerm config type (D1).
16. A value type that holds a slice or map copies it before writing. Config types hold no mutex.
17. Never copy a value whose methods are on the pointer type.

## Constructors, zero values, options

18. The zero value of every exported type is safe to use, and its doc comment says what it does.
19. Constructors return concrete types, never an interface.
20. An exported signature never changes, not even by adding a variadic parameter. Add a new function or option instead.
21. A new option keeps the old behavior at its zero value.
22. A boolean option takes a `bool` (`WithHeader(true)`), an enum option takes a constant, and the last call wins. Never `...bool`.

## Interfaces

23. Add an interface only for a real second implementation, never for mocking.
24. The consumer defines the interface. A producer exports one only when the interface is the product, like `Viewer`.
25. Keep exported interfaces small: once published they can never gain a method.
26. Write `var _ I = T{}` only where no existing conversion already checks the implementation.

## Errors and control flow

27. A function that can fail returns `error` as its last result. One that cannot fail returns no error (rendering is D2).
28. No in-band error values like `-1` or `""`. Return `(v, ok)` or `(v, error)`.
29. Return the `error` interface, never a concrete error type.
30. Error strings are lowercase, carry no trailing punctuation and start with `pterm:`.
31. Export a sentinel or an error type only when callers must tell errors apart, and document it. Callers check with `errors.Is` or `errors.AsType`, never by string.
32. Discarding an error with `_` needs a comment that says why.
33. Handle the error first and return. The happy path stays at the left margin; no `else` after a `return`.
34. Library code never panics on normal errors, no internal panic crosses the package boundary, and nothing calls `os.Exit` (except D4).

## Concurrency and state

35. No exported mutable package variables. The only mutable package state is the default output behind `Default()` and `SetDefault()` (D3).
36. Prefer synchronous APIs. Every goroutine has an obvious exit, documented where it starts.
37. A blocking, cancelable call takes `ctx context.Context` first and comes as a pair with the plain call: `Show`/`ShowContext`, `Run`/`RunContext`. Never store a context in a struct.
38. Document concurrency only where it differs from the default (a value is used by one goroutine at a time; top-level functions are safe for concurrent use). Always document cleanup.

## Generics

39. Start concrete. Add a type parameter only when identical code would otherwise repeat per type.
40. If the code only calls methods on the value, take an interface instead.
41. Pass a function (`label func(T) string`) instead of constraining `T` to a method.
42. Generic methods can neither be declared in an interface nor satisfy one, and reflection does not see them. Use them only where no interface is involved.

## Docs and examples

43. Every exported name has a full-sentence comment that starts with the name and says what it does or returns, not how. Comments follow the `writing-comments` skill.
44. Use `[Name]` doc links, `Deprecated:` paragraphs and indented code blocks.
45. Godoc examples live in `_test.go` files of package `pterm_test`, named `ExampleT`, `ExampleT_Method` or `ExampleT_suffix`. Only examples with an `// Output:` comment run, so their output must be deterministic and free of trailing spaces. Prompts get examples without `// Output:`.

## Tests

46. Tests sit beside the code: the same package for white-box tests, `pterm_test` for API tests and examples.
47. Table-driven subtests with `t.Run`. No assertion libraries.
48. Failure messages name the input and put got before want: `t.Errorf("Wrap(%q, %d) = %q; want %q", in, w, got, want)`.
49. Golden files update with `task update-snapshots` or, for one package, `go test ./some/pkg -update`. Both are ignored when `CI` is set. Read the golden diff before committing it.
50. Tests never read the wall clock and never sleep outside a `testing/synctest` bubble. Inside one, time is fake, so a sleep there costs nothing and is fine.

## PTerm deviations

Decided on purpose. Reviewers do not flag these.

- **D1.** Options are `With*` methods on value receivers that return a new value. No functional options, no exported config fields. Why: one chainable style everywhere, and configs stay immutable and safe to share (standard library precedent: `netip.Addr.WithZone`, `slog.Logger.With`).
- **D2.** `Render()` and the `Print*` methods return nothing; `WriteTo(w) (int64, error)` is the error path. Why: terminal write errors are rarely actionable, the same call `log` and `slog` made.
- **D3.** Package-level printer values like `pterm.Info`, the role tones like `pterm.ToneAccent`, and one default output exist. Why: zero-setup use, and a tone is a struct that is either a role or a fixed color, which Go cannot declare as a constant. The values are stateless and documented as constants, nothing assigns to them, the printer values resolve the default output at call time, and `pterm.New(w)` gives an isolated output.
- **D4.** `Fatal` ends the process, through a swappable exit function. Why: that is its documented purpose; nothing else in the library exits.

## Review checks

Run every check on every Go diff. The rules in parentheses hold the detail.

1. Java-style names: stutter (`TablePrinter`, `XManager`), `GetX`, `ToString`, `IFoo`, `-able`, receivers named `this` or `self`. (R1, R3, R5, R6, R8)
2. An interface declared next to its only implementation, or a constructor that returns an interface. (R19, R23)
3. Mixed value and pointer receivers on one type, a struct with a mutex copied by value, or a `With*` that writes into a slice or map it shares with the receiver. (R14 to R17)
4. `else` after an error return, or the happy path indented. (R33)
5. Error strings capitalized, punctuated or missing `pterm:`; errors matched by string; `_ =` without a reason. (R30 to R32)
6. `panic`, `os.Exit`, `log.Fatal` or `MustX` on runtime input in library code. (R9, R34)
7. Doc comments that do not start with the name, narrate parameters or describe the implementation. (R43)
8. Needless machinery: generics with one instantiation, functional options, wrapper layers, speculative interfaces. (R23, R39, D1)
9. Goroutines with no visible exit, an asynchronous API where a synchronous one would do, a context stored in a struct. (R36, R37)
10. Tests with assertion helpers, "expected X, got Y" order or no input in the message; in-band error values; `util` packages. (R12, R28, R47, R48)
11. Display width computed from bytes or runes instead of through `internal/layout`.
12. A printer that branches on the output mode (interactive or static, color level, glyph set) itself instead of leaving that to `internal/screen` and the styling layer.
13. A raw color or glyph literal in a printer instead of a theme tone or the glyph set.
14. Wall-clock time in tests, or a sleep outside a `testing/synctest` bubble. (R50)
