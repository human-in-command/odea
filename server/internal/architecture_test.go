// Package internal_test contains the Go architecture gate: a ratchet over
// hexagonal import boundaries, direct SQL calls in httpapi handlers, ports
// type assertions in app services, untyped map[string]any occurrences in
// httpapi handlers and connector code, pyjson usages in connector code,
// regexp compilation calls in server/internal, production file sizes,
// function lengths, French identifiers, and legacy parity filenames,
// checked against architecture_baseline.json.
package internal_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const maxNewFileLines = 600

var (
	legacyParityName   = regexp.MustCompile(`(?i)(parity|wave\d|_o[56])`)
	versionPathSegment = regexp.MustCompile(`^v\d+$`)

	domainForbiddenImports = []string{
		"context",
		"net/http",
		"database/sql",
		"github.com/jackc/pgx",
		"odea/server/internal/ports",
		"odea/server/internal/adapters",
	}
	appForbiddenImports = []string{
		"net/http",
		"github.com/jackc/pgx",
		"odea/server/internal/adapters",
	}
	httpapiForbiddenImports = []string{
		"github.com/jackc/pgx",
	}
)

type baseline struct {
	LargeFiles                    map[string]int            `json:"large_files"`
	MaxFunctionLines              map[string]int            `json:"max_function_lines"`
	FrenchIdentifiers             map[string]int            `json:"french_identifiers"`
	FrenchIdentifiersTotal        int                       `json:"-"`
	LegacyParityFiles             []string                  `json:"legacy_parity_files"`
	HTTPAPISQLCalls               map[string]int            `json:"httpapi_sql_calls"`
	HTTPAPISQLTotal               int                       `json:"-"`
	HTTPAPIUntypedMaps            map[string]int            `json:"httpapi_untyped_maps"`
	HTTPAPIUntypedMapsTotal       int                       `json:"-"`
	ConnectorPyjsonUses           map[string]int            `json:"connector_pyjson_uses"`
	ConnectorPyjsonTotal          int                       `json:"-"`
	ConnectorUntypedMaps          map[string]int            `json:"connector_untyped_maps"`
	ConnectorUntypedMapsTotal     int                       `json:"-"`
	ServerRegexpCalls             map[string]int            `json:"server_regexp_calls"`
	ServerRegexpTotal             int                       `json:"-"`
	AppPortsAssertions            map[string]int            `json:"app_ports_assertions"`
	AppPortsAssertionsTotal       int                       `json:"-"`
	ForbiddenImports              map[string]map[string]int `json:"forbidden_imports"`
	FlatAppFiles                  int                       `json:"flat_app_files"`
	FlatHTTPAPIFiles              int                       `json:"flat_httpapi_files"`
	FlatPortsFiles                int                       `json:"flat_ports_files"`
	PortsOversizedInterfaces      map[string]int            `json:"ports_oversized_interfaces"`
	PortsOversizedInterfacesCount int                       `json:"-"`
	CoreUntypedMaps               map[string]int            `json:"core_untyped_maps"`
	CoreUntypedMapsTotal          int                       `json:"-"`
	AppSilentReads                map[string]int            `json:"app_silent_reads"`
}

// finalize computes the totals from the per-file entries: a total is never
// written by hand, so it cannot drift from the entries it summarises.
func (b *baseline) finalize() {
	sum := func(entries map[string]int) int {
		total := 0
		for _, value := range entries {
			total += value
		}
		return total
	}
	b.FrenchIdentifiersTotal = sum(b.FrenchIdentifiers)
	b.HTTPAPISQLTotal = sum(b.HTTPAPISQLCalls)
	b.HTTPAPIUntypedMapsTotal = sum(b.HTTPAPIUntypedMaps)
	b.ConnectorPyjsonTotal = sum(b.ConnectorPyjsonUses)
	b.ConnectorUntypedMapsTotal = sum(b.ConnectorUntypedMaps)
	b.ServerRegexpTotal = sum(b.ServerRegexpCalls)
	b.AppPortsAssertionsTotal = sum(b.AppPortsAssertions)
	b.PortsOversizedInterfacesCount = sum(b.PortsOversizedInterfaces)
	b.CoreUntypedMapsTotal = sum(b.CoreUntypedMaps)
}

// zeroEntries lists the per-file entries that are at zero: an absent file
// already has a ceiling of zero, so such an entry only adds noise.
func (b baseline) zeroEntries() []string {
	var zero []string
	for name, entries := range map[string]map[string]int{
		"french_identifiers": b.FrenchIdentifiers, "httpapi_sql_calls": b.HTTPAPISQLCalls,
		"httpapi_untyped_maps": b.HTTPAPIUntypedMaps, "connector_pyjson_uses": b.ConnectorPyjsonUses,
		"connector_untyped_maps": b.ConnectorUntypedMaps, "server_regexp_calls": b.ServerRegexpCalls,
		"app_ports_assertions": b.AppPortsAssertions, "ports_oversized_interfaces": b.PortsOversizedInterfaces,
		"core_untyped_maps": b.CoreUntypedMaps, "app_silent_reads": b.AppSilentReads,
	} {
		for file, value := range entries {
			if value == 0 {
				zero = append(zero, name+"/"+file)
			}
		}
	}
	sort.Strings(zero)
	return zero
}

