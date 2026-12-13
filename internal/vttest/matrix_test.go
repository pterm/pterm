package vttest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVariants(t *testing.T) {
	want := []string{"truecolor-dark", "truecolor-light", "256color", "16color", "nocolor", "ascii", "narrow"}

	got := Variants()
	if len(got) != len(want) {
		t.Fatalf("len(Variants()) = %d; want %d", len(got), len(want))
	}

	for i, v := range got {
		if v.Name != want[i] {
			t.Errorf("Variants()[%d].Name = %q; want %q", i, v.Name, want[i])
		}

		if sanitize(v.Name) != v.Name {
			t.Errorf("Variants()[%d].Name = %q is not a safe file name", i, v.Name)
		}
	}

	Variants()[0].Name = "changed"
	if Variants()[0].Name != want[0] {
		t.Error("changing the result of Variants() changed the next result")
	}
}

func TestMatrix(t *testing.T) {
	var seen []string

	Matrix(t, "status", func(t *testing.T, v Variant) string {
		seen = append(seen, t.Name())

		glyph := "✔"
		if v.ASCII {
			glyph = "+"
		}

		if v.Colors == NoColor {
			return fmt.Sprintf("%s Saved (%d columns)", glyph, v.Width)
		}

		return fmt.Sprintf("\x1b[32m%s\x1b[0m Saved (%d columns, light %v)", glyph, v.Width, v.Light)
	})

	for i, v := range Variants() {
		want := "TestMatrix/" + v.Name
		if i >= len(seen) || seen[i] != want {
			t.Errorf("render call %d ran in %q; want %q", i, seen, want)
		}

		file := filepath.Join(GoldenDir, "TestMatrix", "status", v.Name+".golden")
		if _, err := os.Stat(file); err != nil {
			t.Errorf("golden file for variant %q: %v", v.Name, err)
		}
	}
}
