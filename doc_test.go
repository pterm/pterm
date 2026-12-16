package pterm

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestPrinterMap checks that "Which printer for what" in the package doc names
// every printer. The public skill sends agents there to pick one.
func TestPrinterMap(t *testing.T) {
	doc, err := os.ReadFile("doc.go")
	if err != nil {
		t.Fatal(err)
	}

	// Git checks the file out with CRLF on Windows.
	text := strings.ReplaceAll(string(doc), "\r\n", "\n")

	_, rest, _ := strings.Cut(text, "// # Which printer for what\n")

	printerMap, _, ok := strings.Cut(rest, "\n// # ")
	if !ok {
		t.Fatal(`doc.go has no section "Which printer for what"`)
	}

	printers := printerTypes(t)
	if len(printers) < 30 {
		t.Fatalf("printerTypes() found %d types; want at least 30: %v", len(printers), printers)
	}

	for _, name := range printers {
		if !regexp.MustCompile(`\b` + name + `\b`).MatchString(printerMap) {
			t.Errorf("%q in doc.go does not name %s", "Which printer for what", name)
		}
	}
}

// printerTypes returns the exported types that have a constructor New<Type>
// and a View, Start or Show method.
func printerTypes(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	constructors, printers := map[string]bool{}, map[string]bool{}

	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}

			if fn.Recv == nil {
				constructors[fn.Name.Name] = true

				continue
			}

			switch fn.Name.Name {
			case "View", "Start", "Show":
				printers[receiverType(fn.Recv.List[0].Type)] = true
			}
		}
	}

	var names []string

	for name := range printers {
		if constructors["New"+name] {
			names = append(names, name)
		}
	}

	return names
}

// receiverType returns the name of a receiver's type without its pointer and
// its type parameters.
func receiverType(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return receiverType(e.X)
	case *ast.IndexExpr:
		return receiverType(e.X)
	case *ast.Ident:
		return e.Name
	default:
		return ""
	}
}
