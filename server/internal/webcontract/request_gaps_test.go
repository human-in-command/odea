package webcontract

import (
	"go/types"
	"os"
	"slices"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

// TestRequestGapsOfTheRepository holds the exact list of the fields on which the
// document and the server differ. The list only gets shorter: a new field is
// documented, not added here. The fourth column says whether the `odea` command
// or a screen sends a field nothing reads.
func TestRequestGapsOfTheRepository(t *testing.T) {
	pkg, err := Load("../adapters/httpapi")
	if err != nil {
		t.Fatal(err)
	}
	// The rewrite handles bodies only in that package: moved or renamed, the
	// document check would pass without looking at any.
	if pkg.Types.Path() != repositoryHandlers {
		t.Fatalf("repositoryHandlers = %q, the handlers are in %q", repositoryHandlers, pkg.Types.Path())
	}
	routes, err := Routes(pkg, "/api/v3")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile("../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		t.Fatal(err)
	}
	paths, _ := mapLookup(doc.Content[0], "paths")
	builder := newRequestBuilder(pkg)
	if err := applyRequests(paths, routes, builder, repositoryRequests); err != nil {
		t.Fatal(err)
	}
	listed, err := os.ReadFile("testdata/request_gaps.txt")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, line := range strings.Split(strings.TrimSpace(string(listed)), "\n") {
		cells := strings.Split(line, " | ")
		want = append(want, strings.Join(cells[:min(3, len(cells))], " | "))
	}
	got := slices.Sorted(slices.Values(builder.gaps))
	for _, gap := range got {
		if !slices.Contains(want, gap) {
			t.Errorf("new gap, document the field instead: %s", gap)
		}
	}
	for _, gap := range want {
		if !slices.Contains(got, gap) {
			t.Errorf("gap closed, remove it from testdata/request_gaps.txt: %s", gap)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d gaps, %d listed", len(got), len(want))
	}
}

// TestDeclaredShapesMatchTheTypesTheyMirror keeps the shapes that only document
// a type of another package on its keys.
func TestDeclaredShapesMatchTheTypesTheyMirror(t *testing.T) {
	cases := []struct{ area, declared, path, mirrored string }{
		{"content", "choiceBody", "/internal/domain", "DeckChoice"},
		{"orchestration", "launchConsentShape", "/shared/apiv3", "LaunchConsent"},
		{"orchestration", "capabilityShape", "/shared/apiv3", "PresentCapability"},
		{"orchestration", "repositoryShape", "/shared/apiv3", "DeclaredRepository"},
		{"orchestration", "modelShape", "/shared/apiv3", "DeclaredModel"},
		{"orchestration", "staleShape", "/shared/apiv3", "DeclaredStaleFile"},
		{"orchestration", "acceptedAccessShape", "/shared/apiv3", "AcceptedAccess"},
		{"orchestration", "managedAccountModelsShape", "/shared/apiv3", "ManagedAccountModels"},
		{"orchestration", "gapShape", "/shared/apiv3", "DeclaredGap"},
		{"orchestration", "connectorShape", "/shared/apiv3", "DeclaredConnector"},
		{"orchestration", "machineShape", "/shared/apiv3", "CapabilityBlock"},
	}
	keys := func(obj types.Object) []string {
		var out []string
		for _, f := range visibleFields(obj.Type().Underlying().(*types.Struct)) {
			out = append(out, f.name)
		}
		return slices.Sorted(slices.Values(out))
	}
	for _, c := range cases {
		pkg, err := Load("../adapters/httpapi/" + c.area)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(pkg.Types.Imports(), func(p *types.Package) bool { return strings.HasSuffix(p.Path(), c.path) })
		if i < 0 {
			t.Fatalf("%s no longer imports %s", c.area, c.path)
		}
		got := keys(pkg.Types.Scope().Lookup(c.declared))
		want := keys(pkg.Types.Imports()[i].Scope().Lookup(c.mirrored))
		if !slices.Equal(got, want) {
			t.Errorf("%s documents %v, %s holds %v", c.declared, got, c.mirrored, want)
		}
	}
}
