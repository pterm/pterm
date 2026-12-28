// Command demo shows meters: how much of the CPU, the memory and the disk
// of a host is in use.
package main

import "github.com/pterm/pterm"

func main() {
	// A meter takes the used amount and the total; the hint says what the
	// percentage stands for. To line up labels of different lengths, make
	// the meters the values of a pterm.KeyValue instead.
	pterm.NewMeter(2.6, 8).WithLabel("CPU").WithHint("2.6 of 8 cores").Render()
	pterm.NewMeter(13, 16).WithLabel("RAM").WithHint("13.0 of 16 GB").Render()
	pterm.NewMeter(212, 512).WithLabel("SSD").WithHint("212 of 512 GB").Render()
}
