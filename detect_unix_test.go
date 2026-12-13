//go:build unix

package pterm

import (
	"os"
	"os/signal"
	"syscall"
	"testing"

	"atomicgo.dev/color"
)

func TestGuardSignalsHoldsASignal(t *testing.T) {
	for _, reraise := range []bool{true, false} {
		// The test has a handler of its own, so the signal does not end it,
		// and its channel tells when the signal has been delivered.
		seen := make(chan os.Signal, 1)

		signal.Notify(seen, syscall.SIGTERM)

		var (
			during []os.Signal
			raised []os.Signal
		)

		raise := func(sig os.Signal) { raised = append(raised, sig) }

		query := func() (color.Color, error) {
			if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}

			<-seen

			during = append(during, raised...)

			return color.Black, nil
		}

		if _, err := guardSignals(query, reraise, raise); err != nil {
			t.Errorf("guardSignals error = %v; want that of the query, nil", err)
		}

		signal.Stop(seen)

		if len(during) != 0 {
			t.Errorf("reraise %t: the signal was passed on during the query", reraise)
		}

		want := 0
		if reraise {
			want = 1
		}

		if len(raised) != want || (want == 1 && raised[0] != syscall.SIGTERM) {
			t.Errorf("reraise %t: raised %v after the query; want %d times SIGTERM", reraise, raised, want)
		}
	}
}
