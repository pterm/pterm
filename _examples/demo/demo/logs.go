package main

import (
	"errors"
	"log/slog"
	"time"

	"github.com/pterm/pterm"
)

// logs sends log/slog records through PTerm. The handler prints on the
// output's stderr, so it never tears a spinner or a flow that runs at the
// same time.
func logs(p player, o *order) error {
	pterm.Println()
	pterm.NewSection("Meanwhile, in the logs").WithHint("slog handler, Inspect").Render()

	// Usually this is slog.SetDefault(slog.New(...)) at the start of main.
	log := slog.New(pterm.NewLogHandler().WithMinLevel(slog.LevelDebug))

	log.Info("Order served", "order", o.Number, "cups", o.Cups, "for", o.Name)
	p.wait(0.4)
	log.Debug("Grinder idle", "after", 3*time.Second)
	p.wait(0.4)
	log.Warn("Oat milk running low", "left", "0.4 l")
	p.wait(0.4)
	log.Error("Mug not found", "err", errors.New("mug \"world's best dev\" is in a meeting"), "retry", "after lunch")
	p.wait(0.8)

	// Inspect prints any value for debugging, with types and fields.
	pterm.Inspect(*o)
	p.wait(1.8)

	return nil
}
