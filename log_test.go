package pterm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/slogtest"
	"testing/synctest"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

// logTime is the time of the records in these tests.
var logTime = time.Date(2026, 3, 14, 14, 3, 12, 0, time.UTC)

// logRecord returns a record at logTime with the attributes args, in the
// form [slog.Logger.Log] takes them.
func logRecord(level slog.Level, msg string, args ...any) slog.Record {
	r := slog.NewRecord(logTime, level, msg, 0)
	r.Add(args...)

	return r
}

// logLine returns what h prints for r on a static output without colors,
// 80 columns wide.
func logLine(t *testing.T, h LogHandler, r slog.Record) string {
	t.Helper()

	var buf bytes.Buffer

	if err := h.WithOutput(pinned(&buf)).Handle(context.Background(), r); err != nil {
		t.Fatalf("Handle() error = %v; want nil", err)
	}

	return buf.String()
}

func TestLogHandlerSlogtest(t *testing.T) {
	var (
		mu   sync.Mutex
		bufs = map[*testing.T]*bytes.Buffer{}
	)

	newHandler := func(t *testing.T) slog.Handler {
		mu.Lock()
		defer mu.Unlock()

		bufs[t] = &bytes.Buffer{}

		return NewLogHandler().WithOutput(pinned(bufs[t]))
	}

	result := func(t *testing.T) map[string]any {
		mu.Lock()
		defer mu.Unlock()

		return parseLogLine(t, bufs[t].String())
	}

	slogtest.Run(t, newHandler, result)
}

// logTimePattern matches the default time format at the start of a line.
var logTimePattern = regexp.MustCompile(`^\d\d:\d\d:\d\d `)

// parseLogLine reads one line of the handler without colors back into the
// map that [slogtest] expects: the time, level and message under their
// keys of slog, the attributes with groups as nested maps.
func parseLogLine(t *testing.T, line string) map[string]any {
	t.Helper()

	line = strings.TrimSuffix(line, "\n")
	if strings.Contains(line, "\n") {
		t.Fatalf("record printed several lines: %q", line)
	}

	m := map[string]any{}

	if logTimePattern.MatchString(line) {
		m[slog.TimeKey] = line[:8]
		line = line[9:]
	}

	level, rest, _ := strings.Cut(line, " ")
	m[slog.LevelKey] = level
	rest = strings.TrimLeft(rest, " ")

	msg, attrs, _ := strings.Cut(rest, hintGap)
	m[slog.MessageKey] = msg

	for _, pair := range splitPairs(t, attrs) {
		key, value, _ := strings.Cut(pair, "=")
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}

		path := strings.Split(key, ".")
		group := m

		for _, name := range path[:len(path)-1] {
			sub, ok := group[name].(map[string]any)
			if !ok {
				sub = map[string]any{}
				group[name] = sub
			}

			group = sub
		}

		group[path[len(path)-1]] = value
	}

	return m
}

// splitPairs splits the attributes of a line at the spaces outside quotes.
func splitPairs(t *testing.T, s string) []string {
	t.Helper()

	var (
		pairs  []string
		cur    strings.Builder
		quoted bool
	)

	for i := 0; i < len(s); i++ {
		ch := s[i]

		if ch == ' ' && !quoted {
			if cur.Len() > 0 {
				pairs = append(pairs, cur.String())
				cur.Reset()
			}

			continue
		}

		if ch == '"' {
			quoted = !quoted
		}

		cur.WriteByte(ch)

		// An escaped rune inside quotes is no quote of its own.
		if ch == '\\' && quoted && i+1 < len(s) {
			i++
			cur.WriteByte(s[i])
		}
	}

	if cur.Len() > 0 {
		pairs = append(pairs, cur.String())
	}

	return pairs
}

func TestLogHandlerSnapshots(t *testing.T) {
	snapshot(t, "levels", func(out *Output) {
		h := NewLogHandler().WithOutput(out).WithMinLevel(slog.Level(-8)).WithLevelName(slog.Level(-8), "TRACE")
		ctx := context.Background()

		_ = h.Handle(ctx, logRecord(slog.LevelInfo, "Server listening", "addr", ":8080", "env", "production"))
		_ = h.Handle(ctx, logRecord(slog.LevelWarn, "Slow query", "table", "orders", "duration", 1240*time.Millisecond))
		_ = h.Handle(ctx, logRecord(slog.LevelError, "Connection lost", "err", errors.New("dial tcp 10.0.0.4:5432: i/o timeout"), "retry", 3))
		_ = h.Handle(ctx, logRecord(slog.LevelDebug, "Cache miss", "key", "user:42"))
		_ = h.Handle(ctx, logRecord(slog.Level(-8), "Entering handler", "route", "/health"))
		_ = h.Handle(ctx, logRecord(slog.LevelInfo+2, "Between the levels"))
		_ = h.Handle(ctx, logRecord(slog.LevelError+4, "Beyond error"))
	})

	snapshot(t, "attributes", func(out *Output) {
		h := NewLogHandler().WithOutput(out).WithKeyStyle("request.status", Style{}.WithForeground(ToneSuccess))
		ctx := context.Background()

		withReq := h.WithGroup("request").WithAttrs([]slog.Attr{slog.String("method", "GET")})

		_ = withReq.Handle(ctx, logRecord(slog.LevelInfo, "Request served",
			"path", "/api/orders", "status", 200, slog.Group("timing", "total", 42*time.Millisecond)))
		_ = h.Handle(ctx, logRecord(slog.LevelInfo, "Quoted values", "empty", "", "spaces", "two words", "lines", "one\ntwo"))
		_ = h.Handle(ctx, logRecord(slog.LevelInfo, "", "only", "attributes"))
		_ = h.WithTime(false).Handle(ctx, logRecord(slog.LevelInfo, "Without the time"))
	})
}

