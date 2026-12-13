package screen

import (
	"os"
	"os/signal"
	"testing"

	"github.com/pterm/pterm/internal/vttest"
)

func TestMain(m *testing.M) {
	// The first signal.Notify of a process starts a runtime goroutine. That
	// must happen here: started inside a synctest bubble it brings the
	// process down with "select on synctest channel from outside bubble".
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	signal.Stop(ch)

	os.Exit(vttest.VerifyNoLeaks(m))
}
