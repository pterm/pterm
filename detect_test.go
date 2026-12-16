package pterm

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

// cleanEnv gives the test the environment of a UTF-8 terminal that detects
// nothing else, then sets the variables of env. TestMain has cleared the rest.
func cleanEnv(t *testing.T, env map[string]string) {
	t.Helper()

	t.Setenv("TERM", "xterm")
	t.Setenv("LANG", "C.UTF-8")

	for key, value := range env {
		t.Setenv(key, value)
	}
}

// The probes read one detected setting of an output as text.
func probeLevel(o *Output) string { return o.ColorLevel().String() }

func probeMode(o *Output) string {
	if o.Interactive() {
		return "interactive"
	}

	return "static"
}

func probeWidth(o *Output) string { return strconv.Itoa(o.Width()) }

func probeGlyph(o *Output) string { return o.Canvas().Glyph(GlyphSuccess) }

// probePrimary returns the SGR parameters of the primary tone at 24-bit
// colors, which tell the dark, the light and the ANSI palette apart.
func probePrimary(o *Output) string {
	styled := o.WithColorLevel(color.LevelTrueColor).Canvas().Sprint(TonePrimary, "x")
	params, _, _ := strings.Cut(strings.TrimPrefix(styled, "\x1b["), "m")

	return params
}

const (
	darkPrimary  = "38;2;152;145;248"
	lightPrimary = "38;2;90;75;235"
	ansiPrimary  = "94"
)

type option = func(*Output) *Output

// The level a terminal has, under a coding agent and without one.
func TestAgentLevel(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want color.Level
	}{
		{"no agent", nil, color.Level256},
		{"AI_AGENT", map[string]string{"AI_AGENT": "codex"}, color.LevelNone},
		{"AI_AGENT switched off", map[string]string{"AI_AGENT": "0"}, color.Level256},
		{"the variable of one tool", map[string]string{"CURSOR_AGENT": "1"}, color.LevelNone},
		{"FORCE_COLOR", map[string]string{"AI_AGENT": "codex", "FORCE_COLOR": "1"}, color.Level256},
		{"CLICOLOR_FORCE", map[string]string{"AI_AGENT": "codex", "CLICOLOR_FORCE": "1"}, color.Level256},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanEnv(t, tt.env)

			if got := agentLevel(color.Level256, os.LookupEnv); got != tt.want {
				t.Errorf("agentLevel(256, %v) = %v; want %v", tt.env, got, tt.want)
			}
		})
	}
}

// A program with a flag such as --color=always sets the level of the color
// module, which no environment overrides.
func TestAgentLevelKeepsSetLevel(t *testing.T) {
	cleanEnv(t, map[string]string{"AI_AGENT": "codex"})
	color.SetLevel(color.Level16)
	t.Cleanup(color.ResetLevel)

	if got := New(io.Discard).ColorLevel(); got != color.Level16 {
		t.Errorf("ColorLevel() = %v after SetLevel(16) under an agent; want 16", got)
	}
}