// panicValuer is a [slog.LogValuer] that panics.
type panicValuer struct{}

func (panicValuer) LogValue() slog.Value { panic("boom") }

// loopValuer is a [slog.LogValuer] that returns itself.
type loopValuer struct{}

func (l loopValuer) LogValue() slog.Value { return slog.AnyValue(l) }

// nameValuer is a [slog.LogValuer] that resolves to a group.
type nameValuer struct{}

func (nameValuer) LogValue() slog.Value {
	return slog.GroupValue(slog.String("first", "Ada"), slog.String("last", "Lovelace"))
}

func TestLogHandlerLines(t *testing.T) {
	plain := NewLogHandler()

	tests := []struct {
		name string
		h    LogHandler
		r    slog.Record
		want string
	}{
		{"info", plain, logRecord(slog.LevelInfo, "started", "port", 8080), "14:03:12 INFO  started  port=8080\n"},
		{"debug", plain, logRecord(slog.LevelDebug, "x"), "14:03:12 DEBUG x\n"},
		{"warn", plain, logRecord(slog.LevelWarn, "x"), "14:03:12 WARN  x\n"},
		{"error", plain, logRecord(slog.LevelError, "x"), "14:03:12 ERROR x\n"},
		{"below debug", plain, logRecord(slog.LevelDebug-4, "x"), "14:03:12 DEBUG-4 x\n"},
		{"between info and warn", plain, logRecord(slog.LevelInfo+2, "x"), "14:03:12 INFO+2 x\n"},
		{"beyond error", plain, logRecord(slog.LevelError+8, "x"), "14:03:12 ERROR+8 x\n"},
		{"a level of its own", plain.WithLevelName(-8, "TRACE"), logRecord(-8, "x"), "14:03:12 TRACE x\n"},
		{"a long level name", plain.WithLevelName(2, "NOTICE"), logRecord(2, "x"), "14:03:12 NOTICE x\n"},
		{"an empty name restores slog's", plain.WithLevelName(2, "N").WithLevelName(2, ""), logRecord(2, "x"), "14:03:12 INFO+2 x\n"},
		{"a level name is cleaned", plain.WithLevelName(2, "N\x1b[2J\n"), logRecord(2, "x"), "14:03:12 N     x\n"},
		{"no time", plain.WithTime(false), logRecord(slog.LevelInfo, "x"), "INFO  x\n"},
		{"zero time", plain, slog.NewRecord(time.Time{}, slog.LevelInfo, "x", 0), "INFO  x\n"},
		{"time format", plain.WithTimeFormat(time.DateTime), logRecord(slog.LevelInfo, "x"), "2026-03-14 14:03:12 INFO  x\n"},
		{"empty time format", plain.WithTimeFormat(""), logRecord(slog.LevelInfo, "x"), "14:03:12 INFO  x\n"},
		{"empty message", plain, logRecord(slog.LevelInfo, "", "a", 1), "14:03:12 INFO  a=1\n"},
		{"message with line breaks", plain, logRecord(slog.LevelInfo, "one\ntwo\r\n"), "14:03:12 INFO  one two\n"},
		{"message with control characters", plain, logRecord(slog.LevelInfo, "a\x1b[2Kb\x07c\td"), "14:03:12 INFO  abc     d\n"},
		{"attributes in order", plain, logRecord(slog.LevelInfo, "x", "b", 1, "a", 2), "14:03:12 INFO  x  b=1 a=2\n"},
		{"value with a space", plain, logRecord(slog.LevelInfo, "x", "k", "a b"), "14:03:12 INFO  x  k=\"a b\"\n"},
		{"empty value", plain, logRecord(slog.LevelInfo, "x", "k", ""), "14:03:12 INFO  x  k=\"\"\n"},
		{"value with an equals sign", plain, logRecord(slog.LevelInfo, "x", "k", "a=b"), "14:03:12 INFO  x  k=\"a=b\"\n"},
		{"value with quotes", plain, logRecord(slog.LevelInfo, "x", "k", `say "hi" \o/`), "14:03:12 INFO  x  k=\"say \\\"hi\\\" \\\\o/\"\n"},
		{"value with a line break", plain, logRecord(slog.LevelInfo, "x", "k", "a\nb"), "14:03:12 INFO  x  k=\"a\\nb\"\n"},
		{"value with control characters", plain, logRecord(slog.LevelInfo, "x", "k", "a\x1b]0;title\x07b\x00c"), "14:03:12 INFO  x  k=abc\n"},
		{"a backslash alone is no reason to quote", plain, logRecord(slog.LevelInfo, "x", "k", `C:\dir`), "14:03:12 INFO  x  k=C:\\dir\n"},
		{"key with a space", plain, logRecord(slog.LevelInfo, "x", "a key", 1), "14:03:12 INFO  x  \"a key\"=1\n"},
		{"empty key", plain, logRecord(slog.LevelInfo, "x", slog.Int("", 1)), "14:03:12 INFO  x  \"\"=1\n"},
		{"empty attribute", plain, logRecord(slog.LevelInfo, "x", slog.Attr{}), "14:03:12 INFO  x\n"},
		{"missing value", plain, logRecord(slog.LevelInfo, "x", "lonely"), "14:03:12 INFO  x  !BADKEY=lonely\n"},
		{"error value", plain, logRecord(slog.LevelError, "x", "err", fmt.Errorf("load: %w", io.EOF)), "14:03:12 ERROR x  err=\"load: EOF\"\n"},
		{"nil error", plain, logRecord(slog.LevelError, "x", "err", error(nil)), "14:03:12 ERROR x  err=<nil>\n"},
		{"duration", plain, logRecord(slog.LevelInfo, "x", "took", 72*time.Second), "14:03:12 INFO  x  took=\"1m 12s\"\n"},
		{"short duration", plain, logRecord(slog.LevelInfo, "x", "took", 1240*time.Millisecond), "14:03:12 INFO  x  took=1.2s\n"},
		{"time value", plain, logRecord(slog.LevelInfo, "x", "at", logTime), "14:03:12 INFO  x  at=2026-03-14T14:03:12Z\n"},
		{"bool and float", plain, logRecord(slog.LevelInfo, "x", "ok", true, "ratio", 0.5), "14:03:12 INFO  x  ok=true ratio=0.5\n"},
		{"group", plain, logRecord(slog.LevelInfo, "x", slog.Group("http", "method", "GET", "status", 200)), "14:03:12 INFO  x  http.method=GET http.status=200\n"},
		{"nested group", plain, logRecord(slog.LevelInfo, "x", slog.Group("a", slog.Group("b", "c", 1))), "14:03:12 INFO  x  a.b.c=1\n"},
		{"empty group", plain, logRecord(slog.LevelInfo, "x", slog.Group("g")), "14:03:12 INFO  x\n"},
		{"inline group", plain, logRecord(slog.LevelInfo, "x", slog.Group("", "a", 1)), "14:03:12 INFO  x  a=1\n"},
		{"LogValuer", plain, logRecord(slog.LevelInfo, "x", "user", nameValuer{}), "14:03:12 INFO  x  user.first=Ada user.last=Lovelace\n"},
		{"WithAttrs before the record", plain.WithAttrs([]slog.Attr{slog.Int("a", 1)}).(LogHandler), logRecord(slog.LevelInfo, "x", "b", 2), "14:03:12 INFO  x  a=1 b=2\n"},
		{"WithAttrs in a group", plain.WithGroup("g").WithAttrs([]slog.Attr{slog.Int("a", 1)}).WithGroup("h").(LogHandler), logRecord(slog.LevelInfo, "x", "b", 2), "14:03:12 INFO  x  g.a=1 g.h.b=2\n"},
		{"open group without attributes", plain.WithGroup("g").(LogHandler), logRecord(slog.LevelInfo, "x"), "14:03:12 INFO  x\n"},
		{"empty group name", plain.WithGroup("").(LogHandler), logRecord(slog.LevelInfo, "x", "a", 1), "14:03:12 INFO  x  a=1\n"},
		{"no attributes", plain.WithAttrs(nil).(LogHandler), logRecord(slog.LevelInfo, "x"), "14:03:12 INFO  x\n"},
		{"a key style without color", plain.WithKeyStyle("a", Style{}.WithBold(true)), logRecord(slog.LevelInfo, "x", "a", 1), "14:03:12 INFO  x  a=1\n"},
		{"source without a position", plain.WithSource(true), logRecord(slog.LevelInfo, "x"), "14:03:12 INFO  x\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := logLine(t, tt.h, tt.r); got != tt.want {
				t.Errorf("Handle(%q) printed %q; want %q", tt.r.Message, got, tt.want)
			}
		})
	}
}