func loadBaseline(filePath string) (baseline, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return baseline{}, fmt.Errorf("read baseline %s: %w", filePath, err)
	}
	var base baseline
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&base); err != nil {
		return baseline{}, fmt.Errorf("parse baseline %s: %w", filePath, err)
	}
	base.finalize()
	return base, nil
}

func repositoryRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("cannot locate architecture_test.go")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..")), nil
}

func productionFiles(root string) (map[string]string, error) {
	files := make(map[string]string)
	for _, sourceRoot := range []string{"server", "connector", "shared"} {
		sourceDir := filepath.Join(root, sourceRoot)
		info, err := os.Stat(sourceDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", sourceDir, err)
		}
		if !info.IsDir() {
			continue
		}
		err = filepath.WalkDir(sourceDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if entry.Name() == ".worktrees" {
					return filepath.SkipDir
				}
				return nil
			}
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			relative, err := filepath.Rel(root, filePath)
			if err != nil {
				return fmt.Errorf("relative path for %s: %w", filePath, err)
			}
			files[filepath.ToSlash(relative)] = filePath
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", sourceDir, err)
		}
	}
	return files, nil
}

func sortedFileNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// countLines matches Python's str.splitlines() line counting: lines are
// separated by "\n" and a trailing newline does not add an empty line.
func countLines(src []byte) int {
	if len(src) == 0 {
		return 0
	}
	lines := bytes.Count(src, []byte{'\n'})
	if src[len(src)-1] != '\n' {
		lines++
	}
	return lines
}

func parseGoFile(filePath string, src []byte) (*token.FileSet, *ast.File, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, filePath, src, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", filePath, err)
	}
	return fileSet, file, nil
}

func readAndParse(filePath string) ([]byte, *token.FileSet, *ast.File, error) {
	src, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read %s: %w", filePath, err)
	}
	fileSet, file, err := parseGoFile(filePath, src)
	if err != nil {
		return nil, nil, nil, err
	}
	return src, fileSet, file, nil
}

func importPaths(file *ast.File) []string {
	paths := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		paths = append(paths, importPath)
	}
	return paths
}

func defaultPackageName(importPath string) string {
	base := path.Base(importPath)
	if versionPathSegment.MatchString(base) {
		if parent := path.Base(path.Dir(importPath)); parent != "." && parent != "/" {
			return parent
		}
	}
	return base
}

// importAliases maps the local selector name to the import path, honouring
// explicit aliases (blank and dot imports excluded).
func importAliases(file *ast.File) map[string]string {
	aliases := make(map[string]string)
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if spec.Name != nil {
			if spec.Name.Name == "_" || spec.Name.Name == "." {
				continue
			}
			aliases[spec.Name.Name] = importPath
			continue
		}
		aliases[defaultPackageName(importPath)] = importPath
	}
	return aliases
}

func localNamesFor(file *ast.File, importPath string) map[string]bool {
	names := make(map[string]bool)
	for local, imported := range importAliases(file) {
		if imported == importPath {
			names[local] = true
		}
	}
	return names
}

func isForbiddenImport(importPath string, forbidden []string) bool {
	for _, item := range forbidden {
		if importPath == item || strings.HasPrefix(importPath, item+"/") {
			return true
		}
	}
	return false
}

func forbiddenImportsFor(relative string) []string {
	switch {
	case strings.HasPrefix(relative, "server/internal/domain/"):
		return domainForbiddenImports
	case strings.HasPrefix(relative, "server/internal/app/"):
		return appForbiddenImports
	case strings.HasPrefix(relative, "server/internal/adapters/httpapi/"):
		return httpapiForbiddenImports
	default:
		return nil
	}
}

// portsImportViolation reports whether an import in server/internal/ports/
// breaks the rule that ports may only import the Go standard library and
// odea/server/internal/domain.
func portsImportViolation(importPath string) bool {
	if importPath == "odea/server/internal/domain" ||
		strings.HasPrefix(importPath, "odea/server/internal/domain/") {
		return false
	}
	if strings.HasPrefix(importPath, "odea/") {
		return true
	}
	first, _, _ := strings.Cut(importPath, "/")
	return strings.Contains(first, ".")
}

func selectorIdent(expr ast.Expr) (*ast.Ident, string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return nil, "", false
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok {
		return nil, "", false
	}
	return ident, selector.Sel.Name, true
}

