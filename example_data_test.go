package pterm_test

import (
	"time"

	"github.com/pterm/pterm"
)

func ExampleKeyValue() {
	pterm.NewKeyValue([]pterm.Pair{
		{Key: "Version", Value: "0.13.0"},
		{Key: "Path", Value: "~/.config/app"},
		{Key: "Uptime", Value: 94 * time.Second, Hint: "since last boot"},
	}).Render()

	// Output:
	// Version   0.13.0
	// Path      ~/.config/app
	// Uptime    1m 34s  since last boot
}

func ExampleKeyValue_viewers() {
	// A value is a content operand: a chip, a meter or any other Viewer
	// renders in the value column, and other values print like fmt.Sprint.
	pterm.NewKeyValue([]pterm.Pair{
		{Key: "Status", Value: pterm.NewChip("healthy").WithTone(pterm.ToneSuccess)},
		{Key: "Replicas", Value: 5},
		{Key: "Disk", Value: pterm.NewMeter(2.1, 6.2)},
	}).Render()

	// Output:
	// Status     [healthy]
	// Replicas   5
	// Disk       ▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   34%
}

func ExampleNewKeyValueFromMap() {
	pterm.NewKeyValueFromMap(map[string]int{"warnings": 3, "errors": 0}).Render()

	// Output:
	// errors     0
	// warnings   3
}

func ExampleNewKeyValueFromStruct() {
	type build struct {
		Version string
		Commit  string `pterm:"Git commit"`
		GOOS    string `pterm:"OS"`
	}

	pterm.NewKeyValueFromStruct(build{Version: "0.13.0", Commit: "5aeb6e1", GOOS: "linux"}).Render()

	// Output:
	// Version      0.13.0
	// Git commit   5aeb6e1
	// OS           linux
}

func ExampleDefinitions() {
	pterm.NewDefinitions([]pterm.Pair{
		{Key: "--log <format>", Value: "How to report progress: pretty, json or off"},
		{Key: "-y, --yes", Value: "Answer every confirmation with yes"},
	}).Render()

	// Output:
	// --log <format>   How to report progress: pretty, json or off
	// -y, --yes        Answer every confirmation with yes
}

func ExampleTree() {
	pterm.NewTree([]pterm.Node{
		{Text: "doctor", Hint: "diagnostics"},
		{Text: "server", Hint: "manage servers", Children: []pterm.Node{
			{Text: "start"},
			{Text: "stop"},
		}},
	}).Render()

	// Output:
	// doctor  diagnostics
	// server  manage servers
	// ├─ start
	// └─ stop
}

func ExampleNewTreeFromIndented() {
	pterm.NewTreeFromIndented(`
src
  cmd
    main.go
  internal
README.md
`).Render()

	// Output:
	// src
	// ├─ cmd
	// │  └─ main.go
	// └─ internal
	// README.md
}

func ExampleList() {
	pterm.NewList([]string{"Install the CLI", "Sign in", "Deploy"}).WithOrdered(true).Render()

	// Output:
	// 1. Install the CLI
	// 2. Sign in
	// 3. Deploy
}

func ExampleNewListFromNodes() {
	pterm.NewListFromNodes([]pterm.Node{
		{Text: "Fruit", Children: []pterm.Node{{Text: "Apple"}, {Text: "Pear"}}},
		{Text: "Bread"},
	}).Render()

	// Output:
	// • Fruit
	//   – Apple
	//   – Pear
	// • Bread
}

func ExampleNewListFromIndented() {
	pterm.NewListFromIndented(`
Build
	compile
	test
Deploy
	staging
	production
`).Render()

	// Output:
	// • Build
	//   – compile
	//   – test
	// • Deploy
	//   – staging
	//   – production
}

func ExampleList_WithBullet() {
	pterm.NewList([]string{"Pull the image", "Restart the service"}).WithBullet("→", "->").Render()

	// Output:
	// → Pull the image
	// → Restart the service
}

func ExampleChecklist() {
	pterm.NewChecklist([]pterm.CheckItem{
		{Text: "Lint", State: pterm.CheckDone, Hint: "2.1s"},
		{Text: "Test", State: pterm.CheckFailed, Hint: "2 of 86 failed"},
		{Text: "Publish", State: pterm.CheckRunning},
		{Text: "Deploy", Hint: "waiting for approval"}, // pending
		{Text: "Smoke tests", State: pterm.CheckSkipped},
	}).Render()

	// Output:
	// ✓ Lint  2.1s
	// ✗ Test  2 of 86 failed
	// ● Publish
	// ○ Deploy  waiting for approval
	// – Smoke tests
}

func ExampleInspect() {
	type user struct {
		Name  string
		Admin bool
	}

	pterm.Inspect(user{Name: "ada", Admin: true})              // key-value list
	pterm.Inspect([]user{{Name: "ada"}, {Name: "grace"}})      // table
	pterm.Inspect(map[string]int{"retries": 3, "timeout": 30}) // key-value list

	// Output:
	// Name    ada
	// Admin   true
	// NAME    ADMIN
	// ─────────────
	// ada     false
	// grace   false
	// retries   3
	// timeout   30
}

func ExampleInspect_nested() {
	type limits struct {
		CPU    string
		Memory string
	}

	type service struct {
		Name   string
		Limits limits
		Tags   []string
	}

	pterm.Inspect(service{Name: "api", Limits: limits{CPU: "2", Memory: "512 MB"}, Tags: []string{"web", "public"}})

	// Output:
	// service
	// ├─ Name   api
	// ├─ Limits
	// │  ├─ CPU      2
	// │  └─ Memory   512 MB
	// └─ Tags   [web public]
}
