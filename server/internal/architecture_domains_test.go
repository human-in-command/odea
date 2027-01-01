package internal_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

const maxPortInterfaceMethods = 6

// domainAllowedDeps is the single source of truth for the intra-app domain DAG.
// Keys define the closed set of known domains; values list the other app
// sub-packages a domain may import (in addition to app/shared).
var domainAllowedDeps = map[string][]string{
	"incidents":    nil,
	"projects":     nil,
	"auth":         nil,
	"machines":     nil,
	"memory":       nil,
	"session":      nil,
	"structures":   nil,
	"content":      nil,
	"ui":           nil,
	"messaging":    {"content"},
	"runtime":      {"messaging"},
	"toolaccounts": nil,
	"launch":       {"toolaccounts", "messaging", "content", "incidents", "runtime"},
	"handoff":      {"launch", "toolaccounts", "messaging", "runtime"},
	"worker":       {"launch", "toolaccounts", "handoff"},
}

var flatHTTPAPIAllowlist = map[string]bool{
	"handlers_health_dto.go":    true,
	"handlers.go":               true,
	"ephemeral_wiring.go":       true,
	"static.go":                 true,
	"static_assets.go":          true,
	"handlers_command_usage.go": true,
}

var flatPortsAllowlist = map[string]bool{
	"clock.go":                      true,
	"tx.go":                         true,
	"eventbus.go":                   true,
	"ephemeral.go":                  true,
	"objectstore.go":                true,
	"repositories_conduct.go":       true,
	"repositories_command_usage.go": true,
	"public_agent_names.go":         true,
	"team_context.go":               true,
	"repositories_thread_zdr.go":    true,
	"repositories_project_marks.go": true,
}

var httpapiSharedAllowedImports = map[string]bool{
	"odea/shared/apiv3":                           true,
	"odea/server/internal/domain":                 true,
	"odea/server/internal/ports":                  true,
	"odea/server/internal/adapters/httpapi/httpx": true,
	"odea/server/internal/dbtrace":                true,
	"odea/server/internal/reqcache":               true,
}

var httpapiApprovedWireLibs = map[string]bool{
	"golang.org/x/image/webp": true,
}

var appApprovedExternalLibs = map[string]bool{
	"golang.org/x/text/unicode/norm": true,
	"golang.org/x/crypto/scrypt":     true,
}

func knownDomainNames() []string {
	names := make([]string, 0, len(domainAllowedDeps))
	for name := range domainAllowedDeps {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func isHTTPDomain(domain string) bool {
	_, ok := domainAllowedDeps[domain]
	return ok && domain != "worker"
}

func checkDomainGraphAcyclic(deps map[string][]string) error {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(deps))
	var visit func(node string, stack []string) error
	visit = func(node string, stack []string) error {
		switch state[node] {
		case visiting:
			return fmt.Errorf("cycle in domainAllowedDeps: %s -> %s", strings.Join(stack, " -> "), node)
		case visited:
			return nil
		}
		state[node] = visiting
		for _, dep := range deps[node] {
			if _, ok := deps[dep]; !ok {
				return fmt.Errorf("domain %q references unknown dependency %q", node, dep)
			}
			if dep == node {
				return fmt.Errorf("domain %q cannot depend on itself", node)
			}
			if err := visit(dep, append(stack, node)); err != nil {
				return err
			}
		}
		state[node] = visited
		return nil
	}
	nodes := make([]string, 0, len(deps))
	for node := range deps {
		nodes = append(nodes, node)
	}
	sort.Strings(nodes)
	for _, domain := range nodes {
		if err := visit(domain, nil); err != nil {
			return err
		}
	}
	return nil
}

func isStdlibImport(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".") && !strings.HasPrefix(importPath, "odea/")
}

func matchesPackageOrSub(importPath, base string) bool {
	return importPath == base || strings.HasPrefix(importPath, base+"/")
}

func subpackageSegment(relative, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(relative, prefix)
	if !ok {
		return "", false
	}
	sub, _, hasSlash := strings.Cut(rest, "/")
	if !hasSlash || sub == "" {
		return "", false
	}
	return sub, true
}

