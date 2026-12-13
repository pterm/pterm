package pterm

import (
	"context"
	"log/slog"
	"maps"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/screen"
)

// A LogHandler is a [slog.Handler] that prints log records as styled lines:
// the time, the level in its color, the message, and the attributes as
// key=value pairs in the order they were given.
//
//	slog.SetDefault(slog.New(pterm.NewLogHandler()))
//	slog.Info("server started", "port", 8080)
//
// prints
//
//	14:03:12 INFO  server started  port=8080
//
// Lines go to the stderr writer of the output. They pass through the output
// like everything else, so they appear above running spinners and inside
// an open [Flow] without tearing them. Records that several goroutines log
// at the same time never share a line.
//
// The time shows only when the record has one. Groups print as dotted key
// prefixes, such as http.method=GET. Levels between and beyond the four of
// slog print as slog names them, such as DEBUG-4, in the color of the
// nearest named level below; see [LogHandler.WithLevelName].
//
// Attribute values are printed the way the text handler of slog prints
// them, with three differences for people: a [time.Duration] reads like
// other durations of PTerm (1.2s, 1m 12s), an error prints its Error text,
// and a value longer than 1000 terminal cells is cut with an ellipsis. A
// key or value that is empty or holds a space, a quote, an equals sign or a
// line break is quoted, with its quotes, backslashes and line breaks
// escaped. Line breaks in the message become spaces. Every record is
// therefore one line that a log collector can split, unless the handler
// wraps it on an interactive output, see [LogHandler.WithWidth].
//
// On a static output the lines lose only what the output cannot show, such
// as colors, and never wrap. For logs that a machine reads, use
// [slog.NewJSONHandler] and pick the handler by [Output.Interactive].
//
// A quiet output, see [Output.WithQuiet], does not silence the handler:
// its level does that, see [LogHandler.WithMinLevel].
//
// The zero LogHandler is the one [NewLogHandler] returns.
type LogHandler struct {
	out *Output

	// min is the lowest level that prints, or nil for [slog.LevelInfo].
	min slog.Leveler

	names     map[slog.Level]string
	keyStyles map[string]Style

	noTime     bool
	timeFormat string
	source     bool
	width      int

	// attrs are the attributes of WithAttrs, each with the group prefix
	// that was open when it was added.
	attrs []groupedAttr

	// prefix is the dotted path of the groups that WithGroup opened, with
	// a trailing period, or "".
	prefix string
}

// A groupedAttr is an attribute with the group prefix it belongs to.
type groupedAttr struct {
	prefix string
	attr   slog.Attr
}

// defaultTimeFormat is the layout of the time when the handler sets none.
const defaultTimeFormat = "15:04:05"

// minLogRoom is the least room behind the time and the level in which the
// handler wraps a record under its message. In less, continuation lines
// start in the first column.
const minLogRoom = 20

// levelWidth is the width the level name is padded to, so that the messages
// of the four slog levels start in one column.
const levelWidth = 5

// maxValueCells bounds the width of one attribute value, so that a value
// such as a whole file body cannot flood the terminal.
const maxValueCells = 1000

// NewLogHandler returns a handler that prints records of level
// [slog.LevelInfo] and above on the default output, with the time and
// without the source position.
func NewLogHandler() LogHandler {
	return LogHandler{}
}

// WithMinLevel returns a copy of the handler that prints records at level
// and above. Pass a [slog.LevelVar] to change the level while the program
// runs. A nil level restores the default, [slog.LevelInfo].
func (h LogHandler) WithMinLevel(level slog.Leveler) LogHandler {
	h.min = level
	return h
}

// WithLevelName returns a copy of the handler that prints records of
// exactly level under name. Use it for levels of your own:
//
//	const LevelTrace = slog.Level(-8)
//	h := pterm.NewLogHandler().WithMinLevel(LevelTrace).WithLevelName(LevelTrace, "TRACE")
//
// The color stays that of the nearest level of slog below. An empty name
// restores the name slog gives the level.
func (h LogHandler) WithLevelName(level slog.Level, name string) LogHandler {
	names := maps.Clone(h.names)
	if names == nil {
		names = map[slog.Level]string{}
	}

	if name == "" {
		delete(names, level)
	} else {
		names[level] = name
	}

	h.names = names

	return h
}

// WithTime returns a copy of the handler with the time of each record
// switched on or off. The default is on. A record without a time, whose
// Time is zero, prints none either way.
func (h LogHandler) WithTime(on bool) LogHandler {
	h.noTime = !on
	return h
}

// WithTimeFormat returns a copy of the handler that formats the time with
// layout, as [time.Time.Format] does. The default is "15:04:05", and an
// empty layout restores it.
func (h LogHandler) WithTimeFormat(layout string) LogHandler {
	h.timeFormat = layout
	return h
}

