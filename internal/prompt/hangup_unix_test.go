//go:build unix

package prompt

import (
	"context"
	"strings"
	"syscall"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

// SIGHUP ends a prompt through the screen, which restores its terminal.
func TestRunHangup(t *testing.T) {
	// A signal cannot reach a synctest bubble, so this test runs on real
	// time: the first view says that the prompt listens.
	vt := vttest.NewTerminal(t, 40, 5)
	f := &field{drawn: make(chan struct{})}

	// The screen handles SIGHUP like SIGINT. It passes the signal on
	// unless the writer says that the program handles it, as this test
	// does.
	cfg := config(vt, f)
	cfg.Writer = screen.NewWriter(vt, screen.Config{
		Live:      true,
		Size:      vt.Size,
		Rows:      layout.Ruler{}.Rows,
		Width:     layout.Ruler{}.Width,
		NoReraise: true,
	})

	done := make(chan Ending)

	go func() { done <- Run(context.Background(), cfg, f) }()

	<-f.drawn

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}

	if got := <-done; got != Interrupted {
		t.Errorf("Run after SIGHUP = %v; want %v", got, Interrupted)
	}

	if got := strings.TrimRight(vt.Screen(), "\n"); got != "▲ Name  interrupted" {
		t.Errorf("screen after SIGHUP:\n%s\nwant ▲ Name  interrupted", got)
	}

	if out := vt.Output(); !strings.HasSuffix(strings.TrimRight(out, "\n"), pasteOff) && !strings.Contains(out, pasteOff) {
		t.Errorf("bracketed paste still on after SIGHUP")
	}
}
