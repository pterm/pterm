# Contributing to PTerm

This guide is for changes to PTerm itself. To report a bug or propose a feature, open an [issue](https://github.com/pterm/pterm/issues). For questions, use [GitHub Discussions](https://github.com/pterm/pterm/discussions) or the [Discord server](https://discord.gg/vE2dNkfAmF).

## Before you start

Open an issue before you write a larger change, or comment on the one that exists. A pull request without an issue may be closed. Discuss a new printer or a new option before you build it, because the exported API is small on purpose.

A typo, a wrong doc comment or a failing example needs no issue.

## Set up

You need Go 1.27 or newer and [Task](https://taskfile.dev). The tasks install the linter at the version in `.golangci-lint-version` themselves.

| Command | What it does |
|---|---|
| `task test` | Runs all tests with the race detector |
| `task lint` | Runs `golangci-lint` with the set in `.golangci.yml` |
| `task fmt` | Formats the code and applies the lint fixes |
| `task examples` | Builds every program under `_examples/` and runs the ones that need no keys |
| `task examples-readme` | Renders the examples into a clone of [pterm/assets](https://github.com/pterm/assets) and writes their README files; names after `--`, such as `table/demo`, limit it. `task examples-readme-check` finds outdated ones |
| `task update-snapshots` | Rewrites the golden files from the current output |
| `task screenshots` | Renders the examples to images, for the before and after of a change to the look |
| `task skills` | Checks the agent skills and compiles their Go blocks and those of `MIGRATION.md` and the website docs |
| `task migration` | Copies the tables of the `pterm-migrate-v0-13` skill into `MIGRATION.md`. `task migration-check` finds outdated ones |
| `task website:dev` | Starts the dev server of pterm.sh, see the Website section of `AGENTS.md` |

`task --list` shows the rest.

## Where the rules are

The rules for code in this repository are written down once, in files that people and coding agents both read:

- [`AGENTS.md`](AGENTS.md) describes the API shape, the layout of the repository and the rules every change follows.
- [`.agents/skills/`](.agents/skills) holds one guide per kind of work. Read the one that fits before you start:

| Guide | Read it before you |
|---|---|
| [`go-style`](.agents/skills/go-style/SKILL.md) | write or review any Go code |
| [`add-printer`](.agents/skills/add-printer/SKILL.md) | add a printer or a component type |
| [`change-printer-look`](.agents/skills/change-printer-look/SKILL.md) | change what a printer prints: colors, glyphs, spacing, wording |
| [`writing-examples`](.agents/skills/writing-examples/SKILL.md) | write a program under `_examples/` or a godoc example |
| [`internal-tests`](.agents/skills/internal-tests/SKILL.md) | write or fix a test, a golden file or a fuzz target |

A coding agent that works in this repository loads these guides by itself. If you use one, review its work as you would review your own.

## What a change needs

- **Tests.** A fix comes with a test that fails without it. A printer is tested in every output mode through golden files. `internal-tests` says how.
- **Golden files you have read.** When `task update-snapshots` changes a golden file, read the diff. Commit only the changes you meant to make.
- **An example.** Each printer has a godoc example and a program under `_examples/`. A new option gets its own example when it changes what a reader sees.
- **Screenshots**, when the look changes. Put the before and the after into the pull request. `change-printer-look` gives the commands.
- **No new dependency.** The dependency set is fixed in `AGENTS.md`. Ask in the issue first if you think a change needs one.
- **A stable API.** PTerm is a library, and programs break when an exported name changes. Say in the pull request why a breaking change is needed.

The library never panics and never calls `os.Exit`. The one exception is `Fatal`.

## Commits and pull requests

1. Write [Conventional Commits](https://www.conventionalcommits.org): `feat(table): ...`, `fix(spinner): ...`, `docs(examples): ...`. The types and scopes are in `conventionalcommit.json`. One commit holds one logical change, and every commit builds and passes the tests.
2. Run `task fmt`, `task lint`, `task test` and `task examples`.
3. Open the pull request against `main` and link the issue with `Fixes #123`.
4. When a review asks for a change, amend the commit the change belongs to and push again. The history of a pull request stays free of "fix review" commits.

CI runs the tests on Linux, macOS and Windows. A change that touches terminal handling often passes on one system and fails on another, so read all three results.
