//go:build ignore

// Command skillcheck validates the agent skills of the repository.
//
// It checks the frontmatter of every skills/*/SKILL.md and
// .agents/skills/*/SKILL.md against the Agent Skills spec: a name of at most
// 64 lowercase letters, digits and hyphens that equals the folder name, and a
// description of 1 to 1024 characters. Plain YAML values that contain ": " or
// " #" are rejected, because YAML reads them as a mapping or a comment and
// agents then fail to load the skill.
//
// It then compiles every Go code block in skills/**/*.md, in MIGRATION.md and
// in the docs of the website against the module in the current directory. A
// block with a package clause compiles as a file.
// A block with top-level declarations gets "package main" and, if it has none,
// an empty main function. Any other block becomes the body of main. goimports
// adds the imports. A block whose info string contains "nocompile", such as
// "```go nocompile", is skipped; use it for code that is wrong on purpose.
//
// Every _examples/ path the public skills name has to exist.
//
// Usage:
//
//	go run scripts/skillcheck.go -goimports-version v0.54.0
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	namePattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	topLevelDecl = regexp.MustCompile(`^(func|type|var|const|import)[ (]`)
	examplePath  = regexp.MustCompile(`_examples(/[a-z0-9_-]+)+`)
)

func main() {
	goimportsVersion := flag.String("goimports-version", "latest", "version of golang.org/x/tools/cmd/goimports")
	flag.Parse()

	skillFiles, err := skillManifests()
	if err != nil {
		fail(err)
	}

	var docs []string

	for _, root := range []string{"skills", "MIGRATION.md", "website/src/content/docs"} {
		files, err := markdownFiles(root)
		if err != nil {
			fail(err)
		}

		docs = append(docs, files...)
	}

	if len(skillFiles) == 0 && len(docs) == 0 {
		fmt.Println("No skills found, nothing to check.")

		return
	}

	var problems []string

	for _, path := range skillFiles {
		problems = append(problems, checkFrontmatter(path)...)
	}

	fmt.Printf("Checked the frontmatter of %d skills.\n", len(skillFiles))

	for _, path := range docs {
		problems = append(problems, checkExamplePaths(path)...)
	}

	blocks, err := goBlocks(docs)
	if err != nil {
		fail(err)
	}

	if len(blocks) > 0 {
		out, err := compile(blocks, *goimportsVersion)
		if err != nil {
			problems = append(problems, out)
		}
	}

	fmt.Printf("Compiled %d Go code blocks from %d Markdown files.\n", len(blocks), len(docs))

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, p)
		}

		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "skillcheck:", err)
	os.Exit(1)
}

func skillManifests() ([]string, error) {
	var files []string

	for _, pattern := range []string{"skills/*/SKILL.md", ".agents/skills/*/SKILL.md"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}

		files = append(files, matches...)
	}

	return files, nil
}

func markdownFiles(root string) ([]string, error) {
	var files []string

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !entry.IsDir() && (strings.HasSuffix(path, ".md") || strings.HasSuffix(path, ".mdx")) {
			files = append(files, path)
		}

		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return files, err
}

func checkFrontmatter(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{err.Error()}
	}

	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if lines[0] != "---" {
		return []string{path + ":1: frontmatter must start with ---"}
	}

	end := slices.Index(lines[1:], "---")
	if end < 0 {
		return []string{path + ": frontmatter has no closing ---"}
	}

	fields, problems := parseFrontmatter(path, lines[1:end+1])

	name, ok := fields["name"]
	switch {
	case !ok || name == "":
		problems = append(problems, path+": name is missing")
	case len(name) > 64 || !namePattern.MatchString(name):
		problems = append(problems, fmt.Sprintf("%s: name %q must be 1-64 lowercase letters, digits and single hyphens", path, name))
	case name != filepath.Base(filepath.Dir(path)):
		problems = append(problems, fmt.Sprintf("%s: name %q must equal the folder name %q", path, name, filepath.Base(filepath.Dir(path))))
	}

	description, ok := fields["description"]
	switch {
	case !ok || strings.TrimSpace(description) == "":
		problems = append(problems, path+": description is missing")
	case utf8.RuneCountInString(description) > 1024:
		problems = append(problems, fmt.Sprintf("%s: description has %d characters, the limit is 1024", path, utf8.RuneCountInString(description)))
	}

	return problems
}

// parseFrontmatter reads the top-level keys of a YAML mapping. It understands
// plain, quoted and block scalars and skips nested mappings such as metadata.
func parseFrontmatter(path string, lines []string) (map[string]string, []string) {
	fields := map[string]string{}

	var problems []string

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, " ") {
			continue
		}

		lineNo := i + 2

		key, value, ok := strings.Cut(line, ":")
		if !ok {
			problems = append(problems, fmt.Sprintf("%s:%d: expected \"key: value\"", path, lineNo))

			continue
		}

		value = strings.TrimSpace(value)

		switch {
		case strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">"):
			var block []string
			for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.TrimSpace(lines[i+1]) == "") {
				i++
				block = append(block, strings.TrimSpace(lines[i]))
			}

			sep := " "
			if strings.HasPrefix(value, "|") {
				sep = "\n"
			}

			value = strings.TrimSpace(strings.Join(block, sep))
		case strings.HasPrefix(value, `"`):
			if len(value) < 2 || !strings.HasSuffix(value, `"`) {
				problems = append(problems, fmt.Sprintf("%s:%d: unterminated double-quoted value", path, lineNo))
			}

			value = strings.ReplaceAll(strings.Trim(value, `"`), `\"`, `"`)
		case strings.HasPrefix(value, "'"):
			if len(value) < 2 || !strings.HasSuffix(value, "'") {
				problems = append(problems, fmt.Sprintf("%s:%d: unterminated single-quoted value", path, lineNo))
			}

			value = strings.ReplaceAll(strings.Trim(value, "'"), "''", "'")
		case strings.Contains(value, ": ") || strings.Contains(value, " #"):
			problems = append(problems, fmt.Sprintf("%s:%d: quote the value of %q, it contains \": \" or \" #\"", path, lineNo, key))
		}

		fields[key] = value
	}

	return fields, problems
}

