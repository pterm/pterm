package pterm

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/vttest"
)

// odd is a validator that wants an odd number.
func odd(n int) error {
	if n%2 == 0 {
		return errors.New("use an odd number of replicas")
	}

	return nil
}

func TestNumberInputEndings(t *testing.T) {
	enter := []vttest.Keys{vttest.Enter}

	tests := []struct {
		name       string
		input      NumberInput[int]
		keys       []vttest.Keys
		want       int
		wantErr    error
		wantScreen string
	}{
		{"typed", NewNumberInput[int]("Port"), keys(typed("8080"), enter), 8080, nil, "✓ Port  8080"},
		{"negative", NewNumberInput[int]("Offset"), keys(typed("-12"), enter), -12, nil, "✓ Offset  -12"},
		{"letters are not taken", NewNumberInput[int]("Port"), keys(typed("8a0.8-0"), enter), 8080, nil, "✓ Port  8080"},
		{"minus only in front", NewNumberInput[int]("Offset"), keys(typed("1-2"), []vttest.Keys{vttest.Home, "-", vttest.Enter}), -12, nil, "✓ Offset  -12"},
		{"empty takes the default", NewNumberInput[int]("Port").WithDefault(8080), enter, 8080, nil, "✓ Port  8080"},
		{"empty without a default stays", NewNumberInput[int]("Port"), keys(enter, typed("1"), enter), 1, nil, "✓ Port  1"},
		{"up from empty starts at the default", NewNumberInput[int]("Port").WithDefault(8080), []vttest.Keys{vttest.Up, vttest.Up, vttest.Enter}, 8082, nil, "✓ Port  8082"},
		{"down from empty", NewNumberInput[int]("Level"), []vttest.Keys{vttest.Down, vttest.Enter}, -1, nil, "✓ Level  -1"},
		{"step", NewNumberInput[int]("Replicas").WithStep(5), keys(typed("3"), []vttest.Keys{vttest.Up, vttest.Up, vttest.Enter}), 13, nil, "✓ Replicas  13"},
		{"step of zero is one", NewNumberInput[int]("Replicas").WithStep(0), []vttest.Keys{vttest.Up, vttest.Enter}, 1, nil, "✓ Replicas  1"},
		{"up stops at the range", NewNumberInput[int]("Replicas").WithRange(1, 3), keys(typed("2"), []vttest.Keys{vttest.Up, vttest.Up, vttest.Up, vttest.Enter}), 3, nil, "✓ Replicas  3"},
		{"down from empty into the range", NewNumberInput[int]("Replicas").WithRange(1, 3), []vttest.Keys{vttest.Down, vttest.Enter}, 1, nil, "✓ Replicas  1"},
		{"out of range stays", NewNumberInput[int]("Replicas").WithRange(1, 10), keys(typed("12"), enter, []vttest.Keys{vttest.Backspace}, enter), 1, nil, "✓ Replicas  1"},
		{"validation", NewNumberInput[int]("Replicas").WithValidate(odd), keys(typed("4"), enter, []vttest.Keys{vttest.Up}, enter), 5, nil, "✓ Replicas  5"},
		{"high below low is no range", NewNumberInput[int]("N").WithRange(5, 1), keys(typed("9"), enter), 9, nil, "✓ N  9"},
		{"overflow stays", NewNumberInput[int]("N"), keys(typed("99999999999999999999"), enter, []vttest.Keys{vttest.Ctrl('u')}, typed("7"), enter), 7, nil, "✓ N  7"},
		{"esc", NewNumberInput[int]("Port").WithDefault(80), []vttest.Keys{escKey}, 80, ErrCanceled, "▲ Port  canceled"},
		{"ctrl+c", NewNumberInput[int]("Port"), []vttest.Keys{vttest.CtrlC}, 0, ErrInterrupted, "▲ Port  canceled"},
		{"input closed", NewNumberInput[int]("Port"), typed("1"), 0, ErrInputClosed, ""},
		{"own keys", NewNumberInput[int]("N").WithKeyMap(NewKeyMap().WithBinding(ActionUp, "k")), []vttest.Keys{"k", "k", vttest.Enter}, 2, nil, "✓ N  2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := scripted(t, tt.keys, func(out *Output) {
					n, err := tt.input.WithOutput(out).Show()
					if n != tt.want || !errors.Is(err, tt.wantErr) {
						t.Errorf("Show after %q = %d, %v; want %d, %v", tt.keys, n, err, tt.want, tt.wantErr)
					}
				})

				if got != tt.wantScreen {
					t.Errorf("screen after %q:\n%s\nwant:\n%s", tt.keys, got, tt.wantScreen)
				}
			})
		})
	}
}

