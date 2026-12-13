package pterm

import "time"

// braille is the default animation of a live line: a dot that turns in
// one braille cell. Few monospace fonts carry braille, so terminals draw it
// from a fallback font; the ASCII form is the way out where that fails.
var braille = glyphFrames{
	unicode: frameSet{
		frames:   []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
		interval: 80 * time.Millisecond,
	},
	ascii: frameSet{
		frames:   []string{"|", "/", "-", "\\"},
		interval: 130 * time.Millisecond,
	},
}

// glyphFrames are the frames of an animation in both glyph forms.
type glyphFrames struct {
	unicode, ascii frameSet
}

// A frameSet is the frames of an animation in one glyph form and how long
// each one shows. An interval of 0 means the interval of the default set.
type frameSet struct {
	frames   []string
	interval time.Duration
}

// frameSet returns the animation in the glyph form of the output: the
// frames of [Spinner.WithFrames] if it set any for that form, the default
// ones otherwise, shown for the interval of [Spinner.WithInterval] or of
// the set. The frames of the caller are cleaned to one line each, and a
// frame that takes no cell is left out.
func (l *liveLine) frameSet() frameSet {
	set, def := l.cfg.frames.unicode, braille.unicode
	if l.c.lk().ascii {
		set, def = l.cfg.frames.ascii, braille.ascii
	}

	frames := make([]string, 0, len(set.frames))

	for _, frame := range set.frames {
		if frame = l.t.look.cleanLine(frame); l.c.Cells(frame) > 0 {
			frames = append(frames, frame)
		}
	}

	set.frames = frames
	if len(set.frames) == 0 {
		set.frames = def.frames
	}

	switch {
	case l.cfg.interval > 0:
		set.interval = l.cfg.interval
	case set.interval <= 0:
		set.interval = def.interval
	}

	return set
}

// elapsed returns the time the line has run as text, or "" while it is
// under a second or the timer is off.
func (l *liveLine) elapsed() string {
	if l.cfg.noTimer {
		return ""
	}

	d := time.Since(l.start)
	if d < time.Second {
		return ""
	}

	return durationText(d)
}

// fitLive returns text and hint as one line of at most room cells. A live
// line never wraps: the hint goes first, and the text is cut only when it
// does not fit alone. A room of 0 cuts nothing.
func fitLive(c Canvas, text, hint string, room int) string {
	if hint != "" && (room <= 0 || c.Cells(text)+c.Cells(hintGap)+c.Cells(hint) <= room) {
		return text + hintGap + c.Sprint(ToneFaint, hint)
	}

	if room <= 0 {
		return text
	}

	return c.Truncate(text, room)
}