func countTimeNowCalls(file *ast.File) []token.Pos {
	timeNames := localNamesFor(file, "time")
	var positions []token.Pos
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		ident, name, ok := selectorIdent(call.Fun)
		if ok && name == "Now" && timeNames[ident.Name] {
			positions = append(positions, call.Pos())
		}
		return true
	})
	return positions
}

func countPortsTypeAssertions(file *ast.File) []token.Pos {
	portsNames := localNamesFor(file, "odea/server/internal/ports")
	var positions []token.Pos
	ast.Inspect(file, func(node ast.Node) bool {
		assertion, ok := node.(*ast.TypeAssertExpr)
		if !ok || assertion.Type == nil {
			return true
		}
		ident, _, ok := selectorIdent(assertion.Type)
		if ok && portsNames[ident.Name] {
			positions = append(positions, assertion.Pos())
		}
		return true
	})
	return positions
}

// countDirectSQLCalls counts method calls that look like direct database
// access: Query/QueryRow/Exec with at least two arguments (context plus
// SQL), or Begin/BeginTx with at least one. The argument threshold keeps
// calls such as r.URL.Query() (zero arguments) out of the ratchet.
func countDirectSQLCalls(file *ast.File) int {
	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch selector.Sel.Name {
		case "Query", "QueryRow", "Exec":
			if len(call.Args) >= 2 {
				count++
			}
		case "Begin", "BeginTx":
			if len(call.Args) >= 1 {
				count++
			}
		}
		return true
	})
	return count
}

// isUntypedMapValue reports whether a map value expression is "any" or an
// empty interface (interface{}), the two spellings of an untyped value.
func isUntypedMapValue(value ast.Expr) bool {
	if ident, ok := value.(*ast.Ident); ok && ident.Name == "any" {
		return true
	}
	if iface, ok := value.(*ast.InterfaceType); ok && (iface.Methods == nil || len(iface.Methods.List) == 0) {
		return true
	}
	return false
}

// countUntypedMaps counts map[string]any and map[string]interface{}
// occurrences: every *ast.MapType with a "string" key and an untyped value.
// Typed maps such as map[string]int64, comments and string literals are
// never counted; slices of maps, composite literals, function signatures
// and struct fields all go through *ast.MapType and are counted.
func countUntypedMaps(file *ast.File) int {
	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		if mapType, ok := node.(*ast.MapType); ok {
			if key, ok := mapType.Key.(*ast.Ident); ok && key.Name == "string" && isUntypedMapValue(mapType.Value) {
				count++
			}
		}
		return true
	})
	return count
}

// countPyjsonUses counts selector expressions referencing the
// odea/connector/internal/pyjson package, honouring import aliases.
func countPyjsonUses(file *ast.File) int {
	pyjsonNames := localNamesFor(file, "odea/connector/internal/pyjson")
	if len(pyjsonNames) == 0 {
		return 0
	}
	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		expr, ok := node.(ast.Expr)
		if !ok {
			return true
		}
		if ident, _, ok := selectorIdent(expr); ok && pyjsonNames[ident.Name] {
			count++
		}
		return true
	})
	return count
}

// countRegexpCompiles counts regexp compilation calls (Compile, MustCompile,
// CompilePOSIX, MustCompilePOSIX) on the regexp package, honouring import
// aliases. Comments and string literals never reach the AST and are ignored;
// same-named methods on other packages are filtered by the import alias.
func countRegexpCompiles(file *ast.File) int {
	regexpNames := localNamesFor(file, "regexp")
	compilers := map[string]bool{
		"Compile":          true,
		"MustCompile":      true,
		"CompilePOSIX":     true,
		"MustCompilePOSIX": true,
	}
	count := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		ident, name, ok := selectorIdent(call.Fun)
		if ok && compilers[name] && regexpNames[ident.Name] {
			count++
		}
		return true
	})
	return count
}

// isCoreMapLayer reports whether a file belongs to the layers whose
// free-form maps are capped: the application, the domain and the PostgreSQL adapter.
func isCoreMapLayer(relative string) bool {
	return strings.HasPrefix(relative, "server/internal/app/") ||
		strings.HasPrefix(relative, "server/internal/domain/") ||
		strings.HasPrefix(relative, "server/internal/adapters/postgres/")
}

func formatArchFailure(location, rule, whatToDo, guide string) string {
	return fmt.Sprintf("%s\n  Rule: %s\n  What to do: %s\n  Guide: %s", location, rule, whatToDo, guide)
}

func importLine(fileSet *token.FileSet, file *ast.File, target string) int {
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, `"`) == target {
			return fileSet.Position(imp.Pos()).Line
		}
	}
	return 1
}