func TestLogHandlerFaultyValues(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{"a LogValuer that panics", panicValuer{}, "LogValue panicked"},
		{"a LogValuer that returns itself", loopValuer{}, "LogValue called too many times"},
		{"a String that panics", panicLogStringer{}, "PANIC=String method: boom"},
		{"an Error that panics", panicError{}, "PANIC=Error method: boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := logLine(t, NewLogHandler(), logRecord(slog.LevelInfo, "x", "v", tt.value))

			if !strings.Contains(got, tt.want) {
				t.Errorf("Handle(v=%T) printed %q; want it to contain %q", tt.value, got, tt.want)
			}

			if strings.Count(got, "\n") != 1 {
				t.Errorf("Handle(v=%T) printed %q; want one line", tt.value, got)
			}
		})
	}
}

// panicLogStringer is a [fmt.Stringer] that panics.
type panicLogStringer struct{}

func (panicLogStringer) String() string { panic("boom") }

// panicError is an error whose Error panics.
type panicError struct{}

func (panicError) Error() string { panic("boom") }

func TestLogHandlerLongValue(t *testing.T) {
	long := strings.Repeat("x", 5000)

	got := logLine(t, NewLogHandler(), logRecord(slog.LevelInfo, "x", "body", long))
	want := "14:03:12 INFO  x  body=" + strings.Repeat("x", maxValueCells-1) + "…\n"

	if got != want {
		t.Errorf("Handle(body=5000 x) printed %d bytes; want the value cut to %d cells", len(got), maxValueCells)
	}

	got = logLine(t, NewLogHandler(), logRecord(slog.LevelInfo, "x", "body", strings.Repeat("a b ", 2000)))
	if !strings.HasSuffix(got, "…\"\n") {
		t.Errorf("Handle(body=8000 cells with spaces) printed %q; want a quoted value cut with an ellipsis", got[len(got)-20:])
	}
}

