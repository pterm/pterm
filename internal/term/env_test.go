package term

import "testing"

func TestEnvEnabled(t *testing.T) {
	tests := []struct {
		value string
		set   bool
		want  bool
	}{
		{set: false, want: false},
		{value: "", set: true, want: false},
		{value: "   ", set: true, want: false},
		{value: "0", set: true, want: false},
		{value: "false", set: true, want: false},
		{value: "FALSE", set: true, want: false},
		{value: "no", set: true, want: false},
		{value: "off", set: true, want: false},
		{value: "1", set: true, want: true},
		{value: "true", set: true, want: true},
		{value: "yes", set: true, want: true},
		{value: "claude-code_2-1-346_agent", set: true, want: true},
	}

	for _, tt := range tests {
		env := mapEnv(map[string]string{})
		if tt.set {
			env = mapEnv(map[string]string{"KEY": tt.value})
		}

		if got := env.enabled("KEY"); got != tt.want {
			t.Errorf("enabled(KEY=%q, set %v) = %v; want %v", tt.value, tt.set, got, tt.want)
		}
	}
}

func TestEnvAgent(t *testing.T) {
	tests := []struct {
		env       map[string]string
		wantKey   string
		wantValue string
	}{
		{env: nil},
		{env: map[string]string{"AI_AGENT": ""}},
		{env: map[string]string{"AI_AGENT": "0"}},
		{env: map[string]string{"AI_AGENT": "false"}},
		{env: map[string]string{"AGENT": "no"}},
		{env: map[string]string{"AI_AGENT": "claude-code"}, wantKey: "AI_AGENT", wantValue: "claude-code"},
		{env: map[string]string{"AI_AGENT": " cursor "}, wantKey: "AI_AGENT", wantValue: "cursor"},
		{env: map[string]string{"AGENT": "amp"}, wantKey: "AGENT", wantValue: "amp"},
		{env: map[string]string{"AGENT": "1"}, wantKey: "AGENT", wantValue: "1"},
		{env: map[string]string{"CLAUDECODE": "1"}, wantKey: "CLAUDECODE", wantValue: "1"},
		{env: map[string]string{"CURSOR_AGENT": "1"}, wantKey: "CURSOR_AGENT", wantValue: "1"},
		{env: map[string]string{"GEMINI_CLI": "1"}, wantKey: "GEMINI_CLI", wantValue: "1"},
		{env: map[string]string{"CODEX_CI": "1"}, wantKey: "CODEX_CI", wantValue: "1"},
		{env: map[string]string{"CODEX_THREAD_ID": "th_1"}, wantKey: "CODEX_THREAD_ID", wantValue: "th_1"},
		{env: map[string]string{"CODEX_SANDBOX": "seatbelt"}, wantKey: "CODEX_SANDBOX", wantValue: "seatbelt"},
		{env: map[string]string{"COPILOT_CLI": "1"}, wantKey: "COPILOT_CLI", wantValue: "1"},
		{env: map[string]string{"AUGMENT_AGENT": "1"}, wantKey: "AUGMENT_AGENT", wantValue: "1"},
		{env: map[string]string{"CLINE_ACTIVE": "true"}, wantKey: "CLINE_ACTIVE", wantValue: "true"},
		{env: map[string]string{"QWEN_CODE": "1"}, wantKey: "QWEN_CODE", wantValue: "1"},
		{env: map[string]string{"OPENCODE": "1"}, wantKey: "OPENCODE", wantValue: "1"},
		{env: map[string]string{"GOOSE_TERMINAL": "1"}, wantKey: "GOOSE_TERMINAL", wantValue: "1"},
		{env: map[string]string{"AMP_CURRENT_THREAD_ID": "T-1"}, wantKey: "AMP_CURRENT_THREAD_ID", wantValue: "T-1"},
		{env: map[string]string{"ANTIGRAVITY_AGENT": "1"}, wantKey: "ANTIGRAVITY_AGENT", wantValue: "1"},
		{env: map[string]string{"TRAE_AI_SHELL_ID": "42"}, wantKey: "TRAE_AI_SHELL_ID", wantValue: "42"},
		{
			env:     map[string]string{"AI_AGENT": "claude-code", "CLAUDECODE": "1", "AGENT": "amp"},
			wantKey: "AI_AGENT", wantValue: "claude-code",
		},
		{
			env:     map[string]string{"AI_AGENT": "0", "CLAUDECODE": "1"},
			wantKey: "CLAUDECODE", wantValue: "1",
		},
	}

	for _, tt := range tests {
		key, value, ok := mapEnv(tt.env).agent()
		if key != tt.wantKey || value != tt.wantValue || ok != (tt.wantKey != "") {
			t.Errorf("agent(%v) = %q, %q, %v; want %q, %q, %v",
				tt.env, key, value, ok, tt.wantKey, tt.wantValue, tt.wantKey != "")
		}
	}
}