func checkRatchetCount(relative string, current, allowed int, known bool, newLabel, label, rule, whatToDo, guide string) []string {
	switch {
	case !known && current > 0:
		loc := fmt.Sprintf("%s:1: %s contains %d %s", relative, newLabel, current, label)
		return []string{formatArchFailure(loc, rule, whatToDo, guide)}
	case known && current > allowed:
		loc := fmt.Sprintf("%s:1: %d %s exceeds baseline %d", relative, current, label, allowed)
		return []string{formatArchFailure(loc, rule, whatToDo, guide)}
	case known && allowed > current:
		loc := fmt.Sprintf("%s:1: %s baseline %d is above the real count %d: lower the ceiling", relative, label, allowed, current)
		return []string{formatArchFailure(loc, rule, whatToDo, guide)}
	default:
		return nil
	}
}

func checkArchitecture(root string, base baseline) []string {
	files, err := productionFiles(root)
	if err != nil {
		return []string{err.Error()}
	}
	failures := []string{}
	legacy := make(map[string]bool, len(base.LegacyParityFiles))
	for _, name := range base.LegacyParityFiles {
		legacy[name] = true
	}
	httpapiTotal := 0
	httpapiUntypedMapsTotal := 0
	connectorPyjsonTotal := 0
	connectorUntypedMapsTotal := 0
	serverRegexpTotal := 0
	appTotal := 0
	coreUntypedMapsTotal := 0
	frenchTotal := 0
	for _, relative := range sortedFileNames(files) {
		src, fileSet, file, err := readAndParse(files[relative])
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		lines := countLines(src)
		if limit, ok := base.LargeFiles[relative]; ok {
			if lines > limit {
				failures = append(failures, formatArchFailure(
					fmt.Sprintf("%s:1: %d lines exceeds frozen baseline %d", relative, lines, limit),
					"production Go files must not grow past their frozen line baseline",
					"split this file into smaller single-responsibility files instead of raising the baseline",
					"AGENT_GUIDES/server.md",
				))
			}
		} else if lines > maxNewFileLines {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("%s:1: production file has %d lines (maximum %d)", relative, lines, maxNewFileLines),
				"new production Go files must stay at most 600 lines",
				"split this file into smaller single-responsibility files",
				"AGENT_GUIDES/server.md",
			))
		}
		if fnName, fnStart, fnLines := longestFunction(fileSet, file); fnLines > 0 {
			if limit, ok := base.MaxFunctionLines[relative]; ok {
				if limit <= maxFunctionLines {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:1: max_function_lines baseline %d is at or below %d", relative, limit, maxFunctionLines),
						"max_function_lines entries at or below 120 lines are unnecessary",
						"remove this entry from max_function_lines in server/internal/architecture_baseline.json",
						"AGENT_GUIDES/axioms.md#the-code",
					))
				} else if fnLines > limit {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:%d: function %s has %d lines, exceeds frozen baseline %d", relative, fnStart, fnName, fnLines, limit),
						"functions must not grow past their frozen line baseline",
						"extract smaller helpers with shallow nesting instead of raising the baseline",
						"AGENT_GUIDES/axioms.md#the-code",
					))
				} else if fnLines < limit {
					whatToDo := fmt.Sprintf("lower max_function_lines for %s from %d to %d in server/internal/architecture_baseline.json", relative, limit, fnLines)
					if fnLines <= maxFunctionLines {
						whatToDo = fmt.Sprintf("remove %s from max_function_lines in server/internal/architecture_baseline.json (longest function %s is %d lines)", relative, fnName, fnLines)
					}
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:%d: function %s has %d lines, below frozen baseline %d", relative, fnStart, fnName, fnLines, limit),
						"max_function_lines baselines must ratchet down when functions shrink",
						whatToDo,
						"AGENT_GUIDES/axioms.md#the-code",
					))
				}
			} else if fnLines > maxFunctionLines {
				failures = append(failures, formatArchFailure(
					fmt.Sprintf("%s:%d: function %s has %d lines (maximum %d)", relative, fnStart, fnName, fnLines, maxFunctionLines),
					"functions must stay at most 120 lines",
					"extract smaller helpers with shallow nesting",
					"AGENT_GUIDES/axioms.md#the-code",
				))
			}
		}
		if strings.HasPrefix(relative, "server/internal/app/") {
			allowed, known := base.AppSilentReads[relative]
			_, silentFailures := checkSilentReads(relative, src, allowed, known)
			failures = append(failures, silentFailures...)
		}
		frenchCount := countFrenchIdentifiers(file)
		frenchTotal += frenchCount
		frenchAllowed, frenchKnown := base.FrenchIdentifiers[relative]
		failures = append(failures, checkRatchetCount(relative, frenchCount, frenchAllowed, frenchKnown,
			"production file", "French identifier(s)",
			"all public Go identifiers must be in English",
			"rename the French identifier(s) to English",
			"AGENT_GUIDES/interface-texts.md")...)
		if !legacy[relative] && legacyParityName.MatchString(path.Base(relative)) {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("%s:1: new production filename matches a legacy parity pattern", relative),
				"new production files must not use legacy parity names",
				"rename the file after the domain object or responsibility it owns",
				"AGENT_GUIDES/code-map.md",
			))
		}
		if forbidden := forbiddenImportsFor(relative); forbidden != nil {
			counts := make(map[string]int)
			for _, imported := range importPaths(file) {
				if isForbiddenImport(imported, forbidden) {
					counts[imported]++
				}
			}
			for imported, count := range counts {
				allowed := base.ForbiddenImports[relative][imported]
				if count > allowed {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:%d: forbidden import %q appears %d time(s), baseline allows %d",
							relative, importLine(fileSet, file, imported), imported, count, allowed),
						"package layer boundaries forbid importing this dependency",
						"inject a port interface from internal/ports/ or move the caller to the appropriate layer",
						"AGENT_GUIDES/server.md",
					))
				}
			}
		}
		if strings.HasPrefix(relative, "server/internal/ports/") {
			for _, imported := range importPaths(file) {
				if portsImportViolation(imported) {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:%d: import %q is forbidden in ports", relative, importLine(fileSet, file, imported), imported),
						"internal/ports/ may only import the standard library and odea/server/internal/domain",
						"remove the infrastructure import from ports/ and keep the port interface domain-typed",
						"AGENT_GUIDES/server.md",
					))
				}
			}
		}
		if strings.HasPrefix(relative, "server/internal/domain/") {
			for _, position := range countTimeNowCalls(file) {
				failures = append(failures, formatArchFailure(
					fmt.Sprintf("%s:%d: time.Now() is forbidden in domain code", relative, fileSet.Position(position).Line),
					"domain business rules must be pure and never read the system clock",
					"pass time.Time as an argument or inject ports.Clock",
					"AGENT_GUIDES/axioms.md#the-architecture",
				))
			}
		}
		if isCoreMapLayer(relative) {
			untypedMaps := countUntypedMaps(file)
			coreUntypedMapsTotal += untypedMaps
			mapAllowed, mapKnown := base.CoreUntypedMaps[relative]
			failures = append(failures, checkRatchetCount(relative, untypedMaps, mapAllowed, mapKnown,
				"new app, domain or postgres file", "untyped map[string]any",
				"app/, domain/ and adapters/postgres/ must use typed structs instead of map[string]any",
				"define a typed Go struct or json.RawMessage for genuinely free-form JSON",
				"AGENT_GUIDES/axioms.md#the-code")...)
		}
		if strings.HasPrefix(relative, "server/internal/app/") {
			current := len(countPortsTypeAssertions(file))
			appTotal += current
			allowed, known := base.AppPortsAssertions[relative]
			failures = append(failures, checkRatchetCount(relative, current, allowed, known,
				"new app file", "ports type assertions",
				"app/ must not type-assert port interfaces",
				"add the needed method to the port interface in internal/ports/",
				"AGENT_GUIDES/server.md")...)
		}
		if strings.HasPrefix(relative, "server/internal/adapters/httpapi/") {
			current := countDirectSQLCalls(file)
			httpapiTotal += current
			allowed, known := base.HTTPAPISQLCalls[relative]
			failures = append(failures, checkRatchetCount(relative, current, allowed, known,
				"new httpapi file", "direct SQL/Tx calls",
				"adapters/httpapi/ must not execute SQL or transactions directly",
				"move the query into adapters/postgres/ and call it through an app/ service",
				"AGENT_GUIDES/server.md")...)
			untypedMaps := countUntypedMaps(file)
			httpapiUntypedMapsTotal += untypedMaps
			mapAllowed, mapKnown := base.HTTPAPIUntypedMaps[relative]
			failures = append(failures, checkRatchetCount(relative, untypedMaps, mapAllowed, mapKnown,
				"new httpapi file", "untyped map[string]any",
				"adapters/httpapi/ must use typed structs instead of map[string]any",
				"define a typed Go struct for the JSON payload or response",
				"AGENT_GUIDES/axioms.md#the-code and AGENT_GUIDES/api-contract.md")...)
		}
		if strings.HasPrefix(relative, "connector/") {
			if !strings.HasPrefix(relative, "connector/internal/pyjson/") {
				pyjsonUses := countPyjsonUses(file)
				connectorPyjsonTotal += pyjsonUses
				pyjsonAllowed, pyjsonKnown := base.ConnectorPyjsonUses[relative]
				failures = append(failures, checkRatchetCount(relative, pyjsonUses, pyjsonAllowed, pyjsonKnown,
					"new connector file", "pyjson reference(s)",
					"connector/ must use typed Go structs instead of pyjson",
					"replace pyjson usage with typed Go structs",
					"AGENT_GUIDES/axioms.md#the-code")...)
			}
			untypedMaps := countUntypedMaps(file)
			connectorUntypedMapsTotal += untypedMaps
			mapAllowed, mapKnown := base.ConnectorUntypedMaps[relative]
			failures = append(failures, checkRatchetCount(relative, untypedMaps, mapAllowed, mapKnown,
				"new connector file", "untyped map[string]any",
				"connector/ must use typed Go structs instead of map[string]any",
				"define a typed Go struct or json.RawMessage for genuinely free-form JSON",
				"AGENT_GUIDES/axioms.md#the-code")...)
		}
		if strings.HasPrefix(relative, "server/internal/") {
			current := countRegexpCompiles(file)
			serverRegexpTotal += current
			allowed, known := base.ServerRegexpCalls[relative]
			failures = append(failures, checkRatchetCount(relative, current, allowed, known,
				"new server/internal file", "regexp compilation call",
				"server/internal/ must not compile new regular expressions",
				"replace regexp matching with structured parsing or a closed enum",
				"AGENT_GUIDES/axioms.md#the-model")...)
		}
	}
	if appTotal > base.AppPortsAssertionsTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("server/internal/app/: %d ports type assertions exceeds baseline total %d", appTotal, base.AppPortsAssertionsTotal),
			"app/ ports type assertions must not exceed the frozen total",
			"add the needed method to internal/ports/ instead of type-asserting",
			"AGENT_GUIDES/server.md",
		))
	}
	if coreUntypedMapsTotal > base.CoreUntypedMapsTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("server/internal/: %d untyped map[string]any in app, domain and postgres exceeds baseline total %d", coreUntypedMapsTotal, base.CoreUntypedMapsTotal),
			"app/, domain/ and adapters/postgres/ untyped maps must not exceed the frozen total",
			"replace map[string]any with typed Go structs or json.RawMessage",
			"AGENT_GUIDES/axioms.md#the-code",
		))
	}
	if httpapiTotal > base.HTTPAPISQLTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("server/internal/adapters/httpapi/: %d direct SQL/Tx calls exceeds baseline total %d", httpapiTotal, base.HTTPAPISQLTotal),
			"adapters/httpapi/ direct SQL/Tx calls must not exceed the frozen total",
			"move queries into adapters/postgres/ and call them through app/",
			"AGENT_GUIDES/server.md",
		))
	}
	if httpapiUntypedMapsTotal > base.HTTPAPIUntypedMapsTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("server/internal/adapters/httpapi/: %d untyped map[string]any exceeds baseline total %d", httpapiUntypedMapsTotal, base.HTTPAPIUntypedMapsTotal),
			"adapters/httpapi/ untyped maps must not exceed the frozen total",
			"replace map[string]any with typed Go structs",
			"AGENT_GUIDES/axioms.md#the-code",
		))
	}
	if connectorPyjsonTotal > base.ConnectorPyjsonTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("connector/: %d pyjson reference(s) exceeds baseline total %d", connectorPyjsonTotal, base.ConnectorPyjsonTotal),
			"connector/ pyjson references must not exceed the frozen total",
			"replace pyjson usage with typed Go structs",
			"AGENT_GUIDES/axioms.md#the-code",
		))
	}
	if connectorUntypedMapsTotal > base.ConnectorUntypedMapsTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("connector/: %d untyped map[string]any exceeds baseline total %d", connectorUntypedMapsTotal, base.ConnectorUntypedMapsTotal),
			"connector/ untyped maps must not exceed the frozen total",
			"replace map[string]any with typed Go structs or json.RawMessage",
			"AGENT_GUIDES/axioms.md#the-code",
		))
	}
	if serverRegexpTotal > base.ServerRegexpTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("server/internal/: %d regexp compilation calls exceeds baseline total %d", serverRegexpTotal, base.ServerRegexpTotal),
			"server/internal/ regexp compilation calls must not exceed the frozen total",
			"replace regexp matching with structured parsing or a closed enum",
			"AGENT_GUIDES/axioms.md#the-model",
		))
	}
	if frenchTotal > base.FrenchIdentifiersTotal {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("server/: %d French identifiers exceeds baseline total %d", frenchTotal, base.FrenchIdentifiersTotal),
			"all public Go identifiers must be in English",
			"rename the French identifier(s) to English",
			"AGENT_GUIDES/interface-texts.md",
		))
	}
	sort.Strings(failures)
	return failures
}

