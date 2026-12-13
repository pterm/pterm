package term

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

var (
	tty      = device{terminal: true, vt: true}
	pipe     = device{}
	legacy   = device{terminal: true, console: true, codePage: 437}
	console  = device{terminal: true, vt: true, console: true, codePage: 437}
	utf8Cons = device{terminal: true, vt: true, console: true, codePage: utf8CodePage}
	msysPty  = device{terminal: true, vt: true}
)

func TestDecideMode(t *testing.T) {
	tests := []struct {
		name       string
		out        device
		inTerminal bool
		env        map[string]string
		want       Mode
		wantReason string
	}{
		{"terminal", tty, true, nil, Interactive, "output and input are terminals"},
		{"windows console", console, true, nil, Interactive, "output and input are terminals"},
		{"msys pty", msysPty, true, nil, Interactive, "output and input are terminals"},
		{"pipe", pipe, true, nil, Static, "output is not a terminal"},
		{"pipe and no input", pipe, false, nil, Static, "output is not a terminal"},
		{"legacy console", legacy, true, nil, Static, "terminal does not interpret escape sequences"},
		{"input is no terminal", tty, false, nil, Static, "input is not a terminal"},

		{"TERM=dumb", tty, true, map[string]string{"TERM": "dumb"}, Static, `TERM="dumb"`},
		{"TERM=DUMB", tty, true, map[string]string{"TERM": "DUMB"}, Static, `TERM="DUMB"`},
		{"TERM=xterm-256color", tty, true, map[string]string{"TERM": "xterm-256color"}, Interactive, "output and input are terminals"},
		{"TERM empty", tty, true, map[string]string{"TERM": ""}, Interactive, "output and input are terminals"},

		{"CI=true", tty, true, map[string]string{"CI": "true"}, Static, `CI="true"`},
		{"CI=1", tty, true, map[string]string{"CI": "1"}, Static, `CI="1"`},
		{"CI=woodpecker", tty, true, map[string]string{"CI": "woodpecker"}, Static, `CI="woodpecker"`},
		{"CI=false", tty, true, map[string]string{"CI": "false"}, Interactive, "output and input are terminals"},
		{"CI=0", tty, true, map[string]string{"CI": "0"}, Interactive, "output and input are terminals"},
		{"CI empty", tty, true, map[string]string{"CI": ""}, Interactive, "output and input are terminals"},

		{"AI_AGENT", tty, true, map[string]string{"AI_AGENT": "claude-code_2-1-346_agent"}, Static, `AI_AGENT="claude-code_2-1-346_agent"`},
		{"AI_AGENT empty", tty, true, map[string]string{"AI_AGENT": ""}, Interactive, "output and input are terminals"},
		{"AI_AGENT=0", tty, true, map[string]string{"AI_AGENT": "0"}, Interactive, "output and input are terminals"},
		{"AI_AGENT with control characters", tty, true, map[string]string{"AI_AGENT": "x\x1b[2J"}, Static, `AI_AGENT="x\x1b[2J"`},
		{"AGENT", tty, true, map[string]string{"AGENT": "goose"}, Static, `AGENT="goose"`},
		{"CLAUDECODE alone", tty, true, map[string]string{"CLAUDECODE": "1"}, Interactive, "output and input are terminals"},
		{"CURSOR_AGENT", tty, true, map[string]string{"CURSOR_AGENT": "1"}, Static, `CURSOR_AGENT="1"`},

		{"PTERM_MODE=static", tty, true, map[string]string{"PTERM_MODE": "static"}, Static, `PTERM_MODE="static"`},
		{"PTERM_MODE=STATIC", tty, true, map[string]string{"PTERM_MODE": "STATIC"}, Static, `PTERM_MODE="static"`},
		{"PTERM_MODE=interactive on a pipe", pipe, false, map[string]string{"PTERM_MODE": "interactive"}, Interactive, `PTERM_MODE="interactive"`},
		{"PTERM_MODE=interactive on a legacy console", legacy, true, map[string]string{"PTERM_MODE": "interactive"}, Interactive, `PTERM_MODE="interactive"`},
		{"PTERM_MODE=auto", tty, true, map[string]string{"PTERM_MODE": "auto"}, Interactive, "output and input are terminals"},
		{"PTERM_MODE=auto on a pipe", pipe, true, map[string]string{"PTERM_MODE": "auto"}, Static, "output is not a terminal"},
		{"PTERM_MODE empty", tty, true, map[string]string{"PTERM_MODE": ""}, Interactive, "output and input are terminals"},
		{"PTERM_MODE unknown", tty, true, map[string]string{"PTERM_MODE": "live", "CI": "1"}, Static, `CI="1"`},

		{
			"PTERM_MODE=interactive beats CI and agents", tty, true,
			map[string]string{"PTERM_MODE": "interactive", "CI": "true", "AI_AGENT": "codex", "TERM": "dumb"},
			Interactive, `PTERM_MODE="interactive"`,
		},
		{
			"TERM=dumb is named before CI", tty, true,
			map[string]string{"TERM": "dumb", "CI": "true"},
			Static, `TERM="dumb"`,
		},
		{
			"CI is named before an agent", tty, true,
			map[string]string{"CI": "true", "AI_AGENT": "codex"},
			Static, `CI="true"`,
		},
		{
			"agent is named before the input", tty, false,
			map[string]string{"CURSOR_AGENT": "1"},
			Static, `CURSOR_AGENT="1"`,
		},
		{
			"no terminal is named before everything else", pipe, false,
			map[string]string{"TERM": "dumb", "CI": "true", "AI_AGENT": "codex"},
			Static, "output is not a terminal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := decideMode(tt.out, tt.inTerminal, mapEnv(tt.env))
			if got != tt.want || reason != tt.wantReason {
				t.Errorf("decideMode(%+v, %v, %v) = %v, %q; want %v, %q",
					tt.out, tt.inTerminal, tt.env, got, reason, tt.want, tt.wantReason)
			}
		})
	}
}

