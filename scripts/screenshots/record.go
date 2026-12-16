package main

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"charm.land/cvt"
)

const (
	// settleTime is how long the output has to pause before the screen counts
	// as a frame. A redraw can reach the terminal in several reads, and a
	// frame taken between two of them shows half of it.
	settleTime = 6 * time.Millisecond

	// maxFrameGap forces a frame while a program writes without a pause.
	maxFrameGap = 50 * time.Millisecond
)

// screencast is what the screen showed over time. A program redraws few
// distinct lines many times, so frames refer to lines by index.
type screencast struct {
	Cols   int      `json:"cols"`
	Rows   int      `json:"rows"`
	Lines  []string `json:"lines"`
	Frames []frame  `json:"frames"`
}

// frame is one state of the screen. Screen holds an index into the lines of
// the screencast for each row, down to the last row that is not blank.
type frame struct {
	At     int64   `json:"at"` // milliseconds since the start
	Screen []int   `json:"screen"`
	Cursor *[2]int `json:"cursor,omitempty"` // column and row, nil while hidden
}

// recorder takes the frames of one terminal. A nil recorder records nothing.
type recorder struct {
	term  *cvt.Emulator
	mu    *sync.Mutex // guards term and everything below
	start time.Time
	last  time.Time
	timer *time.Timer
	index map[string]int
	rec   screencast
}

func newRecorder(term *cvt.Emulator, mu *sync.Mutex) *recorder {
	r := &recorder{
		term: term, mu: mu, start: time.Now(), index: map[string]int{},
		rec: screencast{Cols: term.Width(), Rows: term.Height()},
	}

	// The timer runs only between a write and the end of the pause after it.
	r.timer = time.AfterFunc(time.Hour, func() {
		mu.Lock()
		defer mu.Unlock()

		r.snap()
	})

	return r
}

// wrote tells the recorder that the screen changed. The caller holds mu.
func (r *recorder) wrote() {
	if r == nil {
		return
	}

	if time.Since(r.last) > maxFrameGap && !r.last.IsZero() && r.timer.Stop() {
		r.snap()
	}

	r.timer.Reset(settleTime)
}

// snap adds the current screen as a frame unless it equals the last one. The
// caller holds mu.
func (r *recorder) snap() {
	r.last = time.Now()
	f := frame{At: r.last.Sub(r.start).Milliseconds()}

	if !r.term.CursorHidden() {
		pos := r.term.CursorPosition()
		f.Cursor = &[2]int{pos.X, pos.Y}
	}

	text := strings.TrimSuffix(renderLines(screenLines(r.term, false), nil, 0), "\n")
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSuffix(line, "\x1b[0m")

		i, ok := r.index[line]
		if !ok {
			i = len(r.rec.Lines)
			r.index[line] = i
			r.rec.Lines = append(r.rec.Lines, line)
		}

		f.Screen = append(f.Screen, i)
	}

	if n := len(r.rec.Frames); n > 0 && sameScreen(r.rec.Frames[n-1], f) {
		return
	}

	r.rec.Frames = append(r.rec.Frames, f)
}

func sameScreen(a, b frame) bool {
	if len(a.Screen) != len(b.Screen) || (a.Cursor == nil) != (b.Cursor == nil) {
		return false
	}

	for i := range a.Screen {
		if a.Screen[i] != b.Screen[i] {
			return false
		}
	}

	return a.Cursor == nil || *a.Cursor == *b.Cursor
}

// encode ends the screencast with the last screen and returns it as JSON. The
// caller holds mu.
func (r *recorder) encode() (string, error) {
	r.timer.Stop()
	r.snap()

	data, err := json.Marshal(r.rec)

	return string(data), err
}