func TestCountUntypedMaps(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"any alias", "package p\n\nvar a map[string]any\n", 1},
		{"empty interface", "package p\n\nvar a map[string]interface{}\n", 1},
		{"slice of maps", "package p\n\nvar a []map[string]any\n", 1},
		{"composite literal", "package p\n\nvar a = map[string]any{\"k\": 1}\n", 1},
		{"function signature", "package p\n\nfunc f(a map[string]any) {}\n", 1},
		{"struct field", "package p\n\ntype T struct{ A map[string]any }\n", 1},
		{"nested", "package p\n\nvar a = map[string]map[string]any{}\n", 1},
		{"multiple", "package p\n\nfunc f(a map[string]any, b map[string]interface{}) map[string]any { return a }\n", 3},
		{"typed int64", "package p\n\nvar a map[string]int64\n", 0},
		{"typed struct", "package p\n\ntype T struct{}\n\nvar a map[string]T\n", 0},
		{"non string key", "package p\n\nvar a map[int]any\n", 0},
		{"non empty interface", "package p\n\ntype I interface{ M() }\n\nvar a map[string]I\n", 0},
		{"comment only", "package p\n\n// var a map[string]any\n", 0},
		{"string literal only", "package p\n\nvar a = \"map[string]any\"\n", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := countUntypedMaps(parseSnippet(t, test.src)); got != test.want {
				t.Fatalf("countUntypedMaps() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestUntypedMapsRatchet(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nvar a map[string]any\n"
	const typed = "package p\n\nvar a map[string]int64\n"
	relative := "server/internal/adapters/httpapi/handler.go"

	failureCases := []struct {
		name     string
		base     baseline
		src      string
		wantFail bool
	}{
		{"decrease with lowered ceiling passes", baseline{HTTPAPIUntypedMaps: map[string]int{relative: 1}}, src, false},
		{"decrease without lowering ceiling fails", baseline{HTTPAPIUntypedMaps: map[string]int{relative: 5}}, src, true},
		{"increase fails", baseline{HTTPAPIUntypedMaps: map[string]int{relative: 0}}, src, true},
		{"new file with one map fails", baseline{}, src, true},
		{"new file at zero passes", baseline{}, typed, false},
	}
	for _, test := range failureCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			current := countUntypedMaps(parseSnippet(t, test.src))
			allowed, known := test.base.HTTPAPIUntypedMaps[relative]
			failures := checkRatchetCount(relative, current, allowed, known,
				"new httpapi file", "untyped map[string]any",
				"adapters/httpapi/ must use typed structs instead of map[string]any",
				"define a typed Go struct for the JSON payload or response",
				"AGENT_GUIDES/axioms.md#the-code")
			if test.wantFail && len(failures) == 0 {
				t.Fatalf("checkRatchetCount() passed, want failure")
			}
			if !test.wantFail && len(failures) > 0 {
				t.Fatalf("checkRatchetCount() = %v, want pass", failures)
			}
		})
	}
}

func TestCountRegexpCompiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"compile", "package p\n\nimport \"regexp\"\n\nvar a, _ = regexp.Compile(\"x\")\n", 1},
		{"must compile", "package p\n\nimport \"regexp\"\n\nvar a = regexp.MustCompile(\"x\")\n", 1},
		{"compile posix", "package p\n\nimport \"regexp\"\n\nvar a, _ = regexp.CompilePOSIX(\"x\")\n", 1},
		{"must compile posix", "package p\n\nimport \"regexp\"\n\nvar a = regexp.MustCompilePOSIX(\"x\")\n", 1},
		{"import alias", "package p\n\nimport re \"regexp\"\n\nvar a = re.MustCompile(\"x\")\n", 1},
		{"multiple", "package p\n\nimport \"regexp\"\n\nvar a = regexp.MustCompile(\"x\")\n\nvar b = regexp.MustCompile(\"y\")\n", 2},
		{"other package selector", "package p\n\nimport \"other\"\n\nvar a = other.Compile(\"x\")\n", 0},
		{"comment only", "package p\n\n// regexp.MustCompile(\"x\")\n", 0},
		{"string literal only", "package p\n\nvar a = \"regexp.MustCompile(\\\"x\\\")\"\n", 0},
		{"other regexp symbol", "package p\n\nimport \"regexp\"\n\nvar a = regexp.QuoteMeta(\"x\")\n", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := countRegexpCompiles(parseSnippet(t, test.src)); got != test.want {
				t.Fatalf("countRegexpCompiles() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestServerRegexpRatchet(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nimport \"regexp\"\n\nvar a = regexp.MustCompile(\"x\")\n"
	const none = "package p\n\nvar a = 1\n"
	relative := "server/internal/app/service.go"

	failureCases := []struct {
		name     string
		base     baseline
		src      string
		wantFail bool
	}{
		{"decrease with lowered ceiling passes", baseline{ServerRegexpCalls: map[string]int{relative: 1}}, src, false},
		{"decrease without lowering ceiling fails", baseline{ServerRegexpCalls: map[string]int{relative: 5}}, src, true},
		{"increase fails", baseline{ServerRegexpCalls: map[string]int{relative: 0}}, src, true},
		{"new file with one must compile fails", baseline{}, src, true},
		{"new file at zero passes", baseline{}, none, false},
	}
	for _, test := range failureCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			current := countRegexpCompiles(parseSnippet(t, test.src))
			allowed, known := test.base.ServerRegexpCalls[relative]
			failures := checkRatchetCount(relative, current, allowed, known,
				"new server/internal file", "regexp compilation call",
				"server/internal/ must not compile new regular expressions",
				"replace regexp matching with structured parsing or a closed enum",
				"AGENT_GUIDES/axioms.md#the-model")
			if test.wantFail && len(failures) == 0 {
				t.Fatalf("checkRatchetCount() passed, want failure")
			}
			if !test.wantFail && len(failures) > 0 {
				t.Fatalf("checkRatchetCount() = %v, want pass", failures)
			}
		})
	}
}