func checkAppSubpackageImport(relative, subpkg, imported string) string {
	if isStdlibImport(imported) || appApprovedExternalLibs[imported] {
		return ""
	}
	if imported == "odea/shared/apiv3" ||
		matchesPackageOrSub(imported, "odea/server/internal/domain") ||
		imported == "odea/server/internal/ports" ||
		matchesPackageOrSub(imported, "odea/server/internal/app/shared") {
		return ""
	}
	if subpkg == "shared" {
		return fmt.Sprintf("app/shared cannot import %q", imported)
	}
	if matchesPackageOrSub(imported, "odea/server/internal/ports/"+subpkg) ||
		matchesPackageOrSub(imported, "odea/server/internal/app/"+subpkg) {
		return ""
	}
	for _, allowedDep := range domainAllowedDeps[subpkg] {
		if matchesPackageOrSub(imported, "odea/server/internal/app/"+allowedDep) {
			return ""
		}
	}
	return fmt.Sprintf("app/%s cannot import %q (allowed app deps: shared, %v)", subpkg, imported, domainAllowedDeps[subpkg])
}

func checkHTTPAPISubpackageImport(subpkg, imported string) string {
	if isStdlibImport(imported) {
		if imported == "database/sql" || strings.HasPrefix(imported, "database/sql/") {
			return fmt.Sprintf("httpapi/%s cannot import %q", subpkg, imported)
		}
		return ""
	}
	if subpkg != "httpx" && httpapiApprovedWireLibs[imported] {
		return ""
	}
	for allowed := range httpapiSharedAllowedImports {
		if allowed == "odea/server/internal/domain" || allowed == "odea/server/internal/adapters/httpapi/httpx" {
			if matchesPackageOrSub(imported, allowed) {
				return ""
			}
		} else if imported == allowed {
			return ""
		}
	}
	if subpkg == "httpx" {
		return fmt.Sprintf("httpapi/httpx cannot import %q", imported)
	}
	if matchesPackageOrSub(imported, "odea/server/internal/ports/"+subpkg) ||
		matchesPackageOrSub(imported, "odea/server/internal/app/"+subpkg) {
		return ""
	}
	return fmt.Sprintf("httpapi/%s cannot import %q", subpkg, imported)
}

type portInterfaceDef struct {
	pkgDir  string
	name    string
	methods []string
	embeds  []portEmbed
}

type portEmbed struct {
	pkgDir string
	name   string
}

func portsSubdirKey(pkgDir, name string) string {
	if pkgDir == "server/internal/ports" {
		return name
	}
	sub := strings.TrimPrefix(pkgDir, "server/internal/ports/")
	return sub + "." + name
}

func collectOversizedPortsInterfaces(files map[string]string) (map[string]int, []string) {
	defs := make(map[string]portInterfaceDef)
	var failures []string
	for _, relative := range sortedFileNames(files) {
		if !strings.HasPrefix(relative, "server/internal/ports/") {
			continue
		}
		_, fileSet, file, err := readAndParse(files[relative])
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		pkgDir := path.Dir(relative)
		aliases := importAliases(file)
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				it, ok := ts.Type.(*ast.InterfaceType)
				if !ok || it.Methods == nil {
					continue
				}
				def := portInterfaceDef{pkgDir: pkgDir, name: ts.Name.Name}
				for _, field := range it.Methods.List {
					if len(field.Names) > 0 {
						for _, n := range field.Names {
							def.methods = append(def.methods, n.Name)
						}
						continue
					}
					switch expr := field.Type.(type) {
					case *ast.Ident:
						def.embeds = append(def.embeds, portEmbed{pkgDir: pkgDir, name: expr.Name})
					case *ast.SelectorExpr:
						if x, ok := expr.X.(*ast.Ident); ok {
							if impPath, ok := aliases[x.Name]; ok && matchesPackageOrSub(impPath, "odea/server/internal/ports") {
								targetDir := strings.TrimPrefix(impPath, "odea/")
								def.embeds = append(def.embeds, portEmbed{pkgDir: targetDir, name: expr.Sel.Name})
							}
						}
					}
				}
				_ = fileSet
				defs[pkgDir+":"+ts.Name.Name] = def
			}
		}
	}
	var countMethods func(key string, seen map[string]bool) int
	countMethods = func(key string, seen map[string]bool) int {
		if seen[key] {
			return 0
		}
		seen[key] = true
		def, ok := defs[key]
		if !ok {
			return 0
		}
		total := len(def.methods)
		for _, emb := range def.embeds {
			total += countMethods(emb.pkgDir+":"+emb.name, seen)
		}
		return total
	}
	oversized := make(map[string]int)
	for key, def := range defs {
		count := countMethods(key, make(map[string]bool))
		if count > maxPortInterfaceMethods {
			oversized[portsSubdirKey(def.pkgDir, def.name)] = count
		}
	}
	return oversized, failures
}

