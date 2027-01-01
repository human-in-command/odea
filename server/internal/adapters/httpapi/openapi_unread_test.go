package httpapi

import (
	"os"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

// The contract file is what a client reads (public contract): a list of codes it does
// not announce as open is closed until the next major version.
func TestOpenAPIAnnouncesThatUnreadCanGrow(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatalf("read openapi.v3.yaml: %v", err)
	}
	var doc struct {
		Info struct {
			Description string `yaml:"description"`
		} `yaml:"info"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.v3.yaml: %v", err)
	}
	for _, want := range []string{"`unread`", "open to additions: ignore a code you do not know"} {
		if !strings.Contains(doc.Info.Description, want) {
			t.Errorf("info.description does not say %q", want)
		}
	}
}