func TestLogHandlerColors(t *testing.T) {
	var buf bytes.Buffer

	out := pinned(&buf).WithColorLevel(color.Level16)
	h := NewLogHandler().WithOutput(out).WithKeyStyle("status", Style{}.WithForeground(ToneSuccess))

	_ = h.Handle(context.Background(), logRecord(slog.LevelError, "lost", "retry", 3, "status", "ok", "styled", "\x1b[1mbold\x1b[0m", "quoted", "\x1b[1mtwo\x1b[0m words"))

	want := "\x1b[2m14:03:12\x1b[22m \x1b[1;91mERROR\x1b[22;39m lost  " +
		"\x1b[2mretry=\x1b[22m3 \x1b[2mstatus=\x1b[22m\x1b[32mok\x1b[39m \x1b[2mstyled=\x1b[22m\x1b[1mbold\x1b[0m " +
		"\x1b[2mquoted=\x1b[22m\"\x1b[1mtwo\x1b[0m words\"\n"
	if got := buf.String(); got != want {
		t.Errorf("Handle at 16 colors printed\n%q; want\n%q", got, want)
	}
}

func TestLogHandlerSource(t *testing.T) {
	var buf bytes.Buffer

	logger := slog.New(NewLogHandler().WithOutput(pinned(&buf)).WithSource(true))

	_, file, line, _ := runtime.Caller(0)
	logger.Info("x", "a", 1) //nolint:wsl_v5 // the call must be on the line after Caller

	want := fmt.Sprintf("INFO  x  a=1  %s/log_test.go:%d\n", filepath.Base(filepath.Dir(file)), line+1)
	if got := buf.String(); !strings.HasSuffix(got, want) {
		t.Errorf("Info with the source printed %q; want it to end in %q", got, want)
	}
}

func TestLogHandlerLevels(t *testing.T) {
	var level slog.LevelVar

	h := NewLogHandler().WithMinLevel(&level)
	ctx := context.Background()

	tests := []struct {
		min   slog.Level
		level slog.Level
		want  bool
	}{
		{slog.LevelInfo, slog.LevelInfo, true},
		{slog.LevelInfo, slog.LevelDebug, false},
		{slog.LevelInfo, slog.LevelInfo + 1, true},
		{slog.LevelWarn, slog.LevelInfo, false},
		{slog.LevelWarn, slog.LevelError + 4, true},
		{-8, -8, true},
		{-8, -9, false},
	}

	for _, tt := range tests {
		level.Set(tt.min)

		if got := h.Enabled(ctx, tt.level); got != tt.want {
			t.Errorf("Enabled(%v) with the LevelVar at %v = %t; want %t", tt.level, tt.min, got, tt.want)
		}
	}

	if !(LogHandler{}).Enabled(ctx, slog.LevelInfo) || (LogHandler{}).Enabled(ctx, slog.LevelDebug) {
		t.Error("the zero LogHandler does not print from LevelInfo on")
	}

	if (LogHandler{}).WithMinLevel(slog.LevelError).WithMinLevel(nil).Enabled(ctx, slog.LevelDebug) {
		t.Error("WithMinLevel(nil) does not restore LevelInfo")
	}
}

