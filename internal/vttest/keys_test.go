package vttest

import (
	"strings"
	"testing"
)

func TestKeyBytes(t *testing.T) {
	tests := []struct {
		name string
		got  Keys
		want string
	}{
		{"Enter", Enter, "\r"},
		{"Tab", Tab, "\t"},
		{"ShiftTab", ShiftTab, "\x1b[Z"},
		{"Backspace", Backspace, "\x7f"},
		{"Delete", Delete, "\x1b[3~"},
		{"Escape", Escape, "\x1b"},
		{"Up", Up, "\x1b[A"},
		{"Down", Down, "\x1b[B"},
		{"Right", Right, "\x1b[C"},
		{"Left", Left, "\x1b[D"},
		{"Home", Home, "\x1b[H"},
		{"End", End, "\x1b[F"},
		{"PageUp", PageUp, "\x1b[5~"},
		{"PageDown", PageDown, "\x1b[6~"},
		{"CtrlC", CtrlC, "\x03"},
		{"CtrlD", CtrlD, "\x04"},
		{`Ctrl('a')`, Ctrl('a'), "\x01"},
		{`Ctrl('W')`, Ctrl('W'), "\x17"},
		{`Alt("b")`, Alt("b"), "\x1bb"},
		{`Type("hi\n")`, Type("hi\n"), "hi\r"},
		{`Paste("a\nb")`, Paste("a\nb"), "\x1b[200~a\nb\x1b[201~"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.got) != tt.want {
				t.Errorf("%s = %q; want %q", tt.name, tt.got, tt.want)
			}
		})
	}
}

func TestSplitKeys(t *testing.T) {
	long := strings.Repeat("pasted text ", 500)

	tests := []struct {
		in   Keys
		want []string
	}{
		{Type("abc"), []string{"a", "b", "c"}},
		{Type("ä🙂"), []string{"ä", "🙂"}},
		{Up + Down + Enter, []string{"\x1b[A", "\x1b[B", "\r"}},
		{Delete + PageDown + ShiftTab, []string{"\x1b[3~", "\x1b[6~", "\x1b[Z"}},
		{"\x1bOA\x1bOP", []string{"\x1bOA", "\x1bOP"}},
		{Alt("x") + Alt("ö"), []string{"\x1bx", "\x1bö"}},
		{Escape, []string{"\x1b"}},
		{Type("a") + Paste(long) + Enter, []string{"a", string(Paste(long)), "\r"}},
		{"\x1b]11;rgb:0000/0000/0000\x07\x1b[1;3R", []string{"\x1b]11;rgb:0000/0000/0000\x07", "\x1b[1;3R"}},
		{CtrlC + Ctrl('d'), []string{"\x03", "\x04"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.in), func(t *testing.T) {
			got := splitKeys(string(tt.in))
			if strings.Join(got, "|") != strings.Join(tt.want, "|") || len(got) != len(tt.want) {
				t.Errorf("splitKeys(%q) = %q; want %q", Visible(string(tt.in)), got, tt.want)
			}
		})
	}
}