func TestDetection(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		opt   option
		probe func(*Output) string
		want  string
	}{
		// Color level: option, variables, terminal.
		{"level of a buffer", nil, nil, probeLevel, "none"},
		{"FORCE_COLOR", map[string]string{"FORCE_COLOR": "1"}, nil, probeLevel, "16"},
		{"FORCE_COLOR=2", map[string]string{"FORCE_COLOR": "2"}, nil, probeLevel, "256"},
		{"FORCE_COLOR=3", map[string]string{"FORCE_COLOR": "3"}, nil, probeLevel, "truecolor"},
		{"FORCE_COLOR=0", map[string]string{"FORCE_COLOR": "0"}, nil, probeLevel, "none"},
		{"NO_COLOR over FORCE_COLOR", map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "3"}, nil, probeLevel, "none"},
		{"CLICOLOR_FORCE", map[string]string{"CLICOLOR_FORCE": "1"}, nil, probeLevel, "16"},
		{"FORCE_COLOR over CLICOLOR", map[string]string{"CLICOLOR": "0", "FORCE_COLOR": "1"}, nil, probeLevel, "16"},
		{"TERM=dumb", map[string]string{"TERM": "dumb"}, nil, probeLevel, "none"},
		{"GITHUB_ACTIONS", map[string]string{"GITHUB_ACTIONS": "true"}, nil, probeLevel, "none"},
		{
			"FORCE_COLOR on GitHub Actions", map[string]string{"GITHUB_ACTIONS": "true", "FORCE_COLOR": "1"},
			nil, probeLevel, "truecolor",
		},
		{"AI_AGENT with FORCE_COLOR", map[string]string{"AI_AGENT": "codex", "FORCE_COLOR": "3"}, nil, probeLevel, "truecolor"},
		{
			"level option over AI_AGENT", map[string]string{"AI_AGENT": "codex"},
			func(o *Output) *Output { return o.WithColorLevel(color.Level256) }, probeLevel, "256",
		},
		{
			"level option over NO_COLOR", map[string]string{"NO_COLOR": "1"},
			func(o *Output) *Output { return o.WithColorLevel(color.Level256) }, probeLevel, "256",
		},
		{
			"level back to detection", map[string]string{"FORCE_COLOR": "3"},
			func(o *Output) *Output { return o.WithColorLevel(color.LevelMono).WithColorLevelAuto() }, probeLevel, "truecolor",
		},

		// Mode: option, variable, is it a terminal.
		{"mode of a buffer", nil, nil, probeMode, "static"},
		{"PTERM_MODE", map[string]string{"PTERM_MODE": "interactive"}, nil, probeMode, "interactive"},
		{
			"mode option over PTERM_MODE", map[string]string{"PTERM_MODE": "interactive"},
			func(o *Output) *Output { return o.WithMode(ModeStatic) }, probeMode, "static",
		},
		{
			"mode option over CI", map[string]string{"CI": "true"},
			func(o *Output) *Output { return o.WithMode(ModeInteractive) }, probeMode, "interactive",
		},
		{
			"mode back to detection", nil,
			func(o *Output) *Output { return o.WithMode(ModeInteractive).WithMode(ModeAuto) }, probeMode, "static",
		},
		{
			"a mode that is none changes nothing", nil,
			func(o *Output) *Output { return o.WithMode(ModeInteractive).WithMode(Mode(42)) }, probeMode, "interactive",
		},

		// Width: option, variable, terminal.
		{"width of a buffer", nil, nil, probeWidth, "0"},
		{"PTERM_WIDTH", map[string]string{"PTERM_WIDTH": "50"}, nil, probeWidth, "50"},
		{
			"width option over PTERM_WIDTH", map[string]string{"PTERM_WIDTH": "50"},
			func(o *Output) *Output { return o.WithWidth(30) }, probeWidth, "30",
		},
		{
			"width back to detection", map[string]string{"PTERM_WIDTH": "50"},
			func(o *Output) *Output { return o.WithWidth(30).WithWidth(0) }, probeWidth, "50",
		},
		{"a negative width is none", nil, func(o *Output) *Output { return o.WithWidth(-3) }, probeWidth, "0"},

		// Glyphs: variable, option, locale and TERM.
		{"glyphs of a UTF-8 locale", nil, nil, probeGlyph, "✓"},
		{"glyphs of TERM=dumb", map[string]string{"TERM": "dumb"}, nil, probeGlyph, "+"},
		{"PTERM_GLYPHS", map[string]string{"PTERM_GLYPHS": "ascii"}, nil, probeGlyph, "+"},
		{"glyphs option", nil, func(o *Output) *Output { return o.WithGlyphs(GlyphsASCII()) }, probeGlyph, "+"},
		{
			"PTERM_GLYPHS over the option", map[string]string{"PTERM_GLYPHS": "unicode"},
			func(o *Output) *Output { return o.WithGlyphs(GlyphsASCII()) }, probeGlyph, "✓",
		},
		{
			"PTERM_GLYPHS=auto leaves the option", map[string]string{"PTERM_GLYPHS": "auto"},
			func(o *Output) *Output { return o.WithGlyphs(GlyphsASCII()) }, probeGlyph, "+",
		},
		{
			"glyphs option without the look variables", map[string]string{"PTERM_GLYPHS": "unicode"},
			func(o *Output) *Output { return o.WithGlyphs(GlyphsASCII()).WithEnvLook(false) }, probeGlyph, "+",
		},
		{
			"glyphs back to detection", map[string]string{"TERM": "dumb"},
			func(o *Output) *Output { return o.WithGlyphs(GlyphsUnicode()).WithGlyphs(GlyphsAuto()) }, probeGlyph, "+",
		},

		// Theme: variable, option, terminal background.
		{"theme without a background", nil, nil, probePrimary, darkPrimary},
		{"theme from COLORFGBG", map[string]string{"COLORFGBG": "0;15"}, nil, probePrimary, lightPrimary},
		{"PTERM_THEME", map[string]string{"PTERM_THEME": "light"}, nil, probePrimary, lightPrimary},
		{"theme option", nil, func(o *Output) *Output { return o.WithTheme(ThemeLight()) }, probePrimary, lightPrimary},
		{
			"PTERM_THEME over the option", map[string]string{"PTERM_THEME": "dark"},
			func(o *Output) *Output { return o.WithTheme(ThemeLight()) }, probePrimary, darkPrimary,
		},
		{
			"PTERM_THEME=auto over the option", map[string]string{"PTERM_THEME": "auto", "COLORFGBG": "15;0"},
			func(o *Output) *Output { return o.WithTheme(ThemeLight()) }, probePrimary, darkPrimary,
		},
		{
			"theme option without the look variables", map[string]string{"PTERM_THEME": "dark"},
			func(o *Output) *Output { return o.WithTheme(ThemeLight()).WithEnvLook(false) }, probePrimary, lightPrimary,
		},
		{"PTERM_THEME=ansi", map[string]string{"PTERM_THEME": "ansi"}, nil, probePrimary, ansiPrimary},
		{"ThemeANSI", nil, func(o *Output) *Output { return o.WithTheme(ThemeANSI()) }, probePrimary, ansiPrimary},
		{
			"theme back to detection", map[string]string{"COLORFGBG": "0;15"},
			func(o *Output) *Output { return o.WithTheme(ThemeDark()).WithTheme(ThemeAuto()) }, probePrimary, lightPrimary,
		},
		{"PTERM_THEME_PRIMARY", map[string]string{"PTERM_THEME_PRIMARY": "#ff0000"}, nil, probePrimary, "38;2;255;0;0"},
		{
			"PTERM_THEME_PRIMARY over a theme color", map[string]string{"PTERM_THEME_PRIMARY": "cyan"},
			func(o *Output) *Output { return o.WithTheme(ThemeDark().WithColor(TonePrimary, color.Hex(0x010203))) },
			probePrimary, "36",
		},
		{"a PTERM_THEME_PRIMARY that is no color", map[string]string{"PTERM_THEME_PRIMARY": "bad"}, nil, probePrimary, darkPrimary},
		{
			"PTERM_THEME_PRIMARY without the look variables", map[string]string{"PTERM_THEME_PRIMARY": "#ff0000"},
			func(o *Output) *Output { return o.WithEnvLook(false) }, probePrimary, darkPrimary,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanEnv(t, tt.env)

			out := New(&bytes.Buffer{})
			if tt.opt != nil {
				out = tt.opt(out)
			}

			if got := tt.probe(out); got != tt.want {
				t.Errorf("with %v: got %q; want %q", tt.env, got, tt.want)
			}
		})
	}
}