func TestLogHandlerQuietOutput(t *testing.T) {
	var buf bytes.Buffer

	slog.New(NewLogHandler().WithOutput(pinned(&buf).WithQuiet(true))).Info("still here")

	if got := buf.String(); !strings.Contains(got, "still here") {
		t.Errorf("Info on a quiet output printed %q; want the record", got)
	}
}

func TestLogHandlerStderr(t *testing.T) {
	var stdout, stderr bytes.Buffer

	out := pinned(&stdout).WithStderr(&stderr)
	slog.New(NewLogHandler().WithOutput(out)).Info("x")

	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "INFO  x") {
		t.Errorf("Info printed %q on stdout and %q on stderr; want the record on stderr only", stdout.String(), stderr.String())
	}
}

// failWriter fails every write.
type failWriter struct{}

var errWrite = errors.New("disk full")

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestLogHandlerWriteError(t *testing.T) {
	out := pinned(failWriter{})

	err := NewLogHandler().WithOutput(out).Handle(context.Background(), logRecord(slog.LevelInfo, "x"))
	if !errors.Is(err, errWrite) {
		t.Errorf("Handle on a failing writer = %v; want %v", err, errWrite)
	}

	if !errors.Is(out.Err(), errWrite) {
		t.Errorf("Output.Err() after a failed Handle = %v; want %v", out.Err(), errWrite)
	}
}

func TestLogHandlerOptionsDoNotShare(t *testing.T) {
	base := NewLogHandler().WithLevelName(2, "A").WithKeyStyle("k", Style{}.WithBold(true))
	_ = base.WithLevelName(2, "B").WithKeyStyle("k", Style{})

	if got := logLine(t, base, logRecord(2, "x")); got != "14:03:12 A     x\n" {
		t.Errorf("a derived WithLevelName changed the base handler: %q", got)
	}

	parent := NewLogHandler().WithAttrs([]slog.Attr{slog.Int("a", 1)}).(LogHandler)
	left := parent.WithAttrs([]slog.Attr{slog.Int("left", 1)}).(LogHandler)
	_ = parent.WithAttrs([]slog.Attr{slog.Int("right", 1)})

	if got := logLine(t, left, logRecord(slog.LevelInfo, "x")); got != "14:03:12 INFO  x  a=1 left=1\n" {
		t.Errorf("two WithAttrs on one handler share their attributes: %q", got)
	}
}

func TestLogHandlerWrap(t *testing.T) {
	record := logRecord(slog.LevelInfo, "Request served to the client", "method", "GET", "path", "/api/orders/42", "note", "slow but fine")

	tests := []struct {
		name  string
		h     LogHandler
		width int
		want  string
	}{
		{
			"attributes move whole", NewLogHandler(), 50,
			"14:03:12 INFO  Request served to the client\n" +
				"               method=GET path=/api/orders/42\n" +
				"               note=\"slow but fine\"",
		},
		{
			"the message wraps under itself", NewLogHandler().WithTime(false), 30,
			"INFO  Request served to the\n" +
				"      client  method=GET\n" +
				"      path=/api/orders/42\n" +
				"      note=\"slow but fine\"",
		},
		{
			"a narrow width wraps without indent", NewLogHandler().WithTime(false), 20,
			"INFO  Request served\n" +
				"to the client\n" +
				"method=GET\n" +
				"path=/api/orders/42\n" +
				"note=\"slow but fine\"",
		},
		{
			"an own width", NewLogHandler().WithWidth(60), 100,
			"14:03:12 INFO  Request served to the client  method=GET\n" +
				"               path=/api/orders/42 note=\"slow but fine\"",
		},
		{
			"width 1 breaks every cell", NewLogHandler().WithTime(false), 1,
			"I\nN\nF\nO\nR\ne\nq",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 100, 60)

				if err := tt.h.WithOutput(out.WithWidth(tt.width)).Handle(context.Background(), record); err != nil {
					t.Fatalf("Handle() error = %v; want nil", err)
				}

				synctest.Wait()

				got := strings.TrimSuffix(vt.Scrollback()+"\n"+vt.Screen(), "\n")
				got = strings.TrimPrefix(got, "\n")

				if tt.width == 1 {
					got = strings.Join(strings.Split(got, "\n")[:7], "\n")
				}

				if got != tt.want {
					t.Errorf("Handle at width %d shows\n%s\nwant\n%s", tt.width, got, tt.want)
				}
			})
		})
	}
}

