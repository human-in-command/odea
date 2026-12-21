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
	"sort"
	"strings"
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
	imp := newSourceImporter(target.ImportPath, listedMap)
	pkg, err := loadListed(target, imp.fset, imp)
	if err != nil {
		return nil, err
	}
	pkg.listed = listedMap
	pkg.deps = imp.sources
	return pkg, nil
}

// sourceImporter imports the sub-packages of the target from their source, so
// that they keep their unexported types and their comments, and every other
// package from compiler export data.
type sourceImporter struct {
	fset    *token.FileSet
	export  types.Importer
	prefix  string
	listed  map[string]listedPackage
	sources map[string]*Package
}

func newSourceImporter(target string, listed map[string]listedPackage) *sourceImporter {
	imp := &sourceImporter{fset: token.NewFileSet(), prefix: target + "/", listed: listed, sources: map[string]*Package{}}
	imp.export = exportImporter(imp.fset, listed)
	return imp
}

// Import implements types.Importer.
func (s *sourceImporter) Import(path string) (*types.Package, error) {
	lp, ok := s.listed[path]
	if !ok || !strings.HasPrefix(path, s.prefix) {
		return s.export.Import(path)
	}
	if dep, done := s.sources[path]; done {
		return dep.Types, nil
	}
	dep, err := loadListed(lp, s.fset, s)
	if err != nil {
		return nil, err
	}
	dep.listed, dep.deps = s.listed, s.sources
	s.sources[path] = dep
	return dep.Types, nil
}

func exportImporter(fset *token.FileSet, listed map[string]listedPackage) types.Importer {
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		p, ok := listed[path]
		if !ok || p.Export == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(p.Export)
	})
}

func loadListed(target listedPackage, fset *token.FileSet, imp types.Importer) (*Package, error) {
	files := make([]*ast.File, 0, len(target.GoFiles))
	for _, name := range target.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(target.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		files = append(files, f)
	}
	return Check(target.ImportPath, fset, files, imp)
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
	fset := token.NewFileSet()
	dep, err := loadListed(lp, fset, exportImporter(fset, p.listed))
	if err != nil {
		return nil, err
	}
	dep.listed = p.listed
	dep.deps = p.deps
	p.deps[path] = dep
	return dep, nil
}

// subpackages returns p followed by every imported package whose import path
// lies under p's import path (loaded via packageFor), sorted by path.
func (p *Package) subpackages() ([]*Package, error) {
	out := []*Package{p}
	if p == nil || p.Types == nil {
		return out, nil
	}
	prefix := p.Types.Path() + "/"
	seen := map[string]bool{p.Types.Path(): true}
	var subs []*Package
	var visit func(cur *Package) error
	visit = func(cur *Package) error {
		if cur == nil || cur.Types == nil {
			return nil
		}
		for _, imp := range cur.Types.Imports() {
			impPath := imp.Path()
			if seen[impPath] || !strings.HasPrefix(impPath, prefix) {
				continue
			}
			seen[impPath] = true
			dep, err := p.packageFor(imp)
			if err != nil {
				return err
			}
			subs = append(subs, dep)
			if err := visit(dep); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(p); err != nil {
		return nil, err
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i].Types.Path() < subs[j].Types.Path() })
	return append(out, subs...), nil
}

// positionFor resolves pos using the FileSet of obj's owning package when
// loaded via packageFor, falling back to p.Fset.
func (p *Package) positionFor(obj types.Object, pos token.Pos) token.Position {
	if p == nil {
		return token.Position{}
	}
	if obj != nil && obj.Pkg() != nil {
		if owner, err := p.packageFor(obj.Pkg()); err == nil && owner != nil && owner.Fset != nil {
			return owner.Fset.Position(pos)
		}
	}
	if p.Fset == nil {
		return token.Position{}
	}
	return p.Fset.Position(pos)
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