func TestCountPyjsonUses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"type and call", "package p\n\nimport \"odea/connector/internal/pyjson\"\n\nfunc f(o *pyjson.Object) *pyjson.Object { return pyjson.New() }\n", 3},
		{"import alias", "package p\n\nimport pj \"odea/connector/internal/pyjson\"\n\nvar o = pj.New()\n", 1},
		{"chained selector", "package p\n\nimport \"odea/connector/internal/pyjson\"\n\nvar v = pyjson.New().Get(\"k\")\n", 1},
		{"other package named pyjson", "package p\n\nimport \"example.com/other/pyjson\"\n\nvar v = pyjson.New()\n", 0},
		{"local var named pyjson", "package p\n\ntype s struct{ New func() }\n\nfunc f(pyjson s) { pyjson.New() }\n", 0},
		{"comment only", "package p\n\n// var o *pyjson.Object\n", 0},
		{"string literal only", "package p\n\nvar s = \"pyjson.New()\"\n", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := countPyjsonUses(parseSnippet(t, test.src)); got != test.want {
				t.Fatalf("countPyjsonUses() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestConnectorPyjsonRatchet(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nimport \"odea/connector/internal/pyjson\"\n\nvar o = pyjson.New()\n"
	const none = "package p\n\nvar a = 1\n"
	relative := "connector/internal/connector/config.go"

	failureCases := []struct {
		name     string
		base     baseline
		src      string
		wantFail bool
	}{
		{"decrease with lowered ceiling passes", baseline{ConnectorPyjsonUses: map[string]int{relative: 1}}, src, false},
		{"decrease without lowering ceiling fails", baseline{ConnectorPyjsonUses: map[string]int{relative: 5}}, src, true},
		{"increase fails", baseline{ConnectorPyjsonUses: map[string]int{relative: 0}}, src, true},
		{"new file with one pyjson use fails", baseline{}, src, true},
		{"new file at zero passes", baseline{}, none, false},
	}
	for _, test := range failureCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			current := countPyjsonUses(parseSnippet(t, test.src))
			allowed, known := test.base.ConnectorPyjsonUses[relative]
			failures := checkRatchetCount(relative, current, allowed, known,
				"new connector file", "pyjson reference(s)",
				"connector/ must use typed Go structs instead of pyjson",
				"replace pyjson usage with typed Go structs",
				"AGENT_GUIDES/axioms.md#the-code")
			if test.wantFail && len(failures) == 0 {
				t.Fatalf("checkRatchetCount() passed, want failure")
			}
			if !test.wantFail && len(failures) > 0 {
				t.Fatalf("checkRatchetCount() = %v, want pass", failures)
			}
		})
	}
}