func TestLogHandlerStaticDoesNotWrap(t *testing.T) {
	var buf bytes.Buffer

	h := NewLogHandler().WithOutput(pinned(&buf).WithWidth(20)).WithWidth(20)
	_ = h.Handle(context.Background(), logRecord(slog.LevelInfo, strings.Repeat("word ", 10), "k", strings.Repeat("v ", 30)))

	if got := buf.String(); strings.Count(got, "\n") != 1 {
		t.Errorf("Handle on a static output 20 columns wide printed %q; want one line", got)
	}
}

func TestLogHandlerAboveSpinner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 8)

		s := NewSpinner("Installing dependencies").WithOutput(out).Start()
		logger := slog.New(NewLogHandler().WithOutput(out).WithTime(false))

		synctest.Sleep(200 * time.Millisecond)
		logger.Info("Fetched index", "packages", 214)
		synctest.Sleep(200 * time.Millisecond)
		logger.Warn("Peer dependency missing", "package", "react")

		// The last line is the running spinner, whatever its frame.
		synctest.Wait()

		got := vt.Screen()
		want := "INFO  Fetched index  packages=214\nWARN  Peer dependency missing  package=react\n"

		if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, " Installing dependencies") || strings.Count(got, "\n") != 2 {
			t.Errorf("screen while the spinner runs:\n%s\nwant the records above the spinner line", got)
		}

		s.Success("Installed")
		screenIs(t, vt, "after the spinner",
			"INFO  Fetched index  packages=214\n"+
				"WARN  Peer dependency missing  package=react\n"+
				"✓ Installed")
	})
}

func TestLogHandlerConcurrent(t *testing.T) {
	var buf bytes.Buffer

	logger := slog.New(NewLogHandler().WithOutput(pinned(&buf)).WithTime(false))

	const goroutines, records = 16, 50

	var wg sync.WaitGroup

	for g := range goroutines {
		wg.Go(func() {
			for i := range records {
				logger.Info("record", "goroutine", g, "i", i, "payload", strings.Repeat("p", 200))
			}
		})
	}

	wg.Wait()

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != goroutines*records {
		t.Fatalf("%d goroutines logged %d lines; want %d", goroutines, len(lines), goroutines*records)
	}

	pattern := regexp.MustCompile(`^INFO  record  goroutine=\d+ i=\d+ payload=p{200}$`)

	for _, line := range lines {
		if !pattern.MatchString(line) {
			t.Fatalf("a line of concurrent records is torn: %q", line)
		}
	}
}

// A duration attribute reads like the durations of a table cell.
func TestLogDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0s"},
		{250 * time.Microsecond, "250µs"},
		{850 * time.Millisecond, "850ms"},
		{3 * time.Second, "3s"},
		{3299 * time.Millisecond, "3.2s"},
		{9999 * time.Millisecond, "9.9s"},
		{42 * time.Second, "42s"},
		{72 * time.Second, "1m 12s"},
		{12 * time.Minute, "12m"},
		{64 * time.Minute, "1h 4m"},
		{12 * time.Hour, "12h"},
		{4*24*time.Hour + 6*time.Hour + 59*time.Minute, "4d 6h"},
		{4 * 24 * time.Hour, "4d"},
		{-1500 * time.Millisecond, "-1.5s"},
		{math.MinInt64, "-106751d 23h"},
		{math.MaxInt64, "106751d 23h"},
	}

	for _, tt := range tests {
		if got := attrText(slog.DurationValue(tt.d)); got != tt.want {
			t.Errorf("attrText(DurationValue(%v)) = %q; want %q", tt.d, got, tt.want)
		}
	}
}

func TestLogHandlerZeroValue(t *testing.T) {
	var h LogHandler

	got := captureStdout(t, func() {
		if err := h.Handle(context.Background(), logRecord(slog.LevelInfo, "x", "a", 1)); err != nil {
			t.Errorf("zero LogHandler.Handle() error = %v; want nil", err)
		}
	})

	if want := "14:03:12 INFO  x  a=1\n"; got != want {
		t.Errorf("zero LogHandler printed %q; want %q", got, want)
	}
}

