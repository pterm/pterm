package vttest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recorder is a testing.TB that records failures instead of failing, so the
// failure paths of the harness can be tested.
type recorder struct {
	testing.TB

	name   string
	errors []string
	logs   []string
}

func (r *recorder) Helper()      {}
func (r *recorder) Name() string { return r.name }

func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func (r *recorder) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func (r *recorder) failure() string { return strings.Join(r.errors, "\n") }

func TestGoldenRel(t *testing.T) {
	tests := []struct {
		test, name, want string
	}{
		{"TestTable", "basic", "TestTable/basic.golden"},
		{"TestTable/wide_content", "basic", "TestTable/wide_content/basic.golden"},
		{"TestTable", "frames/start", "TestTable/frames/start.golden"},
		{"TestTable", "a b:c*?", "TestTable/a_b_c_.golden"},
		{"TestTable", "../escape", "TestTable/_../escape.golden"},
		{"TestTable", "", "TestTable/_.golden"},
	}
	for _, tt := range tests {
		t.Run(tt.test+"/"+tt.name, func(t *testing.T) {
			got := filepath.ToSlash(goldenRel(tt.test, tt.name))
			if got != tt.want {
				t.Errorf("goldenRel(%q, %q) = %q; want %q", tt.test, tt.name, got, tt.want)
			}
		})
	}
}

func TestGoldenPath(t *testing.T) {
	got := filepath.ToSlash(GoldenPath(t, "out"))
	if want := "testdata/TestGoldenPath/out.golden"; got != want {
		t.Errorf("GoldenPath(t, %q) = %q; want %q", "out", got, want)
	}
}

func TestGoldenMissing(t *testing.T) {
	g := golden{dir: t.TempDir()}
	r := &recorder{name: t.Name()}

	g.check(r, "out", "out.golden", "hello")

	if got := r.failure(); !strings.Contains(got, "does not exist") || !strings.Contains(got, "-update") {
		t.Errorf("check on a missing file failed with %q; want a message naming -update", got)
	}

	if _, err := os.Stat(filepath.Join(g.dir, "out.golden")); err == nil {
		t.Error("check without -update created the golden file")
	}
}

func TestGoldenCreate(t *testing.T) {
	g := golden{dir: t.TempDir(), update: true}
	r := &recorder{name: t.Name()}

	g.check(r, "out", filepath.Join("TestX", "out.golden"), "\x1b[1mbold\x1b[0m\r\n")

	if len(r.errors) != 0 {
		t.Fatalf("check with -update failed: %s", r.failure())
	}

	got := readFile(t, filepath.Join(g.dir, "TestX", "out.golden"))
	if want := "␛[1mbold␛[0m␍\n\n"; got != want {
		t.Errorf("created golden file = %q; want %q", got, want)
	}
}

func TestGoldenMatch(t *testing.T) {
	g := golden{dir: t.TempDir()}
	writeFile(t, filepath.Join(g.dir, "out.golden"), "␛[31mred␛[0m\n")

	r := &recorder{name: t.Name()}
	g.check(r, "out", "out.golden", "\x1b[31mred\x1b[0m")

	if len(r.errors) != 0 {
		t.Errorf("check on equal output failed: %s", r.failure())
	}
}

func TestGoldenMatchCRLF(t *testing.T) {
	g := golden{dir: t.TempDir()}
	writeFile(t, filepath.Join(g.dir, "out.golden"), "one\r\ntwo\r\n")

	r := &recorder{name: t.Name()}
	g.check(r, "out", "out.golden", "one\ntwo")

	if len(r.errors) != 0 {
		t.Errorf("check on a CRLF checkout failed: %s", r.failure())
	}
}

func TestGoldenMismatch(t *testing.T) {
	g := golden{dir: t.TempDir()}
	file := filepath.Join(g.dir, "out.golden")
	writeFile(t, file, "title\n␛[32m✔␛[0m saved\nend\n")

	r := &recorder{name: t.Name()}
	g.check(r, "out", "out.golden", "title\n\x1b[31m✘\x1b[0m saved\nend")

	want := "Golden(\"out\"): output differs from " + file + " (-want +got):\n" +
		"@@ -1,3 +1,3 @@\n" +
		" title\n" +
		"-␛[32m✔␛[0m saved\n" +
		"+␛[31m✘␛[0m saved\n" +
		" end\n" +
		"run the test with -update or PTERM_UPDATE_GOLDEN=1 to accept the change"
	if got := r.failure(); got != want {
		t.Errorf("check on changed output failed with\n%s\nwant\n%s", got, want)
	}

	if got := readFile(t, file); got != "title\n␛[32m✔␛[0m saved\nend\n" {
		t.Errorf("check without -update rewrote the golden file to %q", got)
	}
}

func TestGoldenUpdate(t *testing.T) {
	g := golden{dir: t.TempDir(), update: true}
	file := filepath.Join(g.dir, "out.golden")
	writeFile(t, file, "old\n")

	r := &recorder{name: t.Name()}
	g.check(r, "out", "out.golden", "new")

	if len(r.errors) != 0 {
		t.Fatalf("check with -update failed: %s", r.failure())
	}

	if got := readFile(t, file); got != "new\n" {
		t.Errorf("golden file after -update = %q; want %q", got, "new\n")
	}

	if len(r.logs) != 1 || !strings.Contains(r.logs[0], "updated") {
		t.Errorf("check with -update logged %q; want one line naming the updated file", r.logs)
	}
}

func TestGoldenUpdateIgnoredOnCI(t *testing.T) {
	g := golden{dir: t.TempDir(), update: true, ci: true}
	file := filepath.Join(g.dir, "out.golden")
	writeFile(t, file, "old\n")

	r := &recorder{name: t.Name()}
	g.check(r, "out", "out.golden", "new")

	if got := r.failure(); !strings.Contains(got, "are ignored because CI is set") {
		t.Errorf("check with -update on CI failed with %q; want a note that -update is ignored", got)
	}

	if got := readFile(t, file); got != "old\n" {
		t.Errorf("check with -update on CI rewrote the golden file to %q", got)
	}
}

func TestGolden(t *testing.T) {
	Golden(t, "styled", "\x1b[38;2;139;140;249m✔\x1b[0m Saved  \x1b[38;2;108;115;135m2 files\x1b[0m\n")
}

func readFile(t *testing.T, name string) string {
	t.Helper()

	b, err := os.ReadFile(name) // #nosec G304 -- test file in a temp dir
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
