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

// TestDeclaredChoiceMatchesWhatIsRead keeps content's choiceBody, which only
// documents a choice, on the keys of domain.DeckChoice, which reads it.
func TestDeclaredChoiceMatchesWhatIsRead(t *testing.T) {
	pkg, err := Load("../adapters/httpapi/content")
	if err != nil {
		t.Fatal(err)
	}
	keys := func(p *types.Package, name string) []string {
		var out []string
		for _, f := range visibleFields(p.Scope().Lookup(name).Type().Underlying().(*types.Struct)) {
			out = append(out, f.name)
		}
		return slices.Sorted(slices.Values(out))
	}
	for _, imported := range pkg.Types.Imports() {
		if strings.HasSuffix(imported.Path(), "/internal/domain") {
			if got, want := keys(pkg.Types, "choiceBody"), keys(imported, "DeckChoice"); !slices.Equal(got, want) {
				t.Fatalf("choiceBody documents %v, domain.DeckChoice reads %v", got, want)
			}
			return
		}
	}
	t.Fatal("content no longer imports domain")
}
