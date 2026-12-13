//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"context"
	"log/slog"
)

// A LogHandler is a [slog.Handler] that prints log records as styled lines:
// the time, the level in its color, the message, and the attributes as
// key=value pairs in the order they were given.
//
//	slog.SetDefault(slog.New(pterm.NewLogHandler()))
//	slog.Info("server started", "port", 8080)
//
// Lines go to the stderr writer of the output. They pass through the output
// like everything else, so they appear above running spinners and inside
// an open [Flow] without tearing them.
//
// Groups print as dotted key prefixes. Levels between and beyond the four
// of slog print as slog names them, such as DEBUG-4, in the color of the
// nearest named level below; see [LogHandler.WithLevelName].
//
// On a static output the lines keep their layout and lose only what the
// output cannot show, such as colors. For logs that a machine reads, use
// [slog.NewJSONHandler] and pick the handler by [Output.Interactive].
//
// A quiet output, see [Output.WithQuiet], does not silence the handler:
// its level does that, see [LogHandler.WithMinLevel].
//
// The zero LogHandler is the one [NewLogHandler] returns.
type LogHandler struct {
	out *Output
}

// NewLogHandler returns a handler that prints records of level
// [slog.LevelInfo] and above on the default output, with the time and
// without the source position.
func NewLogHandler() LogHandler {
	return LogHandler{}
}

// WithMinLevel returns a copy of the handler that prints records at level
// and above. Pass a [slog.LevelVar] to change the level while the program
// runs.
func (h LogHandler) WithMinLevel(level slog.Leveler) LogHandler {
	return h
}

// WithLevelName returns a copy of the handler that prints records of
// exactly level under name. Use it for levels of your own:
//
//	const LevelTrace = slog.Level(-8)
//	h := pterm.NewLogHandler().WithMinLevel(LevelTrace).WithLevelName(LevelTrace, "TRACE")
func (h LogHandler) WithLevelName(level slog.Level, name string) LogHandler {
	return h
}

// WithTime returns a copy of the handler with the time of each record
// switched on or off. The default is on.
func (h LogHandler) WithTime(on bool) LogHandler {
	return h
}

// WithTimeFormat returns a copy of the handler that formats the time with
// layout, as [time.Time.Format] does. The default is "15:04:05".
func (h LogHandler) WithTimeFormat(layout string) LogHandler {
	return h
}

// WithSource returns a copy of the handler with the file and line of the
// logging call switched on or off, like AddSource of
// [slog.HandlerOptions]. The default is off.
func (h LogHandler) WithSource(on bool) LogHandler {
	return h
}

// WithKeyStyle returns a copy of the handler that prints the value of every
// attribute named key in style. For an attribute in a group, key is the
// dotted path, such as "request.id".
func (h LogHandler) WithKeyStyle(key string, style Style) LogHandler {
	return h
}

// WithWidth returns a copy of the handler that wraps lines at columns
// terminal columns, moving attributes that do not fit to continuation
// lines. The default of 0 wraps at the width of the output, or not at all
// when that is unknown.
func (h LogHandler) WithWidth(columns int) LogHandler {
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
func (h LogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return false
}

// Handle prints the record r and returns the error of the write, if any.
// It implements [slog.Handler].
func (h LogHandler) Handle(ctx context.Context, r slog.Record) error {
	return nil
}

// WithAttrs returns a handler that adds attrs to every record. It
// implements [slog.Handler].
func (h LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h
}

// WithGroup returns a handler that puts the attributes of every record
// into the group name. It implements [slog.Handler].
func (h LogHandler) WithGroup(name string) slog.Handler {
	return h
}
