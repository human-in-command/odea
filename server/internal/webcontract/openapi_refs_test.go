package webcontract

import (
	"os"
	"slices"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

// TestEveryComponentReferenceIsDefined reads the repository's document: a
// reference to a component it does not define makes it unusable to a client
// that resolves it.
func TestEveryComponentReferenceIsDefined(t *testing.T) {
	raw, err := os.ReadFile("../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	if err := root.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	var missing []string
	for queue := []*yaml.Node{&root}; len(queue) > 0; {
		n := queue[0]
		queue = append(queue[1:], n.Content...)
		name, found := strings.CutPrefix(n.Value, "#/components/schemas/")
		if _, defined := doc.Components.Schemas[name]; found && !defined {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		t.Errorf("referenced and not defined: %v", slices.Compact(missing))
	}
}