func FuzzLogHandler(f *testing.F) {
	f.Add("message", "key", "value", 80)
	f.Add("line\nbreak", "a b", "\x1b[31mred\x1b[0m", 1)
	f.Add("日本語", "=", "\"q\"\\", 7)
	f.Add("", "", "", 0)
	f.Add("\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\", "k", "\xff\xfe", 20)

	f.Fuzz(func(t *testing.T, msg, key, value string, width int) {
		width = min(max(width, 0), 200)

		var buf bytes.Buffer

		out := pinned(&buf).WithWidth(width)
		h := NewLogHandler().WithOutput(out).WithGroup(key).WithAttrs([]slog.Attr{slog.String(key, value)})

		if err := h.Handle(context.Background(), logRecord(slog.LevelInfo, msg, key, value, slog.Group(key, key, value))); err != nil {
			t.Fatalf("Handle() error = %v", err)
		}

		got := buf.String()
		if strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "\n") {
			t.Errorf("Handle(%q, %q=%q) printed %q; want one line", msg, key, value, got)
		}

		vttest.NoEscapes(t, got)

		// On an interactive output the record wraps at the width, which
		// the terminal is wider than: a line that is too long shows.
		synctest.Test(t, func(t *testing.T) {
			vt := vttest.NewTerminal(t, 260, 60)
			live := pinned(vt).WithWidth(width).WithMode(ModeInteractive).WithSignalReraise(false)

			lh := NewLogHandler().WithOutput(live).WithGroup(key).WithAttrs([]slog.Attr{slog.String(key, value)})
			if err := lh.Handle(context.Background(), logRecord(slog.LevelWarn, msg, key, value)); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}

			synctest.Wait()

			for line := range strings.SplitSeq(vt.Screen(), "\n") {
				if w := (Canvas{}).Cells(line); width > 0 && w > max(width, 2) {
					t.Errorf("Handle(%q, %q=%q) at width %d wrote a line of %d cells: %q", msg, key, value, width, w, line)
				}
			}

			noInputControls(t, vt.Output(), msg+key+value)
		})
	})
}

// At every width from 1 to 20 a record keeps to the canvas and fills its
// rows: no hanging indent wider than the room, no column of a few letters.
func TestLogHandlerNarrow(t *testing.T) {
	record := slog.NewRecord(time.Date(2026, 1, 2, 14, 3, 12, 0, time.UTC), slog.LevelWarn, "Connection lost to 日本語 host", 0)
	record.AddAttrs(slog.String("err", "dial tcp: i/o timeout"), slog.Int("retry", 3))

	oneLine := logLine(t, NewLogHandler(), record)
	cells := (Canvas{}).Cells(strings.TrimSuffix(oneLine, "\n"))

	for width := 1; width <= 20; width++ {
		synctest.Test(t, func(t *testing.T) {
			vt := vttest.NewTerminal(t, 100, 60)
			out := pinned(vt).WithWidth(width).WithMode(ModeInteractive).WithSignalReraise(false)

			if err := NewLogHandler().WithOutput(out).Handle(context.Background(), record); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}

			synctest.Wait()

			lines := strings.Split(strings.TrimRight(vt.Screen(), "\n"), "\n")

			for _, line := range lines {
				// A cluster that is wider than the canvas takes a line of its
				// own, which no layout can avoid.
				if w := (Canvas{}).Cells(line); w > max(width, 2) {
					t.Errorf("width %d: a line of %d cells: %q", width, w, line)
				}
			}

			// Every row but the last of a unit is about full.
			if most := 2*((cells+width-1)/width) + 2; len(lines) > most {
				t.Errorf("width %d: the record takes %d rows; want at most %d:\n%s", width, len(lines), most, vt.Screen())
			}
		})
	}
}

// A unit that fits the room exactly stays on the line, and one that is a
// cell wider moves to the next.
func TestLogHandlerWrapRoom(t *testing.T) {
	for _, tt := range []struct {
		value string
		rows  int
	}{
		{strings.Repeat("v", 29), 1},
		{strings.Repeat("v", 30), 2},
	} {
		synctest.Test(t, func(t *testing.T) {
			out, vt := liveOutput(t, 40, 6)

			// INFO, two spaces of padding, a space, the message, two spaces:
			// 31 of the 40 cells are left for k=value.
			h := NewLogHandler().WithTime(false).WithOutput(out)
			if err := h.Handle(context.Background(), logRecord(slog.LevelInfo, "x", "k", tt.value)); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}

			synctest.Wait()

			got := strings.Split(strings.TrimRight(vt.Screen(), "\n"), "\n")
			if len(got) != tt.rows {
				t.Errorf("a value of %d cells takes %d rows; want %d:\n%s", len(tt.value), len(got), tt.rows, vt.Screen())
			}

			for _, line := range got {
				if w := (Canvas{}).Cells(line); w > 40 {
					t.Errorf("a line of %d cells at 40 columns: %q", w, line)
				}
			}
		})
	}
}

