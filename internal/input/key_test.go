package input

import (
	"reflect"
	"testing"

	"atomicgo.dev/keyboard/keys"
)

func TestKeysOf(t *testing.T) {
	tests := []struct {
		name string
		in   keys.Key
		want []Key
	}{
		{"character", keys.Key{Code: keys.RuneKey, Runes: []rune("y")}, []Key{{Name: "y", Text: "y"}}},
		{"run of characters", keys.Key{Code: keys.RuneKey, Runes: []rune("jk")}, []Key{{Name: "j", Text: "j"}, {Name: "k", Text: "k"}}},
		{"alt and a character", keys.Key{Code: keys.RuneKey, Runes: []rune("b"), AltPressed: true}, []Key{{Name: "alt+b"}}},
		{"space", keys.Key{Code: keys.Space, Runes: []rune(" ")}, []Key{{Name: "space", Text: " "}}},
		{"alt and space", keys.Key{Code: keys.Space, AltPressed: true}, []Key{{Name: "alt+space"}}},
		{"enter", keys.Key{Code: keys.Enter}, []Key{{Name: "enter"}}},
		{"alt and enter", keys.Key{Code: keys.Enter, AltPressed: true}, []Key{{Name: "alt+enter"}}},
		{"escape", keys.Key{Code: keys.Escape}, []Key{{Name: "esc"}}},
		{"ctrl and a letter", keys.Key{Code: keys.CtrlD}, []Key{{Name: "ctrl+d"}}},
		{"arrow", keys.Key{Code: keys.Up}, []Key{{Name: "up"}}},
		{"ctrl and shift and an arrow", keys.Key{Code: keys.CtrlShiftLeft}, []Key{{Name: "ctrl+shift+left"}}},
		{"function key", keys.Key{Code: keys.F5}, []Key{{Name: "f5"}}},
		{"backspace", keys.Key{Code: keys.Backspace}, []Key{{Name: "backspace"}}},
		{"paste", keys.Key{Code: keys.RuneKey, Runes: []rune("y\r\x1b"), Paste: true}, []Key{{Text: "y\r\x1b", Paste: true}}},
		{"unknown code", keys.Key{Code: keys.KeyCode(-1000)}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keysOf(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keysOf(%+v) = %+v; want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestValidName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"enter", true},
		{"esc", true},
		{"pgdown", true},
		{"shift+tab", true},
		{"f1", true},
		{"f20", true},
		{"j", true},
		{"J", true},
		{"?", true},
		{"ä", true},
		{"ctrl+a", true},
		{"ctrl+z", true},
		{"alt+enter", true},
		{"alt+j", true},
		{"alt+ctrl+a", true},
		{"shift+up", true},
		{"ctrl+left", true},
		{"ctrl+shift+right", true},
		{"ctrl+c", true},
		{"", false},
		{"escape", false},
		{"return", false},
		{"Enter", false},
		{"f0", false},
		{"f21", false},
		{"f01", false},
		{"ctrl+A", false},
		{"ctrl+1", false},
		{"ctrl+", false},
		{"alt+", false},
		{"shift+a", false},
		{"ctrl+shift+a", false},
		{"jk", false},
	}

	for _, tt := range tests {
		if got := ValidName(tt.name); got != tt.want {
			t.Errorf("ValidName(%q) = %t; want %t", tt.name, got, tt.want)
		}
	}
}
