package input

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"atomicgo.dev/keyboard"
	"atomicgo.dev/keyboard/keys"
)

// collect listens on s until it has n keys or the listener ends, and
// returns the keys and the error of Listen.
func collect(ctx context.Context, s *Source, n int) ([]Key, error) {
	var got []Key

	err := s.Listen(ctx, func(k Key) (bool, error) {
		got = append(got, k)

		return len(got) == n, nil
	})

	return got, err
}

func TestSourceScript(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		n       int
		want    []Key
		wantErr error
	}{
		{"typed text and enter", "ab\r", 3, []Key{{Name: "a", Text: "a"}, {Name: "b", Text: "b"}, {Name: "enter"}}, nil},
		{"line feed is enter", "a\n", 2, []Key{{Name: "a", Text: "a"}, {Name: "enter"}}, nil},
		{"escape in the middle", "\x1b[27uy", 2, []Key{{Name: "esc"}, {Name: "y", Text: "y"}}, nil},
		{"escape at the end", "\x1b", 1, []Key{{Name: "esc"}}, nil},
		{"arrows", "\x1b[A\x1b[B", 2, []Key{{Name: "up"}, {Name: "down"}}, nil},
		{"ctrl+c", "\x03", 1, []Key{{Name: Interrupt}}, nil},
		{"paste", "\x1b[200~y\rn\x1b[201~", 1, []Key{{Text: "y\rn", Paste: true}}, nil},
		{"input ends first", "a", 2, []Key{{Name: "a", Text: "a"}}, ErrClosed},
		{"empty input", "", 1, nil, ErrClosed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewSource(strings.NewReader(tt.script))

			got, err := collect(context.Background(), s, tt.n)
			if !reflect.DeepEqual(got, tt.want) || !errors.Is(err, tt.wantErr) {
				t.Errorf("Listen(%q) = %+v, %v; want %+v, %v", tt.script, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestSourceKeepsInputForTheNextListener(t *testing.T) {
	s := NewSource(strings.NewReader("y\rsecond\r"))

	first, err := collect(context.Background(), s, 1)
	if err != nil || len(first) != 1 || first[0].Name != "y" {
		t.Fatalf("first Listen = %+v, %v; want the key y", first, err)
	}

	second, err := collect(context.Background(), s, 8)
	if err != nil {
		t.Fatalf("second Listen: %v", err)
	}

	var typed strings.Builder
	for _, k := range second {
		typed.WriteString(k.Name + " ")
	}

	if got, want := typed.String(), "enter s e c o n d enter "; got != want {
		t.Errorf("second Listen read %q; want %q", got, want)
	}
}

func TestSourceStopsOnCallbackError(t *testing.T) {
	s := NewSource(strings.NewReader("ab"))
	boom := errors.New("boom")

	err := s.Listen(context.Background(), func(Key) (bool, error) { return false, boom })
	if !errors.Is(err, boom) {
		t.Errorf("Listen = %v; want %v", err, boom)
	}

	// The key after the one that failed is still there.
	got, err := collect(context.Background(), s, 1)
	if err != nil || len(got) != 1 || got[0].Name != "b" {
		t.Errorf("next Listen = %+v, %v; want the key b", got, err)
	}
}

// blocking is an input that yields nothing until it is closed.
type blocking struct {
	closed chan struct{}
}

func (b blocking) Read([]byte) (int, error) {
	<-b.closed

	return 0, io.EOF
}

func TestSourceContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in := blocking{closed: make(chan struct{})}
		defer close(in.closed)

		s := NewSource(in)

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		start := time.Now()

		_, err := collect(ctx, s, 1)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Listen = %v; want %v", err, context.DeadlineExceeded)
		}

		if waited := time.Since(start); waited != time.Second {
			t.Errorf("Listen returned after %v; want 1s", waited)
		}

		done, stop := context.WithCancel(context.Background())
		stop()

		if _, err := collect(done, s, 1); !errors.Is(err, context.Canceled) {
			t.Errorf("Listen with a done context = %v; want %v", err, context.Canceled)
		}
	})
}

func TestSourceTakesTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in := blocking{closed: make(chan struct{})}
		s := NewSource(in)

		first := make(chan error, 1)

		go func() {
			_, err := collect(context.Background(), s, 1)
			first <- err
		}()

		synctest.Wait()

		// A second listener waits for its turn, and gives up with its
		// context.
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		if _, err := collect(ctx, s, 1); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("second Listen = %v; want %v", err, context.DeadlineExceeded)
		}

		close(in.closed)

		if err := <-first; !errors.Is(err, ErrClosed) {
			t.Errorf("first Listen = %v; want %v", err, ErrClosed)
		}
	})
}

func TestSourceUnread(t *testing.T) {
	s := NewSource(strings.NewReader("abc"))

	turn, err := s.Take(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// The listener takes a and b and uses only a.
	got, err := listenTurn(turn, 2)
	if err != nil || len(got) != 2 {
		t.Fatalf("Listen = %+v, %v; want two keys", got, err)
	}

	turn.Unread(got[1:]...)
	turn.Release()
	turn.Release()

	next, err := collect(context.Background(), s, 2)

	names := make([]string, 0, len(next))
	for _, k := range next {
		names = append(names, k.Name)
	}

	if err != nil || strings.Join(names, " ") != "b c" {
		t.Errorf("next Listen = %q, %v; want b c", names, err)
	}
}

// listenTurn listens on the turn until it has n keys.
func listenTurn(turn *Turn, n int) ([]Key, error) {
	var got []Key

	err := turn.Listen(context.Background(), func(k Key) (bool, error) {
		got = append(got, k)

		return len(got) == n, nil
	})

	return got, err
}

func TestSourceTakeWithDoneContext(t *testing.T) {
	s := NewSource(strings.NewReader("a"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := s.Take(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Take with a done context = %v; want %v", err, context.Canceled)
	}

	// The turn is still free.
	if got, err := collect(context.Background(), s, 1); err != nil || len(got) != 1 {
		t.Errorf("Listen after Take failed = %+v, %v; want the key a", got, err)
	}
}

func TestSourceOfTheTerminalIsShared(t *testing.T) {
	terminal := strings.NewReader("")

	defer func(f func(io.Reader) bool) { stdinTerminal = f }(stdinTerminal)

	stdinTerminal = func(r io.Reader) bool { return r == terminal }

	if a, b := NewSource(terminal), NewSource(terminal); a != b {
		t.Errorf("two sources of the terminal on stdin differ; want one for the process")
	}

	other := strings.NewReader("")
	if c, d := NewSource(other), NewSource(other); c == d {
		t.Errorf("two sources of a reader that is no terminal are the same; want one each")
	}
}

func TestSourceKeepsTheRestOfARun(t *testing.T) {
	// The terminal on stdin delivers characters typed in one read as one
	// run. A test binary has no terminal there; the keyboard module then
	// waits for simulated key presses.
	s := &Source{turn: make(chan struct{}, 1)}

	go func() {
		// The error is that of the context, which is never done.
		_ = keyboard.SimulateKeyPress(keys.Key{Code: keys.RuneKey, Runes: []rune("abc")})
	}()

	first, err := collect(context.Background(), s, 1)
	if err != nil || len(first) != 1 || first[0].Name != "a" {
		t.Fatalf("first Listen = %+v, %v; want the key a", first, err)
	}

	// Without the rest the listener would wait for keys that never come.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	second, err := collect(ctx, s, 2)
	if err != nil || len(second) != 2 || second[0].Name != "b" || second[1].Name != "c" {
		t.Errorf("second Listen = %+v, %v; want the keys b and c", second, err)
	}
}