func TestEnvLocale(t *testing.T) {
	tests := []struct {
		env       map[string]string
		wantKey   string
		wantValue string
	}{
		{env: nil},
		{env: map[string]string{"LANG": ""}},
		{env: map[string]string{"LANG": "C"}, wantKey: "LANG", wantValue: "C"},
		{env: map[string]string{"LC_CTYPE": "C.UTF-8", "LANG": "C"}, wantKey: "LC_CTYPE", wantValue: "C.UTF-8"},
		{env: map[string]string{"LC_ALL": "C", "LC_CTYPE": "C.UTF-8", "LANG": "en_US.UTF-8"}, wantKey: "LC_ALL", wantValue: "C"},
		{env: map[string]string{"LC_ALL": "", "LANG": "de_DE.UTF-8"}, wantKey: "LANG", wantValue: "de_DE.UTF-8"},
	}

	for _, tt := range tests {
		key, value, ok := mapEnv(tt.env).locale()
		if key != tt.wantKey || value != tt.wantValue || ok != (tt.wantKey != "") {
			t.Errorf("locale(%v) = %q, %q, %v; want %q, %q, %v",
				tt.env, key, value, ok, tt.wantKey, tt.wantValue, tt.wantKey != "")
		}
	}
}

func TestIsUTF8(t *testing.T) {
	tests := []struct {
		locale string
		want   bool
	}{
		{"en_US.UTF-8", true},
		{"C.UTF-8", true},
		{"C.utf8", true},
		{"de_DE.utf-8@euro", true},
		{"UTF-8", true},
		{"C", false},
		{"POSIX", false},
		{"en_US", false},
		{"en_US.ISO-8859-1", false},
		{"ja_JP.eucJP", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := isUTF8(tt.locale); got != tt.want {
			t.Errorf("isUTF8(%q) = %v; want %v", tt.locale, got, tt.want)
		}
	}
}

func TestEnvCells(t *testing.T) {
	tests := []struct {
		value string
		want  int
	}{
		{"", 0},
		{"80", 80},
		{" 120 ", 120},
		{"1", 1},
		{"65535", 65535},
		{"65536", 0},
		{"0", 0},
		{"-4", 0},
		{"80px", 0},
		{"8e1", 0},
	}

	for _, tt := range tests {
		env := mapEnv(map[string]string{"COLUMNS": tt.value})
		if got := env.cells("COLUMNS"); got != tt.want {
			t.Errorf("cells(COLUMNS=%q) = %d; want %d", tt.value, got, tt.want)
		}
	}
}

func TestNilEnvReadsProcessEnvironment(t *testing.T) {
	t.Setenv("PTERM_TERM_TEST", " set ")

	if got := Env(nil).get("PTERM_TERM_TEST"); got != "set" {
		t.Errorf("Env(nil).get(%q) = %q; want %q", "PTERM_TERM_TEST", got, "set")
	}
}
