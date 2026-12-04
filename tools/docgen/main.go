// Command docgen writes static HTML documentation for this module, in the
// style of pkg.go.dev: an index, one page per package with its exported API
// and doc comments, and the files under docs/examples.
//
// Usage:
//
//	go run ./tools/docgen -out site
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/printer"
	"go/token"
	"html/template"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed page.html
var pageHTML string

const module = "github.com/muratcanozdemir/grease"

type pkg struct {
	Dir, Name, ImportPath, Synopsis, File string
	Doc                                   template.HTML
	Consts, Vars                          []decl
	Funcs                                 []decl
	Types                                 []typ
}

type decl struct {
	Name, Code string
	Doc        template.HTML
}

type typ struct {
	decl
	Consts, Vars, Funcs, Methods []decl
}

type example struct{ Name, Content string }

type page struct {
	Title, Root string
	Packages    []pkg
	Package     *pkg
	Examples    []example
}

func main() {
	out := flag.String("out", "site", "output directory")
	flag.Parse()
	if err := generate(".", *out); err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
}

func generate(root, out string) error {
	tmpl, err := template.New("page").Parse(pageHTML)
	if err != nil {
		return err
	}
	pkgs, err := load(root)
	if err != nil {
		return err
	}
	examples, err := readExamples(filepath.Join(root, "docs", "examples"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return err
	}
	write := func(name string, p page) error {
		var b bytes.Buffer
		if err := tmpl.Execute(&b, p); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, name), b.Bytes(), 0o600)
	}
	if err := write("index.html", page{Title: "grease", Packages: pkgs}); err != nil {
		return err
	}
	if err := write("examples.html", page{Title: "Examples", Examples: examples}); err != nil {
		return err
	}
	for i := range pkgs {
		if err := write(pkgs[i].File, page{Title: pkgs[i].ImportPath, Package: &pkgs[i]}); err != nil {
			return err
		}
	}
	return nil
}

// load documents every package under cmd and internal.
func load(root string) ([]pkg, error) {
	var pkgs []pkg
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(dir string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			p, ok, err := loadDir(root, dir)
			if ok {
				pkgs = append(pkgs, p)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(pkgs, func(a, b pkg) int { return strings.Compare(a.Dir, b.Dir) })
	return pkgs, nil
}

func loadDir(root, dir string) (pkg, bool, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return pkg{}, false, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			return pkg{}, false, err
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return pkg{}, false, nil
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return pkg{}, false, err
	}
	rel = filepath.ToSlash(rel)
	importPath := path.Join(module, rel)
	d, err := doc.NewFromFiles(fset, files, importPath)
	if err != nil {
		return pkg{}, false, err
	}

	html := func(text string) template.HTML {
		// go/doc/comment escapes the comment text itself.
		return template.HTML(d.HTML(text)) //nolint:gosec
	}
	code := func(node any) string {
		var b bytes.Buffer
		if err := printer.Fprint(&b, fset, node); err != nil {
			return err.Error()
		}
		return b.String()
	}
	values := func(vs []*doc.Value) (out []decl) {
		for _, v := range vs {
			v.Decl.Doc = nil
			out = append(out, decl{Name: strings.Join(v.Names, ", "), Code: code(v.Decl), Doc: html(v.Doc)})
		}
		return out
	}
	funcs := func(fs []*doc.Func) (out []decl) {
		for _, f := range fs {
			f.Decl.Doc, f.Decl.Body = nil, nil
			out = append(out, decl{Name: f.Name, Code: code(f.Decl), Doc: html(f.Doc)})
		}
		return out
	}

	p := pkg{
		Dir: rel, Name: d.Name, ImportPath: importPath,
		Synopsis: d.Synopsis(d.Doc), File: strings.ReplaceAll(rel, "/", "-") + ".html",
		Doc: html(d.Doc), Consts: values(d.Consts), Vars: values(d.Vars), Funcs: funcs(d.Funcs),
	}
	for _, t := range d.Types {
		t.Decl.Doc = nil
		p.Types = append(p.Types, typ{
			decl:    decl{Name: t.Name, Code: code(t.Decl), Doc: html(t.Doc)},
			Consts:  values(t.Consts),
			Vars:    values(t.Vars),
			Funcs:   funcs(t.Funcs),
			Methods: funcs(t.Methods),
		})
	}
	return p, true, nil
}

func readExamples(dir string) ([]example, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []example
	for _, e := range entries {
		if e.IsDir() || e.Name() == "README.md" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, example{Name: e.Name(), Content: string(data)})
	}
	return out, nil
}
