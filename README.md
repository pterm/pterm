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

**[PTerm.sh](https://pterm.sh)** | **[Installation](#installation)** | **[Coding agents](#coding-agents)** | **[Printers](#printers)** | **[Testing](#testing)** | **[Migration](#migration-from-v012)** | **[Documentation](https://pkg.go.dev/github.com/pterm/pterm)** | **[Examples](_examples)** | **[Q&A](https://github.com/pterm/pterm/discussions/categories/q-a)**

---

</div>

## Installation

PTerm needs Go 1.27 or newer.

```sh
go get github.com/pterm/pterm
```

This program prints status lines. `WithHint` adds a remark after the text, and `Accent`, `Bold` and `Code` style a word inside a line:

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

## Coding agents

When a coding agent runs your program, PTerm detects it and prints plain lines without colors. A spinner or a progress bar prints one line at the start and one at the end, and nothing is redrawn. A prompt returns its default, or `ErrNotInteractive` if it has none, and never waits for a key. This is what an agent reads from [`_examples/progressbar/multiple`](_examples/progressbar/multiple), which shows three moving bars in a terminal:

```text
○ Pulling postgres:17
○ Pulling redis:8
○ Pulling acme/api:1.4.2
● Using the layer cache of the last build
✓ Pulled postgres:17  84.0 MB in 3.0s
✓ Pulled redis:8  43.0 MB in 4.0s
✓ Pulled acme/api:1.4.2  121.0 MB in 5.1s
✓ All images are up to date
```

For agents that write code with PTerm, there are [skills](skills). Install them into your project with:

```sh
npx skills add pterm/pterm
```

| Skill | Content |
| --- | --- |
| [`pterm`](skills/pterm/SKILL.md) | Printers, composition, output modes and common mistakes |
| [`pterm-testing`](skills/pterm-testing/SKILL.md) | Tests with `ptermtest` for code that prints with PTerm |
| [`pterm-theming`](skills/pterm-theming/SKILL.md) | Colors, themes, glyphs and environment variables |
| [`pterm-migrate-v0-13`](skills/pterm-migrate-v0-13/SKILL.md) | Migration from v0.12 to v0.13 |

The [page about coding agents](https://pterm.sh/docs/coding-agents/) describes the detection and the output in detail.

## Printers

These are the most common printers. [`_examples/`](_examples) has a folder for each printer, and [pkg.go.dev](https://pkg.go.dev/github.com/pterm/pterm) has the full API, with a table of printers by purpose at the top.

### Error messages

[`pterm.Error`](https://pkg.go.dev/github.com/pterm/pterm#Error) prints an error with its hint and the errors it wraps. [`ErrorWithHint`](https://pkg.go.dev/github.com/pterm/pterm#ErrorWithHint) adds a hint to an error value.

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

### Tables

[`NewTable`](https://pkg.go.dev/github.com/pterm/pterm#NewTable) takes rows of strings. `NewTableFromCSV` and `NewTableFromStructs` take a CSV file or a slice of structs. Columns of numbers are aligned right, and wide tables shrink to the width of the terminal.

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

### Key-value lists

[`NewKeyValue`](https://pkg.go.dev/github.com/pterm/pterm#NewKeyValue) prints keys and values in two columns. A value can have a hint, and a long value wraps inside its column.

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

### Trees and lists

[`NewTree`](https://pkg.go.dev/github.com/pterm/pterm#NewTree) prints nodes with branch lines. The same nodes print as a bullet list with [`NewListFromNodes`](https://pkg.go.dev/github.com/pterm/pterm#NewListFromNodes), and [`Definitions`](_examples/definitions/demo) prints help text for flags.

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

### Spinners

[`NewSpinner`](https://pkg.go.dev/github.com/pterm/pterm#NewSpinner) shows a spinner. `Run` shows it until your function returns, and `Start` returns a handle to update and end it. At the end, a status line with the elapsed time replaces the spinner.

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

### Progress bars

[`NewProgress`](https://pkg.go.dev/github.com/pterm/pterm#NewProgress) takes a text and a total. You can run several bars and spinners at once, from different goroutines. Other lines that you print with PTerm appear above them.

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

### Prompts

[`NewSelect`](https://pkg.go.dev/github.com/pterm/pterm#NewSelect) takes a slice of any type and returns the chosen element. Typing filters the list. [`NewConfirm`](_examples/confirm/demo), [`NewInput`](_examples/input/demo) and [`NewNumberInput`](_examples/numberinput/demo) ask for a yes or no, for text and for numbers. In a pipe, in CI and under a coding agent, a prompt returns its default or `ErrNotInteractive`.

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

### Multi-select

[`NewMultiSelect`](https://pkg.go.dev/github.com/pterm/pterm#NewMultiSelect) is a select with checkboxes. Space ticks an option, and `WithDefault` sets the options that are ticked at the start.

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

### Flows

[`NewFlow`](https://pkg.go.dev/github.com/pterm/pterm#NewFlow) groups the output of a longer command. Spinners, sections, warnings and prompts print next to a line on the left while the flow runs.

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

### Charts

[`NewBarChart`](https://pkg.go.dev/github.com/pterm/pterm#NewBarChart) scales the bars to the width of the terminal. There are also [sparklines](_examples/sparkline/demo), [meters](_examples/meter/demo), [pie charts](_examples/piechart/demo) and [heatmaps](_examples/heatmap/demo).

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

### Boxes, columns and stacks

You can put printers into other printers. A [`Box`](https://pkg.go.dev/github.com/pterm/pterm#NewBox) draws a border around its content, [`Columns`](_examples/columns/demo) print it side by side, and a [`Stack`](_examples/stack/demo) prints it from top to bottom. Pass the printer itself and not its `String()`, so that it can adapt to the width inside the box.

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

## Terminal support

PTerm detects the background, the colors, the character set and the width of the terminal. It supports 24-bit color, 256 colors, 16 colors and no color, and it uses ASCII on terminals without Unicode. This is [`_examples/callout/demo`](_examples/callout/demo) in six terminals:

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

In a pipe the output is plain text without escape sequences. In a pipe, in CI and under a coding agent it is also static, as shown in [Coding agents](#coding-agents).

Users of your program can change the look with environment variables. `PTERM_THEME` is `dark`, `light` or `ansi`, `PTERM_THEME_ACCENT=#4fd6c8` sets the color of one tone, and `PTERM_GLYPHS=ascii` turns Unicode off. `NO_COLOR` and `FORCE_COLOR` work too. In code, a theme sets the colors of all printers:

```go
brand := pterm.ThemeAuto().WithColor(pterm.TonePrimary, color.Hex(0xFF5C8A))
pterm.SetDefault(pterm.Default().WithTheme(brand))
```

The [package documentation](https://pkg.go.dev/github.com/pterm/pterm#hdr-Environment_variables) lists all variables and their order. For themes, tones and glyphs, see [Theming](https://pterm.sh/docs/theming/).

## Testing

[`ptermtest`](https://pkg.go.dev/github.com/pterm/pterm/ptermtest) creates a terminal in memory for a test. Its size, colors and glyphs are fixed, so the result is the same on every machine. This test answers a prompt with scripted keys:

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

[Testing](https://pterm.sh/docs/testing/) also describes tests for spinners and progress bars.

## Migration from v0.12

v0.13 is a rewrite with a new API and no compatibility layer. The import path is still `github.com/pterm/pterm`.

[`MIGRATION.md`](MIGRATION.md) lists the steps, the new name of every printer, option and color, and what was dropped. It also has a prompt for a coding agent that does the migration. The last release of v0.12 is [`v0.12.85`](https://github.com/pterm/pterm/tree/v0.12.85).

## Contributing

Bug reports, ideas and pull requests are welcome. Read [`CONTRIBUTING.md`](CONTRIBUTING.md) first. For questions, use [GitHub Discussions](https://github.com/pterm/pterm/discussions).

## License and credits

PTerm is released under the [MIT license](LICENSE). It is made by [Marvin Wendt](https://github.com/MarvinJWendt) and [its contributors](https://github.com/pterm/pterm/graphs/contributors), with colors, keyboard input and cursor control from [atomicgo.dev](https://atomicgo.dev). The website is [pterm.sh](https://pterm.sh).
