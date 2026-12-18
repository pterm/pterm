package screen

import (
	"fmt"
	"regexp"
	"testing"
	"testing/synctest"
)

// taskbarStates returns the OSC 9;4 states the terminal got, in order.
func (v *vt) taskbarStates() []string {
	v.mu.Lock()
	defer v.mu.Unlock()

	var states []string

	for _, w := range v.writes {
		for _, m := range progressPattern.FindAllStringSubmatch(string(w), -1) {
			states = append(states, m[1])
		}
	}

	return states
}

var progressPattern = regexp.MustCompile("\x1b]9;4;([0-9;]+)\x1b\\\\")

// TestSetProgress shows the progress of the youngest region that has one,
// and takes it away with the last.
func TestSetProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 8)
		w := NewWriter(v, v.config())

		first := w.Open(Options{})
		first.Set(Text("first"))
		first.SetProgress(50)
		synctest.Sleep(DefaultFrameInterval)

		second := w.Open(Options{})
		second.Set(Text("second"))
		second.SetProgress(20)
		synctest.Sleep(DefaultFrameInterval)

		// The young region ends and the progress of the old one shows
		// again, before it changes.
		second.Finish(Text("second done"))
		synctest.Sleep(DefaultFrameInterval)

		first.SetProgress(-1)
		synctest.Sleep(DefaultFrameInterval)

		first.Finish(Text("first done"))

		got := fmt.Sprint(v.taskbarStates())
		if want := "[1;50 1;20 1;50 3;0 0;0]"; got != want {
			t.Errorf("taskbar states = %s; want %s", got, want)
		}
	})
}

// TestSetProgressRestore takes the progress away when the program
// restores the terminal.
func TestSetProgressRestore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Set(Text("bar"))
		r.SetProgress(33)
		synctest.Sleep(DefaultFrameInterval)

		Restore()

		got := fmt.Sprint(v.taskbarStates())
		if want := "[1;33 0;0]"; got != want {
			t.Errorf("taskbar states = %s; want %s", got, want)
		}
	})
}

// TestSetProgressStatic writes nothing for a static region.
func TestSetProgressStatic(t *testing.T) {
	var b safeBuffer

	w := NewWriter(&b, Config{})

	r := w.Open(Options{})
	r.SetProgress(50)
	r.Finish(Text("done"))

	if got, want := b.String(), "done\n"; got != want {
		t.Errorf("static output = %q; want %q", got, want)
	}
}
