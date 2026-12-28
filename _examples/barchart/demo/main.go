// Command demo shows a bar chart: the requests per minute that each region
// of a service handled.
package main

import "github.com/pterm/pterm"

func main() {
	// A point takes the tone of the theme unless it sets one; here the
	// region that runs hot stands out.
	pterm.NewBarChart([]pterm.DataPoint{
		{Label: "eu-central-1", Value: 1284},
		{Label: "us-east-1", Value: 842},
		{Label: "ap-south-1", Value: 366, Tone: pterm.ToneWarning},
		{Label: "sa-east-1", Value: 58},
	}).Render()
}