// WithSource returns a copy of the handler with the file and line of the
// logging call switched on or off, like AddSource of
// [slog.HandlerOptions]. The default is off. The position prints as the
// directory and name of the file, such as store/pg.go:212, after the
// attributes.
func (h LogHandler) WithSource(on bool) LogHandler {
	h.source = on
	return h
}

// WithKeyStyle returns a copy of the handler that prints the value of every
// attribute named key in style. For an attribute in a group, key is the
// dotted path, such as "request.id".
func (h LogHandler) WithKeyStyle(key string, style Style) LogHandler {
	styles := maps.Clone(h.keyStyles)
	if styles == nil {
		styles = map[string]Style{}
	}

	styles[key] = style
	h.keyStyles = styles

	return h
}

// WithWidth returns a copy of the handler that wraps lines at columns
// terminal columns on an interactive output, moving attributes that do not
// fit to continuation lines under the message. The default of 0 wraps at
// the width of the output, or not at all when that is unknown. On a static
// output lines never wrap, so that every record stays one line.
//
// Where fewer than 20 columns are left for the message behind the time and
// the level, the continuation lines start in the first column instead:
// the record wraps at the full width, as a terminal would wrap the one
// line, so that a narrow terminal does not show a column of a few letters.
func (h LogHandler) WithWidth(columns int) LogHandler {
	h.width = max(columns, 0)
	return h
}

// WithOutput returns a copy of the handler that prints on the stderr writer
// of o instead of that of the default output. A nil o is the default
// output.
func (h LogHandler) WithOutput(o *Output) LogHandler {
	h.out = o
	return h
}

// Enabled reports whether the handler prints records at level. It
// implements [slog.Handler].
func (h LogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.minLevel()
}

// Handle prints the record r and returns the error of the write, if any.
// It implements [slog.Handler].
func (h LogHandler) Handle(_ context.Context, r slog.Record) error {
	t := h.out.target(streamErr)
	c := t.canvas()

	// A static output keeps every record on one line for whatever reads it.
	width := 0
	if t.live {
		width = ownWidth(c, h.width)
	}

	err := t.entryAs(pieceText, screen.Text(h.compose(c, width, r)))
	t.shared.fail(err)

	return err
}

// WithAttrs returns a handler that adds attrs to every record. It
// implements [slog.Handler].
func (h LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}

	added := slices.Clip(h.attrs)
	for _, a := range attrs {
		added = append(added, groupedAttr{prefix: h.prefix, attr: a})
	}

	h.attrs = added

	return h
}

// WithGroup returns a handler that puts the attributes of every record
// into the group name. It implements [slog.Handler].
func (h LogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	h.prefix += name + "."

	return h
}

// minLevel returns the lowest level that prints right now.
func (h LogHandler) minLevel() slog.Level {
	if h.min == nil {
		return slog.LevelInfo
	}

	return h.min.Level()
}

// levelOf returns the name of level and the tone it prints in.
func (h LogHandler) levelOf(level slog.Level) (string, Tone) {
	name, ok := h.names[level]
	if !ok {
		name = level.String()
	}

	switch {
	case level >= slog.LevelError:
		return name, ToneDanger
	case level >= slog.LevelWarn:
		return name, ToneWarning
	case level >= slog.LevelInfo:
		return name, ToneInfo
	}

	return name, ToneFaint
}

// compose lays out r as one log record for c, wrapped at width, or not at
// all when width is 0.
//
// The level and the message form a status line whose mark is the level, so
// that a wrapped message continues under its first word. The attributes and
// the source follow as units: one that does not fit on the line moves to
// the next one whole, and only one wider than a line by itself breaks.
//
// Where fewer than minLogRoom cells are left behind the time and the level,
// the record is laid out as one line and wrapped at width without indent.
func (h LogHandler) compose(c Canvas, width int, r slog.Record) string {
	lk := c.lk()

	prefix := ""

	if !h.noTime && !r.Time.IsZero() {
		format := h.timeFormat
		if format == "" {
			format = defaultTimeFormat
		}

		prefix = c.Sprint(ToneFaint, lk.cleanLine(r.Time.Format(format))) + " "
	}

	name, tone := h.levelOf(r.Level)
	name = lk.cleanLine(name)
	name += strings.Repeat(" ", max(levelWidth-c.Cells(name), 0))

	if width > 0 && width-c.Cells(prefix)-c.Cells(name)-1 < minLogRoom {
		return lk.laid(lk.ruler.Wrap(h.compose(c, 0, r), width, layout.KeepSpaces))
	}

	head := c.WithWidth(0)
	if width > 0 {
		head = c.WithWidth(max(width-c.Cells(prefix), 1))
	}

	content := markLine(head, name, tone, false, lk.cleanLine(strings.TrimRight(r.Message, "\r\n")), "")
	lines := strings.Split(content.Text, "\n")
	room := max(width-c.Cells(prefix)-c.Cells(content.Mark), 1)

	add := func(gap, unit string) {
		last := lines[len(lines)-1]

		wrapped := func() []string {
			return strings.Split(lk.laid(lk.ruler.Wrap(unit, room, layout.KeepSpaces)), "\n")
		}

		switch {
		case last == "" && (width <= 0 || c.Cells(unit) <= room):
			lines[len(lines)-1] = unit
		case last == "":
			// An empty message leaves the line to the unit, which is too
			// wide for it.
			lines = append(lines[:len(lines)-1], wrapped()...)
		case width <= 0 || c.Cells(last)+len(gap)+c.Cells(unit) <= room:
			lines[len(lines)-1] = last + gap + unit
		default:
			lines = append(lines, wrapped()...)
		}
	}

	var units []string

	for _, ga := range h.attrs {
		units = h.appendAttr(c, units, ga.prefix, ga.attr)
	}

	r.Attrs(func(a slog.Attr) bool {
		units = h.appendAttr(c, units, h.prefix, a)
		return true
	})

	for i, unit := range units {
		gap := " "
		if i == 0 {
			gap = hintGap
		}

		add(gap, unit)
	}

	if src := h.sourceOf(r); src != "" {
		add(hintGap, c.Sprint(ToneFaint, lk.cleanLine(src)))
	}

	indent := strings.Repeat(" ", c.Cells(prefix)+c.Cells(content.Mark))

	return prefix + content.Mark + strings.Join(lines, "\n"+indent)
}

