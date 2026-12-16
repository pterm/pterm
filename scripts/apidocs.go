//go:build ignore

// Command apidocs prints the reference of the root package as JSON, for the
// website: the doc text, the constructors and the methods of every type that
// has a constructor, and the table "Which printer for what" of the package
// documentation.
//
// It reads the source only and needs no build. Files are selected for
// linux/amd64, so the output is the same on every machine.
//
// Usage:
//
//	go run scripts/apidocs.go
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/doc"
	"go/doc/comment"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"regexp"
	"strings"
)

const (
	importPath = "github.com/pterm/pterm"
	reference  = "https://pkg.go.dev/"

	needsHeading = "Which printer for what"
)

type packageDoc struct {
	Types []typeDoc `json:"types"`
	Needs []need    `json:"needs"`
}

type typeDoc struct {
	Name         string    `json:"name"`
	Synopsis     string    `json:"synopsis"`
	HTML         string    `json:"html"`
	Constructors []funcDoc `json:"constructors"`
	Methods      []funcDoc `json:"methods"`
}

type funcDoc struct {
	Name      string `json:"name"`
	Signature string `json:"signature"`
	Synopsis  string `json:"synopsis"`
}

// A need is one row of the table: what a program wants to show, in the words
// people search for, and the names of the API that show it.
type need struct {
	Words string `json:"words"`
	API   string `json:"api"`
}

func main() {
	out, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "apidocs:", err)
		os.Exit(1)
	}

	os.Stdout.Write(append(out, '\n'))
}

func run() ([]byte, error) {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH = "linux", "amd64"

	info, err := ctx.ImportDir(".", 0)
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()

	var files []*ast.File

	for _, name := range info.GoFiles {
		file, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}

		files = append(files, file)
	}

	pkg, err := doc.NewFromFiles(fset, files, importPath)
	if err != nil {
		return nil, err
	}

	var ref packageDoc

	for _, t := range pkg.Types {
		if len(t.Funcs) == 0 {
			continue
		}

		ref.Types = append(ref.Types, typeDoc{
			Name:         t.Name,
			Synopsis:     pkg.Synopsis(t.Doc),
			HTML:         toHTML(pkg, t.Doc),
			Constructors: funcs(pkg, fset, t.Funcs),
			Methods:      funcs(pkg, fset, t.Methods),
		})
	}

	ref.Needs = needs(pkg.Parser().Parse(pkg.Doc))
	if len(ref.Needs) == 0 {
		return nil, errors.New("doc.go has no table below the heading " + needsHeading)
	}

	var b bytes.Buffer

	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(ref); err != nil {
		return nil, err
	}

	return b.Bytes(), nil
}

func funcs(pkg *doc.Package, fset *token.FileSet, list []*doc.Func) []funcDoc {
	docs := make([]funcDoc, 0, len(list))
	for _, f := range list {
		docs = append(docs, funcDoc{Name: f.Name, Signature: signature(fset, f.Decl), Synopsis: pkg.Synopsis(f.Doc)})
	}

	return docs
}

// signature returns the declaration on one line, without "func" and the
// receiver: "WithHeader(on bool) Table".
func signature(fset *token.FileSet, decl *ast.FuncDecl) string {
	short := *decl
	short.Doc, short.Body, short.Recv = nil, nil, nil

	var b bytes.Buffer

	// Writing to a buffer does not fail, and the parser made the node.
	_ = printer.Fprint(&b, fset, &short)

	return strings.TrimPrefix(strings.Join(strings.Fields(b.String()), " "), "func ")
}

// toHTML renders a doc text. Its links go to pkg.go.dev.
func toHTML(pkg *doc.Package, text string) string {
	p := pkg.Printer()
	p.HeadingLevel = 4
	p.DocLinkURL = func(link *comment.DocLink) string {
		if link.ImportPath == "" {
			return reference + importPath + link.DefaultURL("")
		}

		return link.DefaultURL(strings.TrimSuffix(reference, "/"))
	}

	return string(p.HTML(pkg.Parser().Parse(text)))
}

var columnGap = regexp.MustCompile(` {2,}`)

// needs reads the table below needsHeading. A row can span lines on either
// side: words without a name belong to the next line, and a name without
// words belongs to the line above.
func needs(d *comment.Doc) []need {
	var (
		rows  []need
		words []string
		found bool
	)

	for _, block := range d.Content {
		if h, ok := block.(*comment.Heading); ok {
			found = len(h.Text) == 1 && h.Text[0] == comment.Plain(needsHeading)
		}

		code, ok := block.(*comment.Code)
		if !ok || !found {
			continue
		}

		for line := range strings.Lines(code.Text) {
			line = strings.TrimRight(line, "\n")
			if strings.HasPrefix(line, "  ") && len(rows) > 0 {
				rows[len(rows)-1].API += " " + strings.TrimSpace(line)

				continue
			}

			parts := columnGap.Split(line, 2)
			words = append(words, parts[0])

			if len(parts) == 2 {
				rows = append(rows, need{Words: strings.Join(words, " "), API: parts[1]})
				words = nil
			}
		}
	}

	return rows
}
