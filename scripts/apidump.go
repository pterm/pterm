//go:build ignore

// Command apidump prints the exported API of one Go package as sorted text,
// one declaration per line. CI compares its output with the committed
// baseline in testdata/api/pterm.txt.
//
// It reads the syntax tree only, so it needs no dependencies and no build.
// Parameter names, comments and struct tags are left out: renaming a
// parameter or editing a doc comment is not an API change. Files are selected
// for linux/amd64 so the output is the same on every machine.
//
// Usage:
//
//	go run scripts/apidump.go [dir]
package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	lines, err := dump(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "apidump:", err)
		os.Exit(1)
	}

	for _, line := range lines {
		fmt.Println(line)
	}
}

func dump(dir string) ([]string, error) {
	ctx := build.Default
	ctx.GOOS = "linux"
	ctx.GOARCH = "amd64"

	pkg, err := ctx.ImportDir(dir, 0)
	if err != nil {
		var noGo *build.NoGoError
		if errors.As(err, &noGo) {
			return nil, fmt.Errorf("no Go files in %s", dir)
		}

		return nil, err
	}

	fset := token.NewFileSet()
	d := dumper{fset: fset, seen: map[string]bool{}}

	for _, name := range pkg.GoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}

		d.file(file)
	}

	slices.Sort(d.lines)

	return d.lines, nil
}

type dumper struct {
	fset  *token.FileSet
	lines []string
	seen  map[string]bool
}

func (d *dumper) add(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if !d.seen[line] {
		d.seen[line] = true
		d.lines = append(d.lines, line)
	}
}

func (d *dumper) file(file *ast.File) {
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			d.funcDecl(decl)
		case *ast.GenDecl:
			d.genDecl(decl)
		}
	}
}

func (d *dumper) funcDecl(decl *ast.FuncDecl) {
	if !decl.Name.IsExported() {
		return
	}

	sig := strings.TrimPrefix(d.expr(stripNames(decl.Type)), "func")

	if decl.Recv == nil {
		d.add("func %s%s", decl.Name.Name, sig)

		return
	}

	recv := decl.Recv.List[0].Type
	if !ast.IsExported(baseTypeName(recv)) {
		return
	}

	d.add("method (%s) %s%s", d.expr(recv), decl.Name.Name, sig)
}

func (d *dumper) genDecl(decl *ast.GenDecl) {
	// Constants in a group without a type inherit the type of the spec above.
	var constType ast.Expr

	for _, spec := range decl.Specs {
		switch spec := spec.(type) {
		case *ast.ValueSpec:
			if decl.Tok == token.CONST && (spec.Type != nil || len(spec.Values) > 0) {
				constType = spec.Type
			}

			d.valueSpec(decl.Tok, spec, constType)
		case *ast.TypeSpec:
			d.typeSpec(spec)
		}
	}
}

func (d *dumper) valueSpec(tok token.Token, spec *ast.ValueSpec, constType ast.Expr) {
	typ := spec.Type
	if tok == token.CONST {
		typ = constType
	}

	for i, name := range spec.Names {
		if !name.IsExported() {
			continue
		}

		switch {
		case typ != nil:
			d.add("%s %s %s", tok, name.Name, d.expr(typ))
		case tok == token.VAR && i < len(spec.Values) && literalType(spec.Values[i]) != nil:
			d.add("%s %s %s", tok, name.Name, d.expr(literalType(spec.Values[i])))
		default:
			d.add("%s %s", tok, name.Name)
		}
	}
}

func (d *dumper) typeSpec(spec *ast.TypeSpec) {
	if !spec.Name.IsExported() {
		return
	}

	name := spec.Name.Name
	if spec.TypeParams != nil {
		name += "[" + d.fieldList(spec.TypeParams) + "]"
	}

	if spec.Assign.IsValid() {
		d.add("type %s = %s", name, d.expr(spec.Type))

		return
	}

	switch typ := spec.Type.(type) {
	case *ast.StructType:
		d.add("type %s struct", name)

		for _, field := range typ.Fields.List {
			if len(field.Names) == 0 {
				if ast.IsExported(baseTypeName(field.Type)) {
					d.add("type %s struct, embedded %s", name, d.expr(field.Type))
				}

				continue
			}

			for _, fieldName := range field.Names {
				if fieldName.IsExported() {
					d.add("type %s struct, %s %s", name, fieldName.Name, d.expr(field.Type))
				}
			}
		}
	case *ast.InterfaceType:
		d.add("type %s interface", name)

		for _, method := range typ.Methods.List {
			if len(method.Names) == 0 {
				d.add("type %s interface, embedded %s", name, d.expr(method.Type))

				continue
			}

			if !method.Names[0].IsExported() {
				// An unexported method means no other package can implement it.
				d.add("type %s interface, unexported methods", name)

				continue
			}

			sig := strings.TrimPrefix(d.expr(stripNames(method.Type.(*ast.FuncType))), "func")
			d.add("type %s interface, %s%s", name, method.Names[0].Name, sig)
		}
	default:
		d.add("type %s %s", name, d.expr(spec.Type))
	}
}

func (d *dumper) fieldList(list *ast.FieldList) string {
	parts := make([]string, 0, len(list.List))
	for _, field := range list.List {
		names := make([]string, 0, len(field.Names))
		for _, n := range field.Names {
			names = append(names, n.Name)
		}

		parts = append(parts, strings.Join(names, ", ")+" "+d.expr(field.Type))
	}

	return strings.Join(parts, ", ")
}

func (d *dumper) expr(node ast.Node) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, d.fset, node); err != nil {
		return fmt.Sprintf("<%v>", err)
	}

	// Collapse the line breaks of multi-line types into one line.
	return strings.Join(strings.Fields(buf.String()), " ")
}

// stripNames copies a function type without parameter and result names.
// Type parameter names stay because the signature refers to them.
func stripNames(fn *ast.FuncType) *ast.FuncType {
	return &ast.FuncType{
		TypeParams: fn.TypeParams,
		Params:     unnamed(fn.Params),
		Results:    unnamed(fn.Results),
	}
}

func unnamed(list *ast.FieldList) *ast.FieldList {
	if list == nil {
		return nil
	}

	out := &ast.FieldList{}
	for _, field := range list.List {
		count := max(len(field.Names), 1)
		for range count {
			out.List = append(out.List, &ast.Field{Type: field.Type})
		}
	}

	return out
}

// baseTypeName returns the type name behind pointers, generic instantiation
// and package qualifiers.
func baseTypeName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return baseTypeName(e.X)
	case *ast.IndexExpr:
		return baseTypeName(e.X)
	case *ast.IndexListExpr:
		return baseTypeName(e.X)
	case *ast.SelectorExpr:
		return e.Sel.Name
	}

	return ""
}

// literalType returns the type of a composite literal or a pointer to one,
// which covers the Default* printer values. Other expressions return nil.
func literalType(expr ast.Expr) ast.Expr {
	switch e := expr.(type) {
	case *ast.CompositeLit:
		return e.Type
	case *ast.UnaryExpr:
		if lit, ok := e.X.(*ast.CompositeLit); ok && e.Op == token.AND && lit.Type != nil {
			return &ast.StarExpr{X: lit.Type}
		}
	}

	return nil
}