func TestNumberInputTypes(t *testing.T) {
	tests := []struct {
		name string
		show func(out *Output) (string, error)
		keys []vttest.Keys
		want string
	}{
		{"float", func(out *Output) (string, error) {
			n, err := NewNumberInput[float64]("Ratio").WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, keys(typed("-0.5.5"), []vttest.Keys{vttest.Enter}), "-0.55"},
		{"float steps keep their decimals", func(out *Output) (string, error) {
			n, err := NewNumberInput[float64]("Ratio").WithDefault(0.5).WithStep(0.05).WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, []vttest.Keys{vttest.Up, vttest.Up, vttest.Up, vttest.Enter}, "0.65"},
		{"float32", func(out *Output) (string, error) {
			n, err := NewNumberInput[float32]("Ratio").WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, keys(typed("1.25"), []vttest.Keys{vttest.Up, vttest.Enter}), "2.25"},
		{"uint takes no minus", func(out *Output) (string, error) {
			n, err := NewNumberInput[uint]("Count").WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, keys(typed("-3"), []vttest.Keys{vttest.Enter}), "3"},
		{"uint8 stops at its end", func(out *Output) (string, error) {
			n, err := NewNumberInput[uint8]("Byte").WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, keys(typed("255"), []vttest.Keys{vttest.Up, vttest.Enter}), "255"},
		{"uint8 stops at zero", func(out *Output) (string, error) {
			n, err := NewNumberInput[uint8]("Byte").WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, []vttest.Keys{vttest.Down, vttest.Enter}, "0"},
		{"int8 stops at its end", func(out *Output) (string, error) {
			n, err := NewNumberInput[int8]("Small").WithOutput(out).Show()
			return fmt.Sprint(n), err
		}, keys(typed("-128"), []vttest.Keys{vttest.Down, vttest.Enter}), "-128"},
		{"named type", func(out *Output) (string, error) {
			type port uint16
			n, err := NewNumberInput[port]("Port").WithOutput(out).Show()

			return fmt.Sprint(n), err
		}, keys(typed("443"), []vttest.Keys{vttest.Enter}), "443"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				scripted(t, tt.keys, func(out *Output) {
					if got, err := tt.show(out); got != tt.want || err != nil {
						t.Errorf("Show after %q = %s, %v; want %s, nil", tt.keys, got, err, tt.want)
					}
				})
			})
		})
	}
}

func TestNumberInputOpen(t *testing.T) {
	tests := []struct {
		name    string
		input   NumberInput[int]
		keys    []vttest.Keys
		want    string
		wantCur string
	}{
		{"range", NewNumberInput[int]("Replicas").WithRange(1, 10), nil, "? Replicas  1 to 10", "12,0"},
		{"default", NewNumberInput[int]("Replicas").WithRange(1, 10).WithDefault(3), nil, "? Replicas  3", "12,0"},
		{"placeholder", NewNumberInput[int]("Replicas").WithDefault(3).WithPlaceholder("odd numbers"), nil, "? Replicas  odd numbers", "12,0"},
		{"out of range", NewNumberInput[int]("Replicas").WithRange(1, 10), keys(typed("12"), []vttest.Keys{vttest.Enter}), "? Replicas  12\n  ✗ Enter a number from 1 to 10", "14,0"},
		{"empty", NewNumberInput[int]("Replicas"), []vttest.Keys{vttest.Enter}, "? Replicas\n  ✗ Enter a whole number", "12,0"},
		{"validation", NewNumberInput[int]("Replicas").WithValidate(odd), keys(typed("4"), []vttest.Keys{vttest.Enter}), "? Replicas  4\n  ✗ use an odd number of replicas", "13,0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 80, 5)

				go func() {
					_, _ = tt.input.WithOutput(out).Show() // ends with the input
				}()

				synctest.Wait()
				vt.Send(tt.keys...)

				if got := frame(vt); got != tt.want {
					t.Errorf("open prompt:\n%s\nwant:\n%s", got, tt.want)
				}

				if cur := vt.Cursor(); strconv.Itoa(cur.X)+","+strconv.Itoa(cur.Y) != tt.wantCur {
					t.Errorf("cursor = %v; want %s", cur, tt.wantCur)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestNumberInputMessageOfType(t *testing.T) {
	tests := []struct {
		name string
		show func(out *Output)
		keys []vttest.Keys
		want string
	}{
		{"float", func(out *Output) {
			_, _ = NewNumberInput[float64]("Ratio").WithOutput(out).Show() // ends with the input
		}, []vttest.Keys{"-", vttest.Enter}, "? Ratio  -\n  ✗ Enter a number"},
		{"int8", func(out *Output) {
			_, _ = NewNumberInput[int8]("Small").WithOutput(out).Show() // ends with the input
		}, []vttest.Keys{vttest.Enter}, "? Small\n  ✗ Enter a whole number from -128 to 127"},
		{"uint16 overflow", func(out *Output) {
			_, _ = NewNumberInput[uint16]("Port").WithOutput(out).Show() // ends with the input
		}, keys(typed("70000"), []vttest.Keys{vttest.Enter}), "? Port  70000\n  ✗ Enter a whole number from 0 to 65535"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 60, 5)

				go tt.show(out)

				synctest.Wait()
				vt.Send(tt.keys...)

				if got := frame(vt); got != tt.want {
					t.Errorf("open prompt:\n%s\nwant:\n%s", got, tt.want)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestNumberInputStatic(t *testing.T) {
	var buf strings.Builder

	n, err := NewNumberInput[int]("Port").WithDefault(8080).WithOutput(pinned(&buf)).Show()
	if n != 8080 || err != nil || buf.String() != "✓ Port  8080  default\n" {
		t.Errorf("Show on a static output = %d, %v, printed %q; want 8080, nil and the default line", n, err, buf.String())
	}

	snapshot(t, "TestNumberInputStatic", func(out *Output) {
		_, _ = NewNumberInput[float64]("Sample ratio").WithDefault(0.25).WithOutput(out).Show() // the default is the answer
	})
}

func TestNumberLimits(t *testing.T) {
	if lo, hi := limits[int8](); lo != -128 || hi != 127 {
		t.Errorf("limits[int8]() = %d, %d; want -128, 127", lo, hi)
	}

	if lo, hi := limits[uint16](); lo != 0 || hi != 65535 {
		t.Errorf("limits[uint16]() = %d, %d; want 0, 65535", lo, hi)
	}

	if lo, hi := limits[int64](); lo != -9223372036854775808 || hi != 9223372036854775807 {
		t.Errorf("limits[int64]() = %d, %d", lo, hi)
	}

	if _, hi := limits[float32](); hi <= 3e38 {
		t.Errorf("limits[float32]() high = %g; want the largest float32", hi)
	}
}

func TestNumberInputPaste(t *testing.T) {
	tests := []struct {
		name      string
		show      func(out *Output) (string, error)
		paste     string
		wantField string
	}{
		{"integer", showNumber[int], "8080", "? Port  8080"},
		{"line break at the end", showNumber[int], "8080\n", "? Port  8080"},
		{"decimal into an integer", showNumber[int], "1.5", "? Port\n  ✗ Enter a whole number"},
		{"exponent", showNumber[float64], "1e3", "? Port\n  ✗ Enter a number"},
		{"minus in the middle", showNumber[int], "3-4", "? Port\n  ✗ Enter a whole number"},
		{"letters", showNumber[int], "abc8080", "? Port\n  ✗ Enter a whole number"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 80, 5)

				go func() {
					_, _ = tt.show(out) // ends with the input
				}()

				synctest.Wait()
				vt.Send(vttest.Paste(tt.paste))

				if got := frame(vt); got != tt.wantField {
					t.Errorf("after a paste of %q:\n%s\nwant:\n%s", tt.paste, got, tt.wantField)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

// showNumber shows a NumberInput[N] that asks for a port and returns the
// answer as text.
func showNumber[N Number](out *Output) (string, error) {
	n, err := NewNumberInput[N]("Port").WithOutput(out).Show()

	return fmt.Sprint(n), err
}

func TestNumberInputAnswerKeepsTheDecimals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got := scripted(t, keys(typed("0.30"), []vttest.Keys{vttest.Enter}), func(out *Output) {
			if n, err := NewNumberInput[float64]("Ratio").WithOutput(out).Show(); n != 0.3 || err != nil {
				t.Errorf("Show = %v, %v; want 0.3, nil", n, err)
			}
		})

		if want := "✓ Ratio  0.30"; got != want {
			t.Errorf("answered line:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestNumberInputPasteIsLinear(t *testing.T) {
	// A paste of 1 MiB is checked once, as a whole.
	const n = 1 << 20

	var buf strings.Builder

	out := pinned(&buf)
	s := session{t: out.target(streamOut)}
	c := s.t.canvas()

	m := &numberModel[float64]{cfg: NewNumberInput[float64]("Q"), s: s, c: c, question: "Q", field: newField(c, false)}

	got := allocated(func() {
		m.Key(input.Key{Text: strings.Repeat("7", n), Paste: true})
		m.View(screenSize(80, 10))
	})

	if m.field.ed.Len() != n {
		t.Fatalf("field holds %d characters after a paste of %d", m.field.ed.Len(), n)
	}

	if limit := uint64(n) * 1024; got > limit {
		t.Errorf("a paste of %d bytes allocated %d bytes; want at most %d", n, got, limit)
	}
}

func BenchmarkNumberInputPaste(b *testing.B) {
	var buf strings.Builder

	out := pinned(&buf)
	s := session{t: out.target(streamOut)}
	c := s.t.canvas()
	paste := input.Key{Text: strings.Repeat("7", 1<<20), Paste: true}

	for b.Loop() {
		m := &numberModel[float64]{cfg: NewNumberInput[float64]("Q"), s: s, c: c, question: "Q", field: newField(c, false)}
		m.Key(paste)
	}
}

func TestNumberInputCleansCallerText(t *testing.T) {
	tests := []struct {
		name  string
		input NumberInput[int]
		keys  []vttest.Keys
	}{
		{"question", NewNumberInput[int]("Q" + promptHostile), []vttest.Keys{"4", vttest.Enter}},
		{"placeholder", NewNumberInput[int]("Q").WithPlaceholder(promptHostile).WithDefault(1), []vttest.Keys{vttest.Enter}},
		{"validator message", NewNumberInput[int]("Q").WithValidate(func(int) error { return errors.New(promptHostile) }), []vttest.Keys{"4", vttest.Enter, escKey}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 80, 5)

				done := make(chan struct{})

				go func() {
					defer close(done)

					_, _ = tt.input.WithOutput(out).Show() // every ending is fine here
				}()

				for _, k := range tt.keys {
					synctest.Wait()
					frame(vt)
					vt.Send(k)
				}

				<-done

				checkClean(t, tt.name, vt.Output())
			})
		})
	}
}