func checkScalarRatchet(location string, current, allowed int, rule, whatToDo, guide string) []string {
	switch {
	case current > allowed:
		return []string{formatArchFailure(
			fmt.Sprintf("%s: %d exceeds baseline %d", location, current, allowed),
			rule, whatToDo, guide,
		)}
	case allowed > current:
		return []string{formatArchFailure(
			fmt.Sprintf("%s: baseline %d is above real count %d: lower the ceiling", location, allowed, current),
			rule, "lower the baseline ceiling in server/internal/architecture_baseline.json", guide,
		)}
	default:
		return nil
	}
}

func checkDomainArchitecture(root string, base baseline) []string {
	files, err := productionFiles(root)
	if err != nil {
		return []string{err.Error()}
	}
	var failures []string
	flatApp := 0
	flatHTTPAPI := 0
	flatPorts := 0

	for _, relative := range sortedFileNames(files) {
		switch path.Dir(relative) {
		case "server/internal/app":
			flatApp++
		case "server/internal/adapters/httpapi":
			if !flatHTTPAPIAllowlist[path.Base(relative)] {
				flatHTTPAPI++
			}
		case "server/internal/ports":
			if !flatPortsAllowlist[path.Base(relative)] {
				flatPorts++
			}
		}

		if sub, ok := subpackageSegment(relative, "server/internal/app/"); ok {
			if sub != "shared" {
				if _, known := domainAllowedDeps[sub]; !known {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:1: unknown app sub-package %q", relative, sub),
						"server/internal/app sub-packages must belong to the closed domain list or shared",
						"move this file to a known domain sub-package",
						"AGENT_GUIDES/code-map.md",
					))
					continue
				}
			}
			_, fileSet, file, err := readAndParse(files[relative])
			if err != nil {
				failures = append(failures, err.Error())
				continue
			}
			for _, imported := range importPaths(file) {
				if msg := checkAppSubpackageImport(relative, sub, imported); msg != "" {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:%d: %s", relative, importLine(fileSet, file, imported), msg),
						"app domain sub-packages must respect domainAllowedDeps and never import flat app or foreign ports",
						"inject a narrow consumer-owned port in ports/<domain> or move pure helpers to domain/app/shared",
						"AGENT_GUIDES/server.md",
					))
				}
			}
		}

		if sub, ok := subpackageSegment(relative, "server/internal/ports/"); ok {
			if _, known := domainAllowedDeps[sub]; !known {
				failures = append(failures, formatArchFailure(
					fmt.Sprintf("%s:1: unknown ports sub-package %q", relative, sub),
					"server/internal/ports sub-packages must belong to the closed domain list",
					"move this file to a known domain ports sub-package",
					"AGENT_GUIDES/code-map.md",
				))
			}
		}

		if sub, ok := subpackageSegment(relative, "server/internal/adapters/httpapi/"); ok {
			if sub != "httpx" && !isHTTPDomain(sub) {
				failures = append(failures, formatArchFailure(
					fmt.Sprintf("%s:1: unknown httpapi sub-package %q", relative, sub),
					"server/internal/adapters/httpapi sub-packages must belong to an HTTP domain or httpx",
					"move this file to a known HTTP domain sub-package or httpx",
					"AGENT_GUIDES/code-map.md",
				))
				continue
			}
			_, fileSet, file, err := readAndParse(files[relative])
			if err != nil {
				failures = append(failures, err.Error())
				continue
			}
			for _, imported := range importPaths(file) {
				if msg := checkHTTPAPISubpackageImport(sub, imported); msg != "" {
					failures = append(failures, formatArchFailure(
						fmt.Sprintf("%s:%d: %s", relative, importLine(fileSet, file, imported), msg),
						"httpapi domain sub-packages are isolated to their own app/ports domain and httpx",
						"wire cross-domain calls via narrow interfaces from root httpapi or move shared helpers to httpx",
						"AGENT_GUIDES/server.md",
					))
				}
			}
		}
	}

	failures = append(failures, checkScalarRatchet(
		"server/internal/app (flat_app_files)", flatApp, base.FlatAppFiles,
		"flat files directly in server/internal/app/ must only decrease toward zero",
		"move files into server/internal/app/<domain>/ or shared/ instead of adding flat app files",
		"AGENT_GUIDES/code-map.md",
	)...)
	failures = append(failures, checkScalarRatchet(
		"server/internal/adapters/httpapi (flat_httpapi_files)", flatHTTPAPI, base.FlatHTTPAPIFiles,
		"flat files directly in server/internal/adapters/httpapi/ (outside the composition root allowlist) must only decrease toward zero",
		"move files into server/internal/adapters/httpapi/<domain>/ or httpx/",
		"AGENT_GUIDES/code-map.md",
	)...)
	failures = append(failures, checkScalarRatchet(
		"server/internal/ports (flat_ports_files)", flatPorts, base.FlatPortsFiles,
		"flat files directly in server/internal/ports/ (outside the core allowlist) must only decrease toward zero",
		"move files into server/internal/ports/<domain>/",
		"AGENT_GUIDES/code-map.md",
	)...)

	oversized, portFailures := collectOversizedPortsInterfaces(files)
	failures = append(failures, portFailures...)
	allOversizedNames := make(map[string]bool)
	for name := range oversized {
		allOversizedNames[name] = true
	}
	for name := range base.PortsOversizedInterfaces {
		allOversizedNames[name] = true
	}
	sortedNames := make([]string, 0, len(allOversizedNames))
	for name := range allOversizedNames {
		sortedNames = append(sortedNames, name)
	}
	sort.Strings(sortedNames)
	for _, name := range sortedNames {
		current := oversized[name]
		allowed, known := base.PortsOversizedInterfaces[name]
		failures = append(failures, checkRatchetCount(
			"server/internal/ports/"+name, current, allowed, known,
			"ports interface", "effective methods (>6 limit)",
			"interfaces in server/internal/ports/... must stay at most 6 effective methods",
			"split the interface into focused capability contracts of at most 6 methods",
			"AGENT_GUIDES/server.md",
		)...)
	}
	failures = append(failures, checkScalarRatchet(
		"server/internal/ports (ports_oversized_interfaces_count)", len(oversized), base.PortsOversizedInterfacesCount,
		"count of oversized (>6-method) ports interfaces must only decrease toward zero",
		"dissolve an oversized ports interface and lower ports_oversized_interfaces_count",
		"AGENT_GUIDES/server.md",
	)...)

	sort.Strings(failures)
	return failures
}