// PTERM_WIDTH limits what printers lay out for. The screen still wraps and
// redraws by the size of the terminal.
func TestLayoutWidthStaysOutOfTheScreen(t *testing.T) {
	cleanEnv(t, map[string]string{"PTERM_WIDTH": "30"})

	vt := vttest.NewTerminal(t, 60, 10)
	target := New(vt).target(streamOut)

	if target.width != 30 || target.pinned != 30 {
		t.Errorf("layout width = %d, pinned %d; want 30, 30", target.width, target.pinned)
	}

	if target.cols != 60 || target.rows != 10 {
		t.Errorf("physical size = %dx%d; want 60x10", target.cols, target.rows)
	}

	if got := target.sw.Width(); got != 60 {
		t.Errorf("width of the screen writer = %d; want the 60 columns of the terminal", got)
	}
}

// The prefixes of the decorators on a screen come off the canvas width.
func TestCanvasWidthUnderDecorator(t *testing.T) {
	cleanEnv(t, nil)

	vt := vttest.NewTerminal(t, 60, 10)
	out := New(vt).WithMode(ModeStatic)

	target := out.target(streamOut)
	pop := target.sw.Push(screen.Decorator{Prefix: "│ "})

	defer pop()

	if got := out.Width(); got != 58 {
		t.Errorf("Width() under a decorator of 2 cells = %d; want 58", got)
	}

	if got := out.WithWidth(40).Canvas().Width(); got != 38 {
		t.Errorf("Canvas().Width() with WithWidth(40) under the decorator = %d; want 38", got)
	}
}

