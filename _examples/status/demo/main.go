// Command demo shows the ready-made status lines: info, success, warning
// and debug.
package main

import "github.com/pterm/pterm"

func main() {
	pterm.Info.WithHint("pid 4821").Println("Listening on :8080")
	pterm.Success.WithHint("1m 12s").Println("Deployed api to production")
	pterm.Warning.WithHint("api.acme.dev").Println("Certificate expires in 6 days")

	// Debug lines show on an output with debug switched on.
	verbose := pterm.Default().WithDebug(true)
	pterm.Debug.WithOutput(verbose).WithHint("key=build/3f9a2c1 age=41s").Println("Cache hit")

	pterm.Println()
	pterm.Success.Println("Deployed", pterm.Accent("api"), "to", pterm.Bold("production"), "with", pterm.Code("acme deploy"))
}
