package operations

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	grammardata "odea/connector/grammar"
	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func TestColorHelpNamesThePalette(t *testing.T) {
	files, err := grammardata.Files()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, name := range apiv3.AllProjectColorNames() {
		names = append(names, string(name))
	}
	want := "only when a person asked for it: " + strings.Join(names, ", ")
	for _, f := range files {
		if f.Name == "read.json" && strings.Contains(string(f.Data), want) {
			return
		}
	}
	t.Fatalf("odea help projects does not say %q", want)
}

func TestProjectsEditColorSendsTheNameAndSaysWhoWearsIt(t *testing.T) {
	var sent any
	ops := testOps(t, func(method, path string, body any) (any, error) {
		switch {
		case method == "GET" && strings.HasPrefix(path, "/api/v3/projects/by-name"):
			return pyjson.O("id", int64(7), "display_name", "alpha"), nil
		case method == "PUT" && path == "/api/v3/projects/7/color":
			sent = body
			return pyjson.O("project_id", int64(7), "display_name", "alpha", "color", "purple", "slot", int64(16),
				"also_worn_by", []any{"beta"}), nil
		}
		t.Fatalf("unexpected call: %s %s", method, path)
		return nil, nil
	})
	out, err := ops.projects(A{"operation": grammar.Str("edit"), "target": grammar.Str("alpha"), "color": grammar.Str("Purple")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sent == nil || out.Text != "ok project #7 alpha · color purple\nalso worn by: beta" {
		t.Fatalf("sent %v, text %q", sent, out.Text)
	}
}

func TestProjectsColorIsChangedAlone(t *testing.T) {
	ops := testOps(t, func(method, path string, _ any) (any, error) {
		t.Fatalf("unexpected call: %s %s", method, path)
		return nil, nil
	})
	for _, args := range []A{
		{"operation": grammar.Str("edit"), "target": grammar.Str("alpha"), "color": grammar.Str("red"), "title": grammar.Str("x")},
		{"operation": grammar.Str("show"), "target": grammar.Str("alpha"), "color": grammar.Str("red")},
	} {
		if _, err := ops.projects(args, nil); err == nil {
			t.Fatalf("%v accepted", args)
		}
	}
}

func TestColorNamesMatchTheScreens(t *testing.T) {
	raw, err := os.ReadFile("../../../web/js/core/tints-pure.ts")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)export const SLOT_NAMES = \[(.*?)\]`).FindSubmatch(raw)
	if block == nil {
		t.Fatal("SLOT_NAMES not found in tints-pure.ts")
	}
	screens := []apiv3.ProjectColorName{}
	for _, match := range regexp.MustCompile(`'([a-z]+)'`).FindAllSubmatch(block[1], -1) {
		screens = append(screens, apiv3.ProjectColorName(match[1]))
	}
	if !slices.Equal(screens, apiv3.AllProjectColorNames()) {
		t.Fatalf("screens name %v, server %v", screens, apiv3.AllProjectColorNames())
	}
}