func TestDecideGlyphs(t *testing.T) {
	tests := []struct {
		name       string
		out        device
		env        map[string]string
		want       Glyphs
		wantReason string
	}{
		{"terminal", tty, nil, Unicode, "default"},
		{"pipe", pipe, nil, Unicode, "default"},
		{"legacy console", legacy, nil, ASCII, "legacy console"},

		{"PTERM_GLYPHS=ascii", tty, map[string]string{"PTERM_GLYPHS": "ascii"}, ASCII, `PTERM_GLYPHS="ascii"`},
		{"PTERM_GLYPHS=ASCII", tty, map[string]string{"PTERM_GLYPHS": "ASCII"}, ASCII, `PTERM_GLYPHS="ascii"`},
		{"PTERM_GLYPHS=unicode on a legacy console", legacy, map[string]string{"PTERM_GLYPHS": "unicode"}, Unicode, `PTERM_GLYPHS="unicode"`},
		{
			"PTERM_GLYPHS=unicode beats TERM and locale", tty,
			map[string]string{"PTERM_GLYPHS": "unicode", "TERM": "dumb", "LANG": "C"},
			Unicode, `PTERM_GLYPHS="unicode"`,
		},
		{"PTERM_GLYPHS unknown", tty, map[string]string{"PTERM_GLYPHS": "nerdfont", "TERM": "linux"}, ASCII, `TERM="linux"`},
		{"PTERM_GLYPHS empty", tty, map[string]string{"PTERM_GLYPHS": ""}, Unicode, "default"},

		{"TERM=dumb", tty, map[string]string{"TERM": "dumb"}, ASCII, `TERM="dumb"`},
		{"TERM=linux", tty, map[string]string{"TERM": "linux"}, ASCII, `TERM="linux"`},
		{"TERM=linux on a pipe", pipe, map[string]string{"TERM": "linux"}, ASCII, `TERM="linux"`},
		{"TERM=xterm-256color", tty, map[string]string{"TERM": "xterm-256color"}, Unicode, "default"},
		{"TERM=linux with a UTF-8 locale", tty, map[string]string{"TERM": "linux", "LANG": "en_US.UTF-8"}, ASCII, `TERM="linux"`},

		{"LANG=en_US.UTF-8", tty, map[string]string{"LANG": "en_US.UTF-8"}, Unicode, "default"},
		{"LANG=C.UTF-8", tty, map[string]string{"LANG": "C.UTF-8"}, Unicode, "default"},
		{"LANG=C", tty, map[string]string{"LANG": "C"}, ASCII, `LANG="C"`},
		{"LANG=POSIX", tty, map[string]string{"LANG": "POSIX"}, ASCII, `LANG="POSIX"`},
		{"LANG=en_US.ISO-8859-1", tty, map[string]string{"LANG": "en_US.ISO-8859-1"}, ASCII, `LANG="en_US.ISO-8859-1"`},
		{"LANG empty", tty, map[string]string{"LANG": ""}, Unicode, "default"},
		{"LC_ALL=C beats LANG", tty, map[string]string{"LC_ALL": "C", "LANG": "en_US.UTF-8"}, ASCII, `LC_ALL="C"`},
		{"LC_ALL=UTF-8 beats LANG=C", tty, map[string]string{"LC_ALL": "en_US.UTF-8", "LANG": "C"}, Unicode, "default"},
		{"LC_CTYPE beats LANG", tty, map[string]string{"LC_CTYPE": "C.utf8", "LANG": "C"}, Unicode, "default"},
		{"empty LC_ALL falls through", tty, map[string]string{"LC_ALL": "", "LC_CTYPE": "", "LANG": "C"}, ASCII, `LANG="C"`},
		{"msys pty with UTF-8 locale", msysPty, map[string]string{"LANG": "en_US.UTF-8"}, Unicode, "default"},

		{"console code page 437", console, nil, ASCII, "console code page 437"},
		{"console code page 65001", utf8Cons, nil, Unicode, "default"},
		{"console code page unknown", device{terminal: true, vt: true, console: true}, nil, Unicode, "default"},
		{"Windows Terminal", console, map[string]string{"WT_SESSION": "f1c3"}, Unicode, "default"},
		{"VS Code on Windows", console, map[string]string{"TERM_PROGRAM": "vscode"}, Unicode, "default"},
		{"empty WT_SESSION", console, map[string]string{"WT_SESSION": ""}, ASCII, "console code page 437"},
		{"code page is no hint for a pty", device{terminal: true, vt: true, codePage: 437}, nil, Unicode, "default"},
		{"locale is named before the code page", console, map[string]string{"LANG": "C"}, ASCII, `LANG="C"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := decideGlyphs(tt.out, mapEnv(tt.env))
			if got != tt.want || reason != tt.wantReason {
				t.Errorf("decideGlyphs(%+v, %v) = %v, %q; want %v, %q",
					tt.out, tt.env, got, reason, tt.want, tt.wantReason)
			}
		})
	}
}

func TestDecide(t *testing.T) {
	out := device{terminal: true, vt: true, size: Size{Width: 120, Height: 40}}
	env := map[string]string{"PTERM_WIDTH": "60", "LANG": "C"}

	got := decide(out, true, mapEnv(env))
	want := Capabilities{
		Terminal:      true,
		VT:            true,
		InputTerminal: true,
		Size:          Size{Width: 60, Height: 40},
		Mode:          Interactive,
		ModeReason:    "output and input are terminals",
		Glyphs:        ASCII,
		GlyphsReason:  `LANG="C"`,
	}

	if got != want {
		t.Errorf("decide(%+v, true, %v) = %+v; want %+v", out, env, got, want)
	}
}

func TestDetectNonFile(t *testing.T) {
	env := map[string]string{"COLUMNS": "90", "LINES": "20"}

	got := Detect(&bytes.Buffer{}, strings.NewReader(""), mapEnv(env))
	want := Capabilities{
		Size:         Size{Width: 90, Height: 20},
		Mode:         Static,
		ModeReason:   "output is not a terminal",
		Glyphs:       Unicode,
		GlyphsReason: "default",
	}

	if got != want {
		t.Errorf("Detect(buffer, reader, %v) = %+v; want %+v", env, got, want)
	}
}

func TestIsTerminalNonFile(t *testing.T) {
	tests := []struct {
		name string
		v    any
	}{
		{"nil", nil},
		{"buffer", &bytes.Buffer{}},
		{"reader", strings.NewReader("")},
		{"nil file", (*os.File)(nil)},
	}

	for _, tt := range tests {
		if IsTerminal(tt.v) {
			t.Errorf("IsTerminal(%s) = true; want false", tt.name)
		}
	}
}

func TestModeString(t *testing.T) {
	tests := []struct {
		mode Mode
		want string
	}{
		{Static, "static"},
		{Interactive, "interactive"},
		{Mode(7), "Mode(7)"},
	}

	for _, tt := range tests {
		if got := tt.mode.String(); got != tt.want {
			t.Errorf("Mode(%d).String() = %q; want %q", uint8(tt.mode), got, tt.want)
		}
	}
}

func TestGlyphsString(t *testing.T) {
	tests := []struct {
		glyphs Glyphs
		want   string
	}{
		{Unicode, "unicode"},
		{ASCII, "ascii"},
		{Glyphs(9), "Glyphs(9)"},
	}

	for _, tt := range tests {
		if got := tt.glyphs.String(); got != tt.want {
			t.Errorf("Glyphs(%d).String() = %q; want %q", uint8(tt.glyphs), got, tt.want)
		}
	}
}

func TestZeroValues(t *testing.T) {
	var c Capabilities
	if c.Mode != Static || c.Glyphs != Unicode {
		t.Errorf("Capabilities{} = %+v; want Mode %v and Glyphs %v", c, Static, Unicode)
	}
}

func TestSameTerminalNonFile(t *testing.T) {
	var buf bytes.Buffer

	if SameTerminal(&buf, &buf) {
		t.Errorf("SameTerminal(buffer, buffer) = true; want false")
	}

	if SameTerminal(nil, nil) {
		t.Errorf("SameTerminal(nil, nil) = true; want false")
	}
}

func TestTaskbarProgress(t *testing.T) {
	for env, want := range map[string]bool{
		"WT_SESSION=1":           true,
		"ConEmuANSI=ON":          true,
		"ConEmuANSI=OFF":         false,
		"TERM_PROGRAM=ghostty":   true,
		"TERM_PROGRAM=iTerm.app": false,
		"":                       false,
	} {
		key, value, _ := strings.Cut(env, "=")

		if got := TaskbarProgress(mapEnv(map[string]string{key: value})); got != want {
			t.Errorf("TaskbarProgress(%s) = %t; want %t", env, got, want)
		}
	}
}
