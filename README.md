<div align="center">

# 💻 PTerm | Pretty Terminal Printer

A modern Go framework to make beautiful CLIs

<p>
<a href="https://github.com/pterm/pterm/releases"><img src="https://img.shields.io/github/v/release/pterm/pterm?style=flat-square" alt="Latest release"></a>
<a href="https://github.com/pterm/pterm/stargazers"><img src="https://img.shields.io/github/stars/pterm/pterm.svg?style=flat-square" alt="Stars"></a>
<a href="https://github.com/pterm/pterm/fork"><img src="https://img.shields.io/github/forks/pterm/pterm.svg?style=flat-square" alt="Forks"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square" alt="License: MIT"></a>
<a href="https://codecov.io/gh/pterm/pterm"><img src="https://img.shields.io/codecov/c/gh/pterm/pterm?color=magenta&logo=codecov&style=flat-square" alt="Test coverage"></a>
<a href="https://github.com/pterm/pterm/actions/workflows/ci.yml"><img src="https://img.shields.io/badge/Unit_Tests-6061-magenta?style=flat-square" alt="Unit tests"></a>
<br>
<a href="https://github.com/pterm/pterm/releases"><img src="https://img.shields.io/badge/platform-windows%20%7C%20macos%20%7C%20linux-informational?style=for-the-badge" alt="Platform: Windows, macOS, Linux"></a>
<a href="https://x.com/MarvinJWendt"><img src="https://img.shields.io/badge/Twitter-%40MarvinJWendt-1DA1F2?logo=twitter&style=for-the-badge" alt="Twitter: @MarvinJWendt"></a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/demo.dark.gif">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/demo.light.gif" alt="A command-line tool built with PTerm takes a coffee order through prompts, brews it with spinners and progress bars, prints a receipt, a live dashboard and charts" width="100%">
</picture>

<sub>Every line in this recording comes from PTerm. The program is <a href="_examples/demo/demo"><code>_examples/demo/demo</code></a>.</sub>

---

