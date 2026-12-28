// Command nested shows content inside a flow: blocks behind the rail, a
// list that keeps its levels, a box, and a flow inside the flow.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// No step here can fail, so Run has no error to report.
	_ = pterm.NewFlow("Release acme 1.4.2").
		WithSuccessText("Released acme 1.4.2").
		Run(func() error {
			pterm.Success.WithHint("v1.4.2").Println("Tagged the release")

			pterm.NewSection("Changes", pterm.NewListFromIndented(
				"Faster builds\n"+
					"  layer cache for the image\n"+
					"  parallel tests\n"+
					"Orders table rewrite",
			)).Render()

			// A function that opens a flow of its own works inside another
			// flow: its rail stands behind the outer one.
			for _, pkg := range []string{"api", "worker"} {
				_ = pterm.NewFlow("Publish " + pkg).
					WithSuccessText("Published " + pkg).
					Run(func() error {
						_ = pterm.NewSpinner("Uploading " + pkg).
							WithSuccessText("Uploaded " + pkg).
							Run(func() error {
								time.Sleep(900 * time.Millisecond)

								return nil
							})

						pterm.Success.Println("Signed " + pkg)

						return nil
					})
			}

			// Content inside a container is the container's: the box joins
			// the rail, its lines stay inside the box.
			pterm.NewBox(
				pterm.NewKeyValue([]pterm.Pair{
					{Key: "Version", Value: "1.4.2"},
					{Key: "Packages", Value: 2},
					{Key: "Notes", Value: "github.com/acme/acme/releases/v1.4.2"},
				}),
			).WithTitle("Release").Render()

			return nil
		})
}