// appendAttr appends a to units as key=value, laid out for c, and the
// members of a group one by one. prefix is the dotted path of the groups
// a is in.
func (h LogHandler) appendAttr(c Canvas, units []string, prefix string, a slog.Attr) []string {
	a.Value = a.Value.Resolve()

	if a.Equal(slog.Attr{}) {
		return units
	}

	if a.Value.Kind() == slog.KindGroup {
		if a.Key != "" {
			prefix += a.Key + "."
		}

		for _, member := range a.Value.Group() {
			units = h.appendAttr(c, units, prefix, member)
		}

		return units
	}

	key := prefix + a.Key
	value := logText(c, attrText(a.Value))

	if style, ok := h.keyStyles[key]; ok {
		value = c.SprintStyle(style, value)
	} else {
		value = c.Sprint(ToneMuted, value)
	}

	return append(units, c.Sprint(ToneFaint, logText(c, key)+"=")+value)
}

// sourceOf returns the position of the logging call of r as dir/file:line,
// or "" when the handler shows none or r has none.
func (h LogHandler) sourceOf(r slog.Record) string {
	if !h.source || r.PC == 0 {
		return ""
	}

	frame, _ := runtime.CallersFrames([]uintptr{r.PC}).Next()
	if frame.File == "" {
		return ""
	}

	file := frame.File
	if i := strings.LastIndexByte(file, '/'); i >= 0 {
		if j := strings.LastIndexByte(file[:i], '/'); j >= 0 {
			file = file[j+1:]
		}
	}

	return file + ":" + strconv.Itoa(frame.Line)
}

// attrText returns the value of an attribute as text, before it is cleaned
// and quoted.
func attrText(v slog.Value) string {
	switch v.Kind() {
	case slog.KindDuration:
		return durationCell(v.Duration())
	case slog.KindTime:
		return v.Time().Format(time.RFC3339)
	}

	// String formats every other kind with fmt, which prints an error by
	// its Error text and recovers a panic of Error or String.
	return v.String()
}

// logText returns s, a key or a value from the caller, cleaned for c, cut to
// [maxValueCells] and quoted when a reader could not tell where it ends.
func logText(c Canvas, s string) string {
	lk := c.lk()
	s = lk.clean(s)

	if !needsQuote(s) {
		return c.Truncate(s, maxValueCells)
	}

	var b strings.Builder

	spans(s, func(part string, escape bool) {
		if escape {
			b.WriteString(part)
			return
		}

		for _, r := range part {
			switch r {
			case '"', '\\':
				b.WriteByte('\\')
				b.WriteRune(r)
			case '\n':
				b.WriteString(`\n`)
			default:
				b.WriteRune(r)
			}
		}
	})

	return `"` + c.Truncate(b.String(), maxValueCells) + `"`
}

// needsQuote reports whether the text of s, a cleaned key or value, is
// empty or holds a rune that would make it run into the next pair: a space,
// a quote, an equals sign or a line break. It is the rule of the text
// handler of slog.
func needsQuote(s string) bool {
	empty := true
	quote := false

	spans(s, func(part string, escape bool) {
		if escape || part == "" {
			return
		}

		empty = false

		for _, r := range part {
			if unicode.IsSpace(r) || r == '"' || r == '=' || r == utf8.RuneError || !unicode.IsPrint(r) {
				quote = true
			}
		}
	})

	return empty || quote
}