func TestArchitectureGate(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatalf("repository root: %v", err)
	}
	base, err := loadBaseline(filepath.Join(root, "server", "internal", "architecture_baseline.json"))
	if err != nil {
		t.Fatalf("load baseline: %v", err)
	}
	failures := checkArchitecture(root, base)
	failures = append(failures, checkDomainArchitecture(root, base)...)
	if len(failures) > 0 {
		t.Fatalf("Go architecture gate failed:\n%s", strings.Join(failures, "\n"))
	}
}

func TestFormatArchFailureIncludesRuleLocationActionAndGuide(t *testing.T) {
	t.Parallel()
	if got := checkRatchetCount("server/internal/domain/ok.go", 0, 0, false,
		"new domain file", "item", "rule", "what to do", "AGENT_GUIDES/server.md"); got != nil {
		t.Fatalf("expected nil for zero count, got %v", got)
	}
	failures := checkRatchetCount("server/internal/domain/bad.go", 1, 0, false,
		"new domain file", "regexp compilation call",
		"server/internal/ must not compile new regular expressions",
		"replace regexp matching with structured parsing or a closed enum",
		"AGENT_GUIDES/axioms.md#the-model")
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
	for _, want := range []string{"server/internal/domain/bad.go:1", "Rule:", "What to do:", "Guide:", "AGENT_GUIDES/"} {
		if !strings.Contains(failures[0], want) {
			t.Fatalf("failure %q missing %q", failures[0], want)
		}
	}
	high := checkRatchetCount("server/internal/domain/ok.go", 1, 5, true,
		"new domain file", "item",
		"rule", "what to do", "AGENT_GUIDES/server.md")
	if len(high) != 1 || !strings.Contains(high[0], "lower the ceiling") {
		t.Fatalf("ceiling above the real count: got %v, want a lower-the-ceiling failure", high)
	}
}
