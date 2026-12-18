package term

import (
	"os"
	"strconv"
	"strings"
)

// Env looks up an environment variable the way [os.LookupEnv] does. A nil
// Env reads the process environment.
type Env func(key string) (value string, ok bool)

// get returns the value of key without surrounding space, or "" when key is
// unset.
func (e Env) get(key string) string {
	lookup := e
	if lookup == nil {
		lookup = os.LookupEnv
	}

	value, _ := lookup(key)

	return strings.TrimSpace(value)
}

// enabled reports whether key is set to a value that switches something on.
// An empty value and the usual spellings of "off" count as unset, so CI=false
// does not mean CI.
func (e Env) enabled(key string) bool {
	switch strings.ToLower(e.get(key)) {
	case "", "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// Agent reports whether env marks the process as run by an AI coding agent.
func Agent(env Env) bool {
	_, _, ok := env.agent()

	return ok
}

// agent returns the first variable that marks the process as run by an AI
// coding agent, together with its value.
func (e Env) agent() (key, value string, ok bool) {
	// AI_AGENT is the cross-vendor convention and AGENT its older form. The
	// others are set by a single harness each, for the harnesses that do not
	// set AI_AGENT, or did not in earlier releases.
	//
	// CLAUDECODE is not in the list: Claude Code also sets it in terminals
	// where a person types, and it sets AI_AGENT when an agent runs.
	keys := []string{
		"AI_AGENT",
		"AGENT",
		"CURSOR_AGENT",
		"GEMINI_CLI",
		"CODEX_CI",
		"CODEX_THREAD_ID",
		"CODEX_SANDBOX",
		"COPILOT_CLI",
		"AUGMENT_AGENT",
		"CLINE_ACTIVE",
		"QWEN_CODE",
		"OPENCODE",
		"GOOSE_TERMINAL",
		"AMP_CURRENT_THREAD_ID",
		"ANTIGRAVITY_AGENT",
		"TRAE_AI_SHELL_ID",
	}

	for _, key := range keys {
		if e.enabled(key) {
			return key, e.get(key), true
		}
	}

	return "", "", false
}

// locale returns the variable that sets the character encoding under POSIX
// precedence (LC_ALL over LC_CTYPE over LANG) and its value. ok is false when
// none is set.
func (e Env) locale() (key, value string, ok bool) {
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if value := e.get(key); value != "" {
			return key, value, true
		}
	}

	return "", "", false
}

// cells parses key as a number of character cells. Values outside 1 to
// 65535, the range of a terminal's window size fields, count as unset and
// return 0.
func (e Env) cells(key string) int {
	n, err := strconv.Atoi(e.get(key))
	if err != nil || n < 1 || n > 1<<16-1 {
		return 0
	}

	return n
}

// isUTF8 reports whether locale names the UTF-8 encoding, as in
// "en_US.UTF-8", "C.utf8" or "de_DE.UTF-8@euro".
func isUTF8(locale string) bool {
	locale = strings.ReplaceAll(strings.ToLower(locale), "-", "")

	return strings.Contains(locale, "utf8")
}

// setting formats an environment variable for a decision reason. The value is
// quoted because it comes from outside and may hold control characters.
func setting(key, value string) string {
	return key + "=" + strconv.Quote(value)
}