func TestDomainDependencyGraphAcyclic(t *testing.T) {
	t.Parallel()
	if err := checkDomainGraphAcyclic(domainAllowedDeps); err != nil {
		t.Fatal(err)
	}
	cyclic := map[string][]string{
		"a": {"b"},
		"b": {"a"},
	}
	if err := checkDomainGraphAcyclic(cyclic); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

type golangciConfig struct {
	Linters struct {
		Settings struct {
			Depguard struct {
				Rules map[string]struct {
					ListMode string   `yaml:"list-mode"`
					Files    []string `yaml:"files"`
					Allow    []string `yaml:"allow"`
					Deny     []struct {
						Pkg  string `yaml:"pkg"`
						Desc string `yaml:"desc"`
					} `yaml:"deny"`
				} `yaml:"rules"`
			} `yaml:"depguard"`
		} `yaml:"settings"`
	} `yaml:"linters"`
}

func TestDepguardSyncWithDomainAllowedDeps(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatalf("repository root: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".golangci.yml"))
	if err != nil {
		t.Fatalf("read .golangci.yml: %v", err)
	}
	var cfg golangciConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse .golangci.yml: %v", err)
	}
	rules := cfg.Linters.Settings.Depguard.Rules

	for _, name := range []string{"domain-pure", "app-pure", "httpapi-no-pgx"} {
		rule, ok := rules[name]
		if !ok {
			t.Fatalf("missing depguard rule %q", name)
		}
		if !slices.ContainsFunc(rule.Files, func(s string) bool { return strings.HasSuffix(s, "/**/*.go") }) {
			t.Errorf("depguard rule %q must include a /**/*.go recursive glob", name)
		}
	}
	if _, ok := rules["httpx-no-app"]; !ok {
		t.Errorf("missing depguard rule %q", "httpx-no-app")
	}
	if rule, ok := rules["app-shared"]; !ok || rule.ListMode != "strict" {
		t.Errorf("depguard rule app-shared must exist with list-mode: strict")
	}

	domains := knownDomainNames()
	for _, domain := range domains {
		appRule, ok := rules["app-"+domain]
		if !ok {
			t.Errorf("missing depguard rule %q", "app-"+domain)
			continue
		}
		if appRule.ListMode != "strict" {
			t.Errorf("depguard rule app-%s must use list-mode: strict", domain)
		}
		wantAllowedApp := map[string]bool{
			"odea/server/internal/app/shared":    true,
			"odea/server/internal/app/" + domain: true,
		}
		for _, dep := range domainAllowedDeps[domain] {
			wantAllowedApp["odea/server/internal/app/"+dep] = true
		}
		gotAllowedApp := make(map[string]bool)
		for _, a := range appRule.Allow {
			if strings.HasPrefix(a, "odea/server/internal/app") {
				gotAllowedApp[a] = true
			}
		}
		for want := range wantAllowedApp {
			if !gotAllowedApp[want] {
				t.Errorf("app-%s allow missing %q", domain, want)
			}
		}
		for got := range gotAllowedApp {
			if !wantAllowedApp[got] {
				t.Errorf("app-%s allow has unexpected %q", domain, got)
			}
		}
		deniedPorts := make(map[string]bool)
		for _, d := range appRule.Deny {
			deniedPorts[d.Pkg] = true
		}
		for _, other := range domains {
			pkg := "odea/server/internal/ports/" + other
			if other == domain && deniedPorts[pkg] {
				t.Errorf("app-%s must not deny its own ports %q", domain, pkg)
			}
			if other != domain && !deniedPorts[pkg] {
				t.Errorf("app-%s must deny foreign ports %q", domain, pkg)
			}
		}

		if !isHTTPDomain(domain) {
			continue
		}
		httpRule, ok := rules["httpapi-"+domain]
		if !ok {
			t.Errorf("missing depguard rule %q", "httpapi-"+domain)
			continue
		}
		if httpRule.ListMode != "strict" {
			t.Errorf("depguard rule httpapi-%s must use list-mode: strict", domain)
		}
		if !slices.Contains(httpRule.Allow, "odea/server/internal/app/"+domain) {
			t.Errorf("httpapi-%s allow missing own app package", domain)
		}
		if !slices.Contains(httpRule.Allow, "odea/server/internal/adapters/httpapi/httpx") {
			t.Errorf("httpapi-%s allow missing httpx", domain)
		}
		for _, other := range domains {
			if other != domain && slices.Contains(httpRule.Allow, "odea/server/internal/app/"+other) {
				t.Errorf("httpapi-%s must not allow foreign app/%s", domain, other)
			}
		}
		httpDenied := make(map[string]bool)
		for _, d := range httpRule.Deny {
			httpDenied[d.Pkg] = true
		}
		if !httpDenied["database/sql"] {
			t.Errorf("httpapi-%s must deny database/sql", domain)
		}
		for _, other := range domains {
			pkg := "odea/server/internal/ports/" + other
			if other != domain && !httpDenied[pkg] {
				t.Errorf("httpapi-%s must deny foreign ports %q", domain, pkg)
			}
		}
	}
}

func seedDomainTree(t *testing.T) (string, baseline) {
	t.Helper()
	root := t.TempDir()
	for name := range flatHTTPAPIAllowlist {
		writeSource(t, root, "server/internal/adapters/httpapi/"+name, "package httpapi\n")
	}
	for name := range flatPortsAllowlist {
		writeSource(t, root, "server/internal/ports/"+name, "package ports\n")
	}
	return root, baseline{
		PortsOversizedInterfaces: map[string]int{},
	}
}

func TestDomainArchitectureRules(t *testing.T) {
	t.Parallel()

	t.Run("valid domain tree passes", func(t *testing.T) {
		t.Parallel()
		root, base := seedDomainTree(t)
		writeSource(t, root, "server/internal/app/shared/crypto.go", "package shared\nimport \"odea/server/internal/ports\"\nvar _ ports.Clock\n")
		writeSource(t, root, "server/internal/app/incidents/svc.go", "package incidents\nimport \"odea/server/internal/ports/incidents\"\nvar _ incidents.Repo\n")
		writeSource(t, root, "server/internal/app/launch/svc.go", "package launch\nimport (\n\"odea/server/internal/app/incidents\"\n\"odea/server/internal/app/shared\"\n)\nvar _ = incidents.X\nvar _ = shared.Y\n")
		writeSource(t, root, "server/internal/adapters/httpapi/httpx/json.go", "package httpx\nimport \"odea/server/internal/ports\"\nvar _ ports.Clock\n")
		writeSource(t, root, "server/internal/adapters/httpapi/incidents/h.go", "package incidents\nimport (\n\"odea/server/internal/adapters/httpapi/httpx\"\n\"odea/server/internal/app/incidents\"\n\"odea/server/internal/ports/incidents\"\n)\nvar _ = httpx.X\nvar _ = incidents.Y\n")
		expectPass(t, checkDomainArchitecture(root, base))
	})

	t.Run("app domain cannot import flat app or disallowed app or foreign ports", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			imp  string
		}{
			{"flat app", "odea/server/internal/app"},
			{"disallowed sibling app", "odea/server/internal/app/projects"},
			{"foreign ports", "odea/server/internal/ports/projects"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				root, base := seedDomainTree(t)
				writeSource(t, root, "server/internal/app/incidents/bad.go",
					fmt.Sprintf("package incidents\nimport _ %q\n", tc.imp))
				expectFailure(t, checkDomainArchitecture(root, base), "cannot import")
			})
		}
	})

	t.Run("httpapi domain cannot import foreign app, flat httpapi, foreign httpapi, or database/sql", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			imp  string
		}{
			{"foreign app", "odea/server/internal/app/projects"},
			{"flat app", "odea/server/internal/app"},
			{"flat httpapi", "odea/server/internal/adapters/httpapi"},
			{"foreign httpapi", "odea/server/internal/adapters/httpapi/projects"},
			{"foreign ports", "odea/server/internal/ports/projects"},
			{"database/sql", "database/sql"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				root, base := seedDomainTree(t)
				writeSource(t, root, "server/internal/adapters/httpapi/incidents/bad.go",
					fmt.Sprintf("package incidents\nimport _ %q\n", tc.imp))
				expectFailure(t, checkDomainArchitecture(root, base), "cannot import")
			})
		}
	})

	t.Run("httpx cannot import app", func(t *testing.T) {
		t.Parallel()
		root, base := seedDomainTree(t)
		writeSource(t, root, "server/internal/adapters/httpapi/httpx/bad.go",
			"package httpx\nimport _ \"odea/server/internal/app/incidents\"\n")
		expectFailure(t, checkDomainArchitecture(root, base), "httpapi/httpx cannot import")
	})

	t.Run("flat file ceilings ratchet down and forbid growth or stale ceiling", func(t *testing.T) {
		t.Parallel()
		root, base := seedDomainTree(t)
		writeSource(t, root, "server/internal/app/flat.go", "package app\n")
		expectFailure(t, checkDomainArchitecture(root, base), "exceeds baseline 0")

		base.FlatAppFiles = 2
		expectFailure(t, checkDomainArchitecture(root, base), "lower the ceiling")

		base.FlatAppFiles = 1
		expectPass(t, checkDomainArchitecture(root, base))
	})

	t.Run("ports oversized interfaces counts transitive embeds and ratchets", func(t *testing.T) {
		t.Parallel()
		root, base := seedDomainTree(t)
		writeSource(t, root, "server/internal/ports/incidents/sub.go",
			"package incidents\ntype Sub interface {\n\tA()\n\tB()\n\tC()\n\tD()\n}\n")
		writeSource(t, root, "server/internal/ports/incidents/big.go",
			"package incidents\ntype Big interface {\n\tSub\n\tE()\n\tF()\n\tG()\n}\n")
		expectFailure(t, checkDomainArchitecture(root, base), "contains 7 effective methods")

		base.PortsOversizedInterfaces["incidents.Big"] = 7
		base.PortsOversizedInterfacesCount = 1
		expectPass(t, checkDomainArchitecture(root, base))

		base.PortsOversizedInterfaces["incidents.Big"] = 8
		expectFailure(t, checkDomainArchitecture(root, base), "lower the ceiling")
	})
}
