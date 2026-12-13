//go:build unix

package term

import (
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestWatchSizePTY(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want Size
	}{
		{"terminal size", nil, Size{100, 30}},
		{"PTERM_WIDTH", map[string]string{"PTERM_WIDTH": "50"}, Size{50, 30}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			master, slave := newPTY(t, 80, 24)

			w := WatchSize(slave, mapEnv(tt.env))
			defer w.Stop()

			if err := setPTYSize(master, 100, 30); err != nil {
				t.Fatal(err)
			}

			// The kernel signals only the foreground process group of a
			// controlling terminal, which the test pty is not.
			if err := unix.Kill(os.Getpid(), unix.SIGWINCH); err != nil {
				t.Fatal(err)
			}

			select {
			case got := <-w.C:
				if got != tt.want {
					t.Errorf("WatchSize(pty, %v).C after resize = %+v; want %+v", tt.env, got, tt.want)
				}

			case <-time.After(10 * time.Second):
				t.Fatalf("WatchSize(pty, %v).C got nothing after resize; want %+v", tt.env, tt.want)
			}
		})
	}
}