**[PTerm.sh](https://pterm.sh)** | **[Installation](#installation)** | **[Printers](#what-you-can-print)** | **[Testing](#test-what-your-cli-prints)** | **[AI Skills](#skills-for-ai-agents)** | **[Migration](#coming-from-v012)** | **[Documentation](https://pkg.go.dev/github.com/pterm/pterm)** | **[Examples](_examples)** | **[Q&A](https://github.com/pterm/pterm/discussions/categories/q-a)**

---

</div>

## Installation

PTerm needs Go 1.27 or newer.

```sh
go get github.com/pterm/pterm
```

> [!IMPORTANT]
> PTerm v0.13 is in development, and this page describes it. `go get github.com/pterm/pterm` still installs v0.12, which has a different API. To try v0.13, install it from the `next` branch:
>
> ```sh
> go get github.com/pterm/pterm@next
> ```

Your first program prints a few status lines. A hint follows each line in a quieter tone, and the helpers `Accent`, `Bold` and `Code` style words inside a line:

```go
package main

import "github.com/pterm/pterm"

func main() {
	pterm.Info.WithHint("pid 4821").Println("Listening on :8080")
	pterm.Success.WithHint("1m 12s").Println("Deployed api to production")
	pterm.Warning.WithHint("api.acme.dev").Println("Certificate expires in 6 days")

	// Debug lines show on an output with debug switched on.
	verbose := pterm.Default().WithDebug(true)
	pterm.Debug.WithOutput(verbose).
		WithHint("key=build/3f9a2c1 age=41s").
		Println("Cache hit")

	pterm.Println()
	pterm.Success.Println(
		"Deployed", pterm.Accent("api"), "to", pterm.Bold("production"),
		"with", pterm.Code("acme deploy"),
	)
}
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/status-demo.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/status-demo.light.png" alt="Four status lines with their marks and hints, then a success line with styled words" width="100%">
</picture>

<sub>Program: <a href="_examples/status/demo"><code>_examples/status/demo</code></a></sub>

## What you can print

Each part below is one thing a command-line tool needs to do, with the smallest code for it and what that code prints. The programs are in [`_examples/`](_examples), one folder per printer, and the full API is on [pkg.go.dev](https://pkg.go.dev/github.com/pterm/pterm). The package documentation starts with a table that finds the printer for a need.

### Say what went wrong

[`pterm.Error`](https://pkg.go.dev/github.com/pterm/pterm#Error) prints an error as a block with its hint and the errors it wraps. [`ErrorWithHint`](https://pkg.go.dev/github.com/pterm/pterm#ErrorWithHint) attaches the hint where the cause is known.

```go
_, err := os.Open("/etc/acme/config.yaml")
if err != nil {
	err = fmt.Errorf("could not read config.yaml: %w", err)
	pterm.Error.
		WithHint("Run acme doctor to see where acme looks for it").
		Println(err)
}

pterm.Println()

err = pterm.ErrorWithHint(
	errors.New("port 8080 is already in use"),
	"Stop the other process or pass --port",
)
pterm.Error.WithTitle("Could not start").Println(err)

pterm.Println()

pterm.Warning.Println(
	"Disk almost full\n/var is at 96%. Builds start to fail when it runs out of space.",
)
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/status-error.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/status-error.light.png" alt="Two error blocks with a hint and their causes, and a warning block" width="100%">
</picture>

<sub>Program: <a href="_examples/status/error"><code>_examples/status/error</code></a></sub>

### Show a table

[`NewTable`](https://pkg.go.dev/github.com/pterm/pterm#NewTable) takes rows of strings, and `NewTableFromCSV` and `NewTableFromStructs` read the rows from a CSV file or a slice of structs. A column of numbers aligns right by itself, and a table that is too wide for the terminal shrinks its columns.

```go
running, degraded, stopped := pterm.ToneSuccess.Sprint("running"),
	pterm.ToneWarning.Sprint("degraded"), pterm.Faint("stopped")

pterm.NewTable([][]string{
	{"Name", "Status", "Region", "Replicas", "CPU", "Age"},
	{"api", running, "eu-central-1", "5", "41%", "4d"},
	{"worker", running, "eu-central-1", "3", "67%", "4d"},
	{"scheduler", degraded, "eu-west-1", "1", "93%", "12h"},
	{"billing", stopped, "us-east-1", "0", "0%", "31d"},
}).WithHeader(true).Render()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/table-demo.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/table-demo.light.png" alt="A table of four services with a header row and a right-aligned number column" width="100%">
</picture>

<sub>Program: <a href="_examples/table/demo"><code>_examples/table/demo</code></a></sub>

### Describe one thing

[`NewKeyValue`](https://pkg.go.dev/github.com/pterm/pterm#NewKeyValue) lines up the properties of one thing. A value can carry a hint, and a long value wraps under its own column.

```go
pterm.NewKeyValue([]pterm.Pair{
	{Key: "Version", Value: pterm.Accent("1.4.2"), Hint: "released 2 hours ago"},
	{Key: "Commit", Value: "3f9a2c1"},
	{Key: "Image", Value: "ghcr.io/acme/api:1.4.2"},
	{Key: "Region", Value: "eu-central-1"},
	{Key: "Replicas", Value: 5, Hint: "3 minimum"},
	{Key: "Uptime", Value: 102 * time.Hour},
	// ...
}).Render()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/keyvalue-demo.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/keyvalue-demo.light.png" alt="Seven aligned keys and values, one with a hint and one wrapped over two lines" width="100%">
</picture>

<sub>Excerpt of <a href="_examples/keyvalue/demo"><code>_examples/keyvalue/demo</code></a>, which adds the long note</sub>

### Show a hierarchy

[`NewTree`](https://pkg.go.dev/github.com/pterm/pterm#NewTree) draws nodes with branch lines. The same nodes make a bullet list with [`NewListFromNodes`](https://pkg.go.dev/github.com/pterm/pterm#NewListFromNodes), and [`Definitions`](_examples/definitions/demo) prints help text for flags.

```go
pterm.NewTree([]pterm.Node{{
	Text: "api",
	Children: []pterm.Node{
		{Text: "cmd", Children: []pterm.Node{{Text: "server", Hint: "main package"}}},
		{Text: "internal", Children: []pterm.Node{
			{Text: "http", Hint: "handlers and middleware"},
			{Text: "store", Hint: "postgres access"},
		}},
		{Text: "go.mod"},
		{Text: "README.md"},
	},
}}).Render()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/tree-demo.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/tree-demo.light.png" alt="A directory tree with branch lines and faint hints" width="100%">
</picture>

<sub>Program: <a href="_examples/tree/demo"><code>_examples/tree/demo</code></a></sub>

### Show that work is going on

[`NewSpinner`](https://pkg.go.dev/github.com/pterm/pterm#NewSpinner) runs while a function runs, or gives you a handle to update and end. When it ends, it collapses into one status line with the time it took.

```go
err := pterm.NewSpinner("Installing dependencies").
	WithSuccessText("Installed 214 packages").
	Run(func() error {
		time.Sleep(time.Second)

		return nil
	})
if err != nil {
	return
}

connect := pterm.NewSpinner("Connecting").Start()

time.Sleep(time.Second)
connect.Update("Authenticating")
connect.SetHint("token from keychain")
time.Sleep(time.Second)
connect.Success("Connected to ", pterm.Accent("eu-west-1"))
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/spinner-demo.dark.gif">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/spinner-demo.light.gif" alt="Spinners that end as success, failure and warning lines" width="100%">
</picture>

<sub>Excerpt of <a href="_examples/spinner/demo"><code>_examples/spinner/demo</code></a>, which also shows a failure and a warning</sub>

### Run several tasks at once

Start several spinners or [progress bars](https://pkg.go.dev/github.com/pterm/pterm#NewProgress) from different goroutines. They stack in the order they started, and what you print meanwhile appears above them.

```go
for _, image := range images {
	pull := pterm.NewProgress("Pulling "+image.name, image.size).
		WithBytes(true).
		WithSuccessText("Pulled " + image.name).
		Start()

	wg.Go(func() {
		for pulled := int64(0); pulled < image.size; pulled += image.rate {
			time.Sleep(100 * time.Millisecond)
			pull.Add(image.rate)
		}

		pull.Success()
	})
}
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/progressbar-multiple.dark.gif">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/progressbar-multiple.light.gif" alt="Three progress bars that pull container images at the same time" width="100%">
</picture>

<sub>Excerpt of <a href="_examples/progressbar/multiple"><code>_examples/progressbar/multiple</code></a></sub>

### Ask a question

[`NewSelect`](https://pkg.go.dev/github.com/pterm/pterm#NewSelect) returns your own value, not a string, and typing filters the list. [`NewConfirm`](_examples/confirm/demo), [`NewInput`](_examples/input/demo) and [`NewNumberInput`](_examples/numberinput/demo) ask for yes or no, text and numbers. Where nobody can answer, in a pipe, in CI or under an AI agent, a prompt returns its default instead of waiting.

```go
r, err := pterm.NewSelect("Which region?", regions).
	WithOptionLabel(func(r region) string { return r.ID }).
	WithOptionHint(func(r region) string { return r.City }).
	WithOptionDetail(func(r region) string { return r.Clusters }).
	WithOptionDisabled(func(r region) bool { return r.Down }).
	WithDefault(regions[0]).
	Show()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/select-demo.dark.gif">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/select-demo.light.gif" alt="A select prompt of five regions, filtered by typing ap" width="100%">
</picture>

<sub>Excerpt of <a href="_examples/select/demo"><code>_examples/select/demo</code></a></sub>

### Let the user pick several

[`NewMultiSelect`](https://pkg.go.dev/github.com/pterm/pterm#NewMultiSelect) works like a select with checkboxes. Space ticks an option, and the default ticks the options you pass to it.

```go
picked, err := pterm.NewMultiSelect("Which caches should be cleaned?", caches).
	WithOptionLabel(func(c cache) string { return c.Name }).
	WithOptionHint(func(c cache) string { return c.Path }).
	WithOptionDetail(func(c cache) string { return c.Size }).
	WithOptionDisabled(func(c cache) bool { return c.ReadOnly }).
	WithDefault(caches[:2]).
	Show()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/multiselect-demo.dark.gif">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/multiselect-demo.light.gif" alt="A multi select prompt of caches with two options ticked" width="100%">
</picture>

<sub>Excerpt of <a href="_examples/multiselect/demo"><code>_examples/multiselect/demo</code></a></sub>

### Frame a whole command

[`NewFlow`](https://pkg.go.dev/github.com/pterm/pterm#NewFlow) puts a run of your program on one rail. Everything you print while it runs joins the rail: spinners, sections, warnings and prompts, with no change to the code that prints them.

```go
flow := pterm.NewFlow("Deploy api").
	WithHint("production, eu-central-1").
	WithSuccessText("Deployed api 1.4.2")

err := flow.Run(func() error {
	err := pterm.NewSpinner("Building image").
		WithSuccessText("Built image").
		Run(func() error {
			time.Sleep(1800 * time.Millisecond)

			return nil
		})
	if err != nil {
		return err
	}

	// ...

	return nil
})
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/flow-demo.dark.gif">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/flow-demo.light.gif" alt="A deploy flow on one rail: steps, a plan table, a warning, a question and the rollout" width="100%">
</picture>

<sub>Excerpt of <a href="_examples/flow/demo"><code>_examples/flow/demo</code></a></sub>

### Draw a chart

[`NewBarChart`](https://pkg.go.dev/github.com/pterm/pterm#NewBarChart) scales the bars to the room it has. [Sparklines](_examples/sparkline/demo), [meters](_examples/meter/demo), [pie charts](_examples/piechart/demo) and [heatmaps](_examples/heatmap/demo) take their data the same way.

```go
pterm.NewBarChart([]pterm.DataPoint{
	{Label: "eu-central-1", Value: 1284},
	{Label: "us-east-1", Value: 842},
	{Label: "ap-south-1", Value: 366, Tone: pterm.ToneWarning},
	{Label: "sa-east-1", Value: 58},
}).Render()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/barchart-demo.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/barchart-demo.light.png" alt="A horizontal bar chart of requests per region, one bar in the warning color" width="100%">
</picture>

<sub>Program: <a href="_examples/barchart/demo"><code>_examples/barchart/demo</code></a></sub>

### Compose a screen

Every printer is a [`Viewer`](https://pkg.go.dev/github.com/pterm/pterm#Viewer), so it fits into another. A [`Box`](https://pkg.go.dev/github.com/pterm/pterm#NewBox) frames it, [`Columns`](_examples/columns/demo) set printers side by side, and a [`Stack`](_examples/stack/demo) groups them. Pass the printer, not its string, and the inner printer lays itself out for the room inside the frame.

```go
pterm.NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2").Render()
pterm.Println()

services := pterm.NewTable([][]string{
	{"Service", "State", "Replicas"},
	{"api", pterm.ToneSuccess.Sprint("running"), "5"},
	{"worker", pterm.ToneSuccess.Sprint("running"), "3"},
	{"scheduler", pterm.ToneWarning.Sprint("degraded"), "1"},
}).WithHeader(true)

pterm.NewBox(services).WithTitle("Services").WithFooter("3 services").Render()
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/box-demo.dark.png">
  <img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/box-demo.light.png" alt="A box with a title, and a box that holds a table with a title and a footer" width="100%">
</picture>

<sub>Program: <a href="_examples/box/demo"><code>_examples/box/demo</code></a></sub>

## One program, every terminal

PTerm detects where it prints and adapts the same output. It picks colors that fit a dark or a light background and falls back from 24-bit color to 256, 16 or none. It draws ASCII where Unicode glyphs would break, and it wraps and shrinks to the width it has. Here is [`_examples/callout/demo`](_examples/callout/demo), unchanged, in six terminals:

<table>
<tr>
<td width="50%"><img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/modes-dark.png" alt="The callout example on a dark terminal with 24-bit color" width="100%"><br><sub>Dark terminal, 24-bit color</sub></td>
<td width="50%"><img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/modes-light.png" alt="The callout example on a light terminal with 24-bit color" width="100%"><br><sub>Light terminal, 24-bit color</sub></td>
</tr>
<tr>
<td><img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/modes-16color.png" alt="The callout example with 16 colors" width="100%"><br><sub>16 colors</sub></td>
<td><img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/modes-nocolor.png" alt="The callout example without color" width="100%"><br><sub>No color, with <code>NO_COLOR</code> set</sub></td>
</tr>
<tr>
<td valign="top"><img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/modes-ascii.png" alt="The callout example in ASCII" width="100%"><br><sub>ASCII glyphs, no color</sub></td>
<td valign="top"><img src="https://raw.githubusercontent.com/pterm/assets/main/v0.13/readme/modes-narrow.png" alt="The callout example wrapped to 28 columns" width="70%"><br><sub>28 columns</sub></td>
</tr>
</table>

In a pipe the output is plain text without escape sequences. In CI and under an AI coding agent it is static: nothing animates, and a prompt answers with its default instead of waiting. This is the spinner example from above, run with `> out.txt 2>&1`:

```text
○ Installing dependencies
✓ Installed 214 packages  2.2s
○ Connecting
✓ Connected to eu-west-1  token from keychain, 2.4s
○ Running the migrations
✗ Migration 0042 failed  1.4s
┃ ✗ Error
┃ relation "orders" does not exist
○ Compiling
▲ Compiled with 2 warnings  1.1s
○ Watching for changes
○ Watching for changes  stopped after 1.3s
```

The person at the terminal has the last word on the look. `PTERM_THEME` picks `dark`, `light` or `ansi`, `PTERM_THEME_ACCENT=#4fd6c8` recolors one tone, `PTERM_GLYPHS=ascii` switches to ASCII, and `NO_COLOR` and `FORCE_COLOR` work as everywhere else. In code, a theme changes the colors of every printer at once:

```go
brand := pterm.ThemeAuto().WithColor(pterm.TonePrimary, color.Hex(0xFF5C8A))
pterm.SetDefault(pterm.Default().WithTheme(brand))
```

The [package documentation](https://pkg.go.dev/github.com/pterm/pterm#hdr-Environment_variables) lists every variable and which one wins, and the [`pterm-theming`](skills/pterm-theming/SKILL.md) skill covers themes, tones and glyphs.

## Test what your CLI prints

[`ptermtest`](https://pkg.go.dev/github.com/pterm/pterm/ptermtest) gives a test a terminal in memory. Its size, colors and glyphs are pinned, so the screen is the same on every machine, and scripted keys answer prompts:

```go
func TestSetup(t *testing.T) {
	term := ptermtest.NewInteractive(t)
	term.Type("acme")
	term.Press("enter")

	name, err := pterm.NewInput("Project name").WithOutput(term.Output()).Show()
	if err != nil || name != "acme" {
		t.Errorf("Show() = %q, %v; want acme, nil", name, err)
	}

	if got, want := term.Screen(), "✓ Project name  acme"; got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}
```

The [`pterm-testing`](skills/pterm-testing/SKILL.md) skill covers live printers under a fake clock and golden files.

## Skills for AI agents

PTerm ships [agent skills](skills) that teach a coding agent the v0.13 API, so it picks the right printer and avoids the common mistakes. Install them into your project with:

```sh
npx skills add pterm/pterm
```

| Skill | Use it to |
| --- | --- |
| [`pterm`](skills/pterm/SKILL.md) | Pick the printer for a task, compose output and handle output modes |
| [`pterm-testing`](skills/pterm-testing/SKILL.md) | Test code that prints with PTerm, using `ptermtest` |
| [`pterm-theming`](skills/pterm-theming/SKILL.md) | Set brand colors, themes, glyphs and the environment variables |
| [`pterm-migrate-v0-13`](skills/pterm-migrate-v0-13/SKILL.md) | Move a program from v0.12 to v0.13 |

## Coming from v0.12

v0.13 is a rewrite with a new API and no compatibility layer. Printers are values that you configure with `With` methods and print with `Render`, colors are theme roles instead of constants, and the output adapts to the terminal by itself. The import path stays `github.com/pterm/pterm`.

The [`pterm-migrate-v0-13`](skills/pterm-migrate-v0-13/SKILL.md) skill maps every old printer, option and color to its replacement, so an agent can do the move for you. v0.12 stays available at its last release, [`v0.12.85`](https://github.com/pterm/pterm/tree/v0.12.85).

## Contributing

Bug reports, ideas and pull requests are welcome. Read [`CONTRIBUTING.md`](CONTRIBUTING.md) before you open a pull request. For questions, use [GitHub Discussions](https://github.com/pterm/pterm/discussions).

## License and credits

PTerm is released under the [MIT license](LICENSE). It is made by [Marvin Wendt](https://github.com/MarvinJWendt) and [its contributors](https://github.com/pterm/pterm/graphs/contributors), with colors, keyboard input and cursor control from [atomicgo.dev](https://atomicgo.dev). The website is [pterm.sh](https://pterm.sh).
