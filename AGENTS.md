# AGENTS.md

PTerm (`github.com/pterm/pterm`) is a Go library for terminal output: status lines, tables, trees, charts, spinners, progress bars and prompts. It is a library, so there is no `main` package and nothing to run.

## State of the repo

v0.13 is a clean-slate rewrite and it is in progress. The v0.12 code is deleted on this line of history; packages appear as the rewrite lands them. Describe and rely on what exists in the tree, and treat everything below about API and layout as the agreed target.

The last v0.12 release is `v0.12.85`. Read its code, tests and linked issues with `git show v0.12.85:<file>` to port behavior and edge cases.

## Rules for working on the rewrite

1. The rewrite collects on `feat/v0.13`. Each unit of work happens on its own `v013/<unit>` branch, which the orchestrator integrates. Nobody pushes to `main`.
2. History stays clean: one Conventional Commit per logical unit (one printer, one engine part), and every commit builds and passes tests. Rebase instead of merging. Fold review fixes into the commit they belong to; no "wip" or "fix review" commits.
3. Commits carry the maintainer's name only. No co-author or tool trailers.
4. Everything in the repository is English. No em dashes in comments or docs.
5. Go code follows the `go-style` skill, and reviewers run its review checks. Comments follow the `writing-comments` skill. Text a person sees (output, docs, examples) follows `frontend-design` for visual choices and `technical-writing` for prose.
6. Working documents stay out of the repository: plans, spec drafts, reports, and images of any kind. Reviewers reject a diff that contains them. The images of `README.md` and of the example README files live in the repository [pterm/assets](https://github.com/pterm/assets), so that a clone of PTerm stays small. `task readme` and `task examples-readme` render them into a clone of it next to this one.
7. The dependency set is fixed: `atomicgo.dev/color`, `atomicgo.dev/keyboard`, `atomicgo.dev/cursor`, `golang.org/x/term`, `golang.org/x/sys`, `github.com/clipperhouse/displaywidth`, and for `internal/vttest` only `charm.land/cvt` with the two packages its API hands out, `github.com/charmbracelet/ultraviolet` and `github.com/charmbracelet/x/ansi`. The screenshot helper in `scripts/screenshots` is its own module with its own dependencies. Anything else needs the orchestrator's approval.
8. The library never calls `os.Exit` and never panics. The one exception is `Fatal`.
9. Every printer change ships with tests, a godoc `Example`, an `_examples/` program, and before/after screenshots.
10. v0.12 is reference, not base. Port its behavior; design the structure fresh.

## API shape

Settled; the details come from the API spec of each unit.

- One root package, `pterm`, on Go 1.27, and one helper package for tests, `ptermtest`. No compatibility shims to v0.12.
- Types are short nouns (`Table`, `Spinner`, `Confirm`, `Select[T]`). Constructors take the required input and start with `New` (`NewTable(rows)`, `NewTableFromCSV(r)`).
- Config values are opaque. Options are `With*` methods on value receivers that return a new value. Boolean options take a `bool`, enum options a constant.
- Text printers are fmt-style package values: `pterm.Info.Println(...)`.
- `Render()` prints and returns nothing, `String()` returns the rendered text, `WriteTo(w) (int64, error)` is the path for write errors and other writers. Static printers have no `WithOutput`: `o.Println(v)` prints through another output.
- Composition goes through `type Viewer interface { View(c Canvas) string }`. The `Canvas` carries the width and the look of the output it renders for, and a nested view gets it passed on.
- Live printers: `Start()` returns a separate handle type with `Update`, `Success`, `Fail`, `Stop`; `Run(fn)` wraps start and stop. Prompts: `Show() (T, error)`. Every blocking call has a `Context` variant.
- Errors are sentinels (`ErrCanceled`, `ErrInterrupted`, `ErrNotInteractive`) checked with `errors.Is`.
- The only mutable package state is one default output (`pterm.Default()`, `pterm.SetDefault(o)`); `pterm.New(w)` makes an isolated one. The status values (`pterm.Info`) and the role tones (`pterm.ToneAccent`) are package variables that nothing assigns to. PTerm has no color constants: raw colors come from `atomicgo.dev/color`, styling goes through theme roles.

## Layout

The target layout. Directories appear as their units land.

```
/                 package pterm: about 12 family files, tests and godoc examples beside them
ptermtest/        public test helpers: a pinned output, named keys, screen assertions
internal/
  term/           per-writer capabilities: tty, size, env, agent detection, Windows
  layout/         display width, wrap, truncate, pad, align, ANSI-aware slicing, table layout
  screen/         live regions, redraw, cursor, signals, static fallback
  input/          key reading, line editor, scripted input
  prompt/         generic prompt loop
  fuzzy/          matcher for Select
  chart/          scaling math
  vttest/         test harness: virtual terminal, golden files (time comes from testing/synctest)
_examples/        one folder per printer, plus gallery and demo
skills/           public agent skills, installable by users
.agents/skills/   internal agent skills for working on this repo
scripts/          screenshots, animations, README generation, data for the website
website/          pterm.sh, built with Astro Starlight
```

During the printer fan-out every printer gets its own file to avoid conflicts; a later mechanical step groups them into the family files.

## Build, test, lint

Use the Taskfile:

- `task test`: `go test -race ./...` with `CGO_ENABLED=1`.
- `task lint`: `golangci-lint run` with the strict set in `.golangci.yml`.
- `task fmt`: `golangci-lint run --fix`, which also applies `gofmt` and `goimports`.

Golden files update with `task update-snapshots` (it sets `PTERM_UPDATE_GOLDEN=1`), or with `go test ./some/pkg -update` for one package that uses the test harness. Both are ignored when `CI` is set. Review the golden diff before committing it.

## Website

`website/` holds pterm.sh. `task website:dev` starts the dev server, `task website:build` builds the site as CI does, and `.github/workflows/website.yml` deploys it on a push to `main`.

Most of the site is generated by `website/scripts/generate.ts` into the ignored folder `website/.generated/`, so change the source and not the site:

- The output and the code of every example come from `_examples/`. The programs run in the virtual terminal of `scripts/screenshots`.
- The text of a printer page and its options come from the doc comments (`scripts/apidocs.go`), and the search words of the explorer from the table in `doc.go`.
- The colors come from `theme.go` and `scripts/screenshots/palette.go`. `website/src/lib/code-theme.ts` repeats some of them for the code blocks.
- The migration page is `MIGRATION.md`.

Two things stay manual. The install command is in `website/src/data/site.ts`, and a new example folder gets a title and a group in `website/src/data/printers.ts`; without an entry it appears under "More". Go blocks in `website/src/content/docs/` are compiled by `task skills`.

## Commits

Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`, `refactor:`, `test:`), with the types listed in `conventionalcommit.json`.

## Skills

Internal skills for working on this repo live in `.agents/skills/`; `.claude/skills` is a symlink to it. Each carries `metadata.internal: true`, so `npx skills add pterm/pterm` does not offer it to users. Write new internal skills with the `create-skill` skill.

- `go-style`: before writing or reviewing any Go code, tests and examples included.
- `add-printer`: when adding a printer or component type, or reviewing one.
- `change-printer-look`: when changing what a printer prints (colors, glyphs, spacing, wording, layout) or when golden files change.
- `writing-examples`: when writing a program under `_examples/` or a godoc `Example`.
- `internal-tests`: when writing, fixing or reviewing a test, a golden file or a fuzz target.

Public skills for programs that use PTerm live in `skills/`, named with the `pterm` prefix. `task skills` checks the frontmatter of both kinds, compiles every Go block in `skills/` and `MIGRATION.md` and checks that the example folders they name exist. Write into them only what a user cannot look up in the installed module: how parts fit together, and mistakes. For everything else point at `go doc` or at `_examples/`, which `go get` downloads in the version the program uses. `website/` is a module of its own and not part of that download. The tables of `MIGRATION.md` come from `skills/pterm-migrate-v0-13/SKILL.md`: change them there and run `task migration`. CI runs `task migration-check`.
