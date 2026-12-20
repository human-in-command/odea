// Package webcontract derives the TypeScript types of the web screens from the Go
// response types of the HTTP API: it follows each route registration to the
// WriteJSON calls of its handler and renders the Go types written there.
package webcontract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// Package is one type-checked Go package: its syntax and the types of every expression.
type Package struct {
	Fset   *token.FileSet
	Files  []*ast.File
	Info   *types.Info
	Types  *types.Package
	listed map[string]listedPackage
	deps   map[string]*Package
}

// listedPackage is the part of `go list -json` output the loader reads.
type listedPackage struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
}

// Load type-checks the package in dir (non-test files, current build tags). Its
// dependencies come from the compiler export data `go list -export` produces, so
// the loader needs only the Go toolchain and the standard library.
func Load(dir string) (*Package, error) {
	listed, err := goList(dir)
	if err != nil {
		return nil, err
	}
	target := listed[len(listed)-1]
	listedMap := make(map[string]listedPackage, len(listed))
	for _, p := range listed {
		listedMap[p.ImportPath] = p
	}
	pkg, err := loadListed(target, listedMap)
	if err != nil {
		return nil, err
	}
	pkg.listed = listedMap
	pkg.deps = map[string]*Package{}
	return pkg, nil
}

func loadListed(target listedPackage, listed map[string]listedPackage) (*Package, error) {
	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(target.GoFiles))
	for _, name := range target.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(target.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		files = append(files, f)
	}
	lookup := func(path string) (io.ReadCloser, error) {
		p, ok := listed[path]
		if !ok || p.Export == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(p.Export)
	}
	return Check(target.ImportPath, fset, files, importer.ForCompiler(fset, "gc", lookup))
}

// packageFor returns the parsed and type-checked Package for target, loading it
// lazily from the go list metadata when target is an imported dependency.
func (p *Package) packageFor(target *types.Package) (*Package, error) {
	if target == p.Types {
		return p, nil
	}
	path := target.Path()
	if dep, ok := p.deps[path]; ok {
		return dep, nil
	}
	lp, ok := p.listed[path]
	if !ok {
		return nil, fmt.Errorf("no source listing for package %s", path)
	}
	dep, err := loadListed(lp, p.listed)
	if err != nil {
		return nil, err
	}
	dep.listed = p.listed
	dep.deps = p.deps
	p.deps[path] = dep
	return dep, nil
}

// Check type-checks already parsed files as the package path.
func Check(path string, fset *token.FileSet, files []*ast.File, imp types.Importer) (*Package, error) {
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	var errs []error
	conf := types.Config{Importer: imp, Error: func(err error) { errs = append(errs, err) }}
	pkg, _ := conf.Check(path, fset, files, info)
	if len(errs) > 0 {
		return nil, fmt.Errorf("type-check %s: %w", path, errors.Join(errs...))
	}
	return &Package{Fset: fset, Files: files, Info: info, Types: pkg}, nil
}

// goList lists the package in dir and its dependencies, the package itself last.
func goList(dir string) ([]listedPackage, error) {
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles", ".")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list in %s: %w: %s", dir, err, stderr.String())
	}
	var listed []listedPackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p listedPackage
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		listed = append(listed, p)
	}
	if len(listed) == 0 {
		return nil, fmt.Errorf("go list in %s: no package", dir)
	}
	return listed, nil
}
