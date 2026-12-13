package main

import (
	"errors"
	"log/slog"
	"time"

	"github.com/pterm/pterm"
)

// logs shows the lines a program leaves while it works: status lines,
// log/slog records and a value dumped for debugging.
func logs(st *stage, o *order) error {
	st.title("Meanwhile, in the logs", "lines that say what happened")

	_ = st.play("Info, Success, Warning, Debug", "one line each", 52, 4, func() error {
		pterm.Info.WithHint("since 06:58").Println("Kitchen is open")
		st.p.wait(0.8)
		pterm.Success.Printf("Served order #%d\n", o.Number)
		st.p.wait(0.8)
		pterm.Warning.WithHint("0.4 l left").Println("Oat milk running low")
		st.p.wait(0.8)
		// Debug lines show because main switched them on, the way a
		// --verbose flag would.
		pterm.Debug.WithHint("ratio=1:16 water=94°C").Println("Recipe loaded")

		return nil
	}) // nothing in it fails

	_ = st.play("LogHandler", "log/slog, in the same look", 72, 4, func() error {
		// Usually this is slog.SetDefault(slog.New(...)) at the start of
		// main. The handler prints on the output's stderr, so it never
		// tears a spinner or a flow that runs at the same time.
		log := slog.New(pterm.NewLogHandler().WithMinLevel(slog.LevelDebug))

		log.Info("Order served", "order", o.Number, "cups", o.Cups)
		st.p.wait(0.8)
		log.Debug("Grinder idle", "after", 3*time.Second)
		st.p.wait(0.8)
		log.Error("Mug not found", "err", errors.New("mug \"world's best dev\" is in a meeting"))

		return nil
	}) // nothing in it fails

	// Inspect prints any value for debugging, with types and fields.
	return st.play("Inspect", "the order, as Go sees it", 56, 14, func() error {
		pterm.Inspect(*o)
		st.p.wait(2.5)

		return nil
	})
}