// Handlers derived from one handler share no attributes and no key
// styles.
func TestLogHandlerDerivedShareNothing(t *testing.T) {
	parent := NewLogHandler().WithAttrs([]slog.Attr{slog.Int("a", 1), slog.Int("b", 2), slog.Int("c", 3)}).(LogHandler)
	left := parent.WithAttrs([]slog.Attr{slog.Int("left", 1)}).(LogHandler)
	_ = parent.WithAttrs([]slog.Attr{slog.Int("right", 1)})

	if got := logLine(t, left, logRecord(slog.LevelInfo, "x")); got != "14:03:12 INFO  x  a=1 b=2 c=3 left=1\n" {
		t.Errorf("two WithAttrs on a handler with spare room share their attributes: %q", got)
	}

	base := NewLogHandler().WithKeyStyle("a", Style{bold: true})
	_ = base.WithKeyStyle("b", Style{italic: true})

	if len(base.keyStyles) != 1 {
		t.Errorf("WithKeyStyle on a derived handler changed the key styles of its base: %v", base.keyStyles)
	}
}

// Every text a caller hands to the handler is cleaned: the message, keys,
// values, the time format, level names and group names.
func TestLogHandlerCleansCallerText(t *testing.T) {
	handle := func(out *Output, h LogHandler, r slog.Record) {
		_ = h.WithOutput(out).Handle(context.Background(), r) // the output is a buffer or a terminal that takes all
	}

	checkCleaned(t, []cleanCase{
		{"message", true, func(out *Output, s string) { handle(out, NewLogHandler(), logRecord(slog.LevelInfo, s)) }},
		{"key", true, func(out *Output, s string) { handle(out, NewLogHandler(), logRecord(slog.LevelInfo, "x", s, 1)) }},
		{"value", true, func(out *Output, s string) { handle(out, NewLogHandler(), logRecord(slog.LevelInfo, "x", "k", s)) }},
		{"time format", true, func(out *Output, s string) {
			handle(out, NewLogHandler().WithTimeFormat("15:04 "+s), logRecord(slog.LevelInfo, "x"))
		}},
		{"level name", true, func(out *Output, s string) {
			handle(out, NewLogHandler().WithLevelName(slog.LevelInfo, s), logRecord(slog.LevelInfo, "x"))
		}},
		{"group", true, func(out *Output, s string) {
			handle(out, NewLogHandler().WithGroup(s).(LogHandler), logRecord(slog.LevelInfo, "x", "k", 1))
		}},
	})
}

// liveHostile is caller text that tries what must not reach a terminal: a
// bell, a carriage return, erasing the screen, moving the cursor, writing
// the clipboard, C1 controls and a line break.
const liveHostile = "a\x07b\rCRX\x1b[2J\x1b[3;3H\x1b]52;c;aGk=\x07\u009b31m\u0085c\nNLX"

// hostileFound returns the parts of liveHostile that arrived in raw. oneLine
// says that the input had to stay on one line, so its line break must not
// arrive either.
func hostileFound(raw string, oneLine bool) []string {
	var found []string

	for _, part := range []string{"\x07", "\x1b[2J", "\x1b[3;3H", "\x1b]52", "\u009b", "\u0085", "\rCRX"} {
		if strings.Contains(raw, part) {
			found = append(found, part)
		}
	}

	if oneLine && strings.Contains(raw, "\nNLX") {
		found = append(found, "\nNLX")
	}

	return found
}

// A cleanCase feeds liveHostile into one input of a live printer.
type cleanCase struct {
	name    string
	oneLine bool
	run     func(out *Output, h string)
}

// checkCleaned runs every case on a true color terminal and on a static
// output without colors and fails for each part of liveHostile that reached
// either.
func checkCleaned(t *testing.T, cases []cleanCase) {
	t.Helper()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				vt := vttest.NewTerminal(t, 80, 12)
				out := variantOutput(vt, vttest.Variant{Colors: vttest.TrueColor}).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false)

				tc.run(out, liveHostile)
				synctest.Wait()

				if found := hostileFound(vt.Output(), tc.oneLine); len(found) > 0 {
					t.Errorf("true color terminal got %q of the caller text; output %q", found, vt.Output())
				}

				var b bytes.Buffer

				tc.run(variantOutput(&b, vttest.Variant{Width: 40}), liveHostile)

				if found := hostileFound(b.String(), tc.oneLine); len(found) > 0 || strings.ContainsAny(b.String(), "\x1b\r") {
					t.Errorf("static output without colors got %q of the caller text; output %q", found, b.String())
				}
			})
		})
	}
}

// noInputControls fails t when output holds a control character of input
// that no printer writes itself: every C0 control but tab, line feed,
// carriage return, bell and escape, which the screen and the sequences it
// keeps use, and every C1 control.
func noInputControls(t *testing.T, output, input string) {
	t.Helper()

	for _, r := range input {
		switch {
		case r == '\t', r == '\n', r == '\r', r == '\a', r == '\x1b':
		case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0:
			if strings.ContainsRune(output, r) {
				t.Errorf("output holds the control %U of the input: %q", r, output)
			}
		}
	}
}
