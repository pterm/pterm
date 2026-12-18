package vttest

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// GoldenDir is the directory, relative to the package under test, that holds
// golden files.
const GoldenDir = "testdata"

// defineUpdateFlag defines the -update flag unless the test binary already
// has one, which Golden then reads. It runs from [VerifyNoLeaks] and not at
// init: ptermtest imports this package, and a flag defined at init would
// make a user's test package that defines -update itself panic at start.
func defineUpdateFlag() {
	if flag.Lookup("update") == nil {
		flag.Bool("update", false, "rewrite golden files with the current output (ignored when CI is set)")
	}
}

// UpdateEnv is the environment variable that, set to 1, rewrites golden
// files like the -update flag. It reaches every package of a go test run,
// including those whose TestMain does not call [VerifyNoLeaks] and so
// reject -update.
const UpdateEnv = "PTERM_UPDATE_GOLDEN"

// The two variables are read once, when the test binary starts. A package
// that clears its environment in TestMain, so that nothing of the machine
// reaches its tests, would otherwise switch updating off and hide CI.
var (
	updateSet = os.Getenv(UpdateEnv) == "1"
	ciSet     = os.Getenv("CI") != ""
)

func updating() bool {
	if updateSet {
		return true
	}

	f := flag.Lookup("update")

	return f != nil && f.Value.String() == "true"
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// golden is the configuration behind [Golden]. Tests of the harness itself
// point it at a temporary directory and set update and ci directly.
type golden struct {
	dir    string
	update bool
	ci     bool
}

func defaultGolden() golden {
	return golden{dir: GoldenDir, update: updating(), ci: ciSet}
}

// Golden compares got with the golden file testdata/<TestName>/<name>.golden
// and reports a unified diff when they differ. Subtests get nested
// directories, and a slash in name nests further.
//
// The file holds the [Visible] form of got followed by one newline. Golden
// writes the file instead of failing when the tests run with the -update flag
// or with PTERM_UPDATE_GOLDEN=1 (see [UpdateEnv]); both are ignored when the
// CI environment variable is set. The flag exists in every test binary that
// imports vttest, so go test ./... -update fails in packages that do not;
// the environment variable works for any set of packages:
//
//	PTERM_UPDATE_GOLDEN=1 go test ./...
//
// Golden marks the test as failed but lets it continue, so one run shows
// every mismatch.
func Golden(t testing.TB, name, got string) {
	t.Helper()
	defaultGolden().check(t, name, goldenRel(t.Name(), name), got)
}

// GoldenPath returns the path [Golden] uses for name in the current test.
func GoldenPath(t testing.TB, name string) string {
	return filepath.Join(GoldenDir, goldenRel(t.Name(), name))
}

func goldenRel(test, name string) string {
	parts := make([]string, 0, strings.Count(test, "/")+strings.Count(name, "/")+2)
	for p := range strings.SplitSeq(test+"/"+name, "/") {
		parts = append(parts, sanitize(p))
	}

	return filepath.FromSlash(path.Join(parts...) + ".golden")
}

// sanitize turns one path segment into a name that is valid on every
// operating system and cannot climb out of the golden directory.
func sanitize(seg string) string {
	seg = unsafeName.ReplaceAllString(seg, "_")
	if seg == "" || strings.Trim(seg, ".") == "" {
		return "_" + seg
	}

	return seg
}

func (g golden) check(t testing.TB, name, rel, got string) {
	t.Helper()

	file := filepath.Join(g.dir, rel)

	encoded := Visible(got) + "\n"

	stored, err := os.ReadFile(file) // #nosec G304 -- the path is built from the test name
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Golden(%q): %v", name, err)
		return
	}

	missing := err != nil
	want := strings.ReplaceAll(string(stored), "\r\n", "\n")

	if !missing && want == encoded {
		return
	}

	if g.update && !g.ci {
		if err := writeGolden(file, encoded); err != nil {
			t.Errorf("Golden(%q): %v", name, err)
			return
		}

		t.Logf("updated golden file %s", file)

		return
	}

	hint := "run the test with -update or " + UpdateEnv + "=1 to accept the change"
	if g.update && g.ci {
		hint = "-update and " + UpdateEnv + " are ignored because CI is set"
	}

	saveArtifact(t, rel, got)

	if missing {
		t.Errorf("Golden(%q): golden file %s does not exist; %s", name, file, hint)
		return
	}

	t.Errorf("Golden(%q): output differs from %s (-want +got):\n%s%s", name, file, Diff(strings.TrimSuffix(want, "\n"), Visible(got)), hint)
}

func writeGolden(file, content string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return fmt.Errorf("creating golden directory: %w", err)
	}

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		return fmt.Errorf("writing golden file: %w", err)
	}

	return nil
}

// saveArtifact keeps the raw output of a failed comparison in the test's
// artifact directory, so a CI run with -artifacts uploads what it rendered.
func saveArtifact(t testing.TB, rel, got string) {
	t.Helper()

	f := flag.Lookup("test.artifacts")
	if f == nil || f.Value.String() != "true" {
		return
	}

	file := filepath.Join(t.ArtifactDir(), filepath.Base(rel))
	if err := writeGolden(file, got); err != nil {
		t.Logf("saving artifact: %v", err)
		return
	}

	t.Logf("raw output saved to %s", file)
}