func TestHeight(t *testing.T) {
	cleanEnv(t, nil)

	vt := vttest.NewTerminal(t, 60, 10)

	if got := New(vt).Height(); got != 10 {
		t.Errorf("Height() = %d; want the 10 rows of the terminal", got)
	}

	if got := New(vt).WithHeight(24).Height(); got != 24 {
		t.Errorf("WithHeight(24).Height() = %d; want 24", got)
	}

	if got := New(&bytes.Buffer{}).Height(); got != 0 {
		t.Errorf("Height() of a buffer = %d; want 0", got)
	}
}

// A signal that arrives while the terminal is asked for its background is
// held until the query has put the terminal back, and passed on afterwards.
func TestGuardSignals(t *testing.T) {
	answer := func() (color.Color, error) { return color.White, nil }

	var raised []os.Signal

	raise := func(sig os.Signal) { raised = append(raised, sig) }

	c, err := guardSignals(answer, true, raise)
	if c != color.White || err != nil || len(raised) != 0 {
		t.Errorf("guardSignals without a signal = %v, %v, raised %v; want white, nil and nothing raised", c, err, raised)
	}

	if isDark(c, err) {
		t.Errorf("isDark(white) = true; want false")
	}

	if !isDark(color.None, os.ErrDeadlineExceeded) {
		t.Errorf("isDark without an answer = false; want true")
	}
}

func TestOverSSH(t *testing.T) {
	for key, want := range map[string]bool{"SSH_CONNECTION": true, "SSH_TTY": true, "OTHER": false} {
		env := func(k string) (string, bool) { return "1", k == key }
		if got := overSSH(env); got != want {
			t.Errorf("overSSH with %s set = %t; want %t", key, got, want)
		}
	}
}

func TestSourceIsKeptPerInput(t *testing.T) {
	in, other := strings.NewReader("a"), strings.NewReader("b")
	out := New(io.Discard)
	sh := out.target(streamOut).shared

	// Keys that one prompt read ahead stay in the source for the next.
	if a, b := sh.source(in), sh.source(in); a != b {
		t.Errorf("two prompts on one input got two sources; want one")
	}

	if derived := out.WithWidth(20).target(streamOut).shared; derived.source(in) != sh.source(in) {
		t.Errorf("a derived output got its own source for the input; want the one of its parent")
	}

	if sh.source(other) == sh.source(in) {
		t.Errorf("two inputs share a source; want one each")
	}
}