func checkExamplePaths(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{err.Error()}
	}

	var problems []string

	for i, line := range strings.Split(string(data), "\n") {
		for _, example := range examplePath.FindAllString(line, -1) {
			if _, err := os.Stat(example); err != nil {
				problems = append(problems, fmt.Sprintf("%s:%d: %s does not exist", path, i+1, example))
			}
		}
	}

	return problems
}

type block struct {
	path string
	line int // line of the first code line in the Markdown file
	code string
}

func goBlocks(files []string) ([]block, error) {
	var blocks []block

	for _, path := range files {
		found, err := goBlocksIn(path)
		if err != nil {
			return nil, err
		}

		blocks = append(blocks, found...)
	}

	return blocks, nil
}

// goBlocksIn finds fenced Go code blocks. A fence closes with the same
// character repeated at least as often as it opened, as CommonMark requires.
func goBlocksIn(path string) ([]block, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var (
		blocks  []block
		fence   string
		indent  int
		isGo    bool
		start   int
		code    []string
		lineNum int
	)

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		trimmed := strings.TrimLeft(raw, " ")

		if fence == "" {
			marker := fenceMarker(trimmed)
			if marker == "" {
				continue
			}

			fence, indent = marker, len(raw)-len(trimmed)
			info := strings.Fields(strings.TrimPrefix(trimmed, marker))
			isGo = len(info) > 0 && (info[0] == "go" || info[0] == "golang") && !slices.Contains(info, "nocompile")
			start, code = lineNum+1, nil

			continue
		}

		if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
			if isGo {
				blocks = append(blocks, block{path: path, line: start, code: strings.Join(code, "\n")})
			}

			fence = ""

			continue
		}

		// Drop the fence's own indentation, as Markdown does inside lists.
		code = append(code, raw[min(indent, len(raw)-len(trimmed)):])
	}

	return blocks, scanner.Err()
}

func fenceMarker(line string) string {
	for _, ch := range []string{"`", "~"} {
		n := len(line) - len(strings.TrimLeft(line, ch))
		if n >= 3 {
			return strings.Repeat(ch, n)
		}
	}

	return ""
}

// compile writes each block into its own package below a temporary folder in
// the module, so the blocks import the working tree of this module. //line
// directives make compiler errors point at the Markdown file.
func compile(blocks []block, goimportsVersion string) (string, error) {
	tmp, err := os.MkdirTemp(".", "_skillcheck")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	pkgs := make([]string, 0, len(blocks))

	for i, b := range blocks {
		dir := filepath.Join(tmp, fmt.Sprintf("b%03d", i))
		if err := os.Mkdir(dir, 0o750); err != nil {
			return "", err
		}

		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(wrap(b)), 0o600); err != nil {
			return "", err
		}

		pkgs = append(pkgs, "./"+filepath.ToSlash(dir))
	}

	goimports := exec.Command("go", "run", "golang.org/x/tools/cmd/goimports@"+goimportsVersion, "-w", tmp)
	if out, err := goimports.CombinedOutput(); err != nil {
		return "goimports failed:\n" + string(out), err
	}

	build := exec.Command("go", append([]string{"build", "-o", os.DevNull}, pkgs...)...)
	if len(pkgs) > 1 {
		// go build refuses -o with several main packages; without it, it
		// compiles them and discards the results.
		build = exec.Command("go", append([]string{"build"}, pkgs...)...)
	}

	out, err := build.CombinedOutput()
	if err != nil {
		return "Go code blocks do not compile:\n" + string(out), err
	}

	return "", nil
}

func wrap(b block) string {
	// A relative //line path resolves against the generated file's folder.
	path, err := filepath.Abs(b.path)
	if err != nil {
		path = b.path
	}

	directive := fmt.Sprintf("//line %s:%d\n", filepath.ToSlash(path), b.line)

	lines := strings.Split(b.code, "\n")
	hasPackage, hasDecl, hasMain := false, false, false

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "package "):
			hasPackage = true
		case strings.HasPrefix(line, "func main()"):
			hasMain, hasDecl = true, true
		case topLevelDecl.MatchString(line):
			hasDecl = true
		}
	}

	switch {
	case hasPackage:
		return directive + b.code + "\n"
	case hasDecl && hasMain:
		return "package main\n\n" + directive + b.code + "\n"
	case hasDecl:
		// main goes last because the block may start with imports.
		return "package main\n\n" + directive + b.code + "\n\nfunc main() {}\n"
	default:
		return "package main\n\nfunc main() {\n" + directive + b.code + "\n}\n"
	}
}
