package opencode

import (
	"strings"
	"testing"
)

func TestKeylessCatalogKeepsOnlyZeroCostModels(t *testing.T) {
	out := "opencode/paid\n{\n  \"cost\": {\"input\": 3, \"output\": 9},\n  \"limit\": {\"context\": 900000},\n  \"capabilities\": {\"toolcall\": true}\n}\n" +
		"opencode/unpriced\n{\n  \"capabilities\": {\"toolcall\": true}\n}\n" +
		"opencode/big-pickle\n{\n  \"cost\": {\"input\": 0, \"output\": 0},\n  \"limit\": {\"context\": 200000},\n  \"capabilities\": {\"toolcall\": true}\n}\n"
	got, err := VerboseModelsFor(KeylessProvider, out, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "opencode/big-pickle" || !got[0].Default {
		t.Fatalf("keyless catalog = %+v, want only opencode/big-pickle as default", got)
	}
}

func TestCatalogWithoutAccountReadsTheKeylessProvider(t *testing.T) {
	a := &Agent{}
	if got := a.catalogProvider(); got != KeylessProvider {
		t.Fatalf("provider without account = %q, want %q", got, KeylessProvider)
	}
}

const plainListing = "opencode/big-pickle\nopencode/flint-v1.1-free\nopencode/deepseek-v4.1-flash-free\nopencode/paid-model\nopenrouter/foo/bar\nopenrouter/foo/bar:free\n"

func TestModelsForReadsThePlainListingOfTheModernCLI(t *testing.T) {
	got, err := ModelsFor(KeylessProvider, plainListing, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "opencode/deepseek-v4.1-flash-free" || !got[0].Default || got[1].ID != "opencode/flint-v1.1-free" {
		t.Fatalf("plain keyless catalog = %+v", got)
	}
	or, _ := ModelsFor(FreeProvider, plainListing, true)
	if len(or) != 1 || or[0].ID != "openrouter/foo/bar:free" {
		t.Fatalf("plain openrouter catalog = %+v", or)
	}
}

func TestModelsForKeepsTheVerboseListingOfTheLegacyCLI(t *testing.T) {
	out := "opencode/big-pickle\n{\n  \"cost\": {\"input\": 0, \"output\": 0},\n  \"capabilities\": {\"toolcall\": true}\n}\n"
	got, err := ModelsFor(KeylessProvider, out, true)
	if err != nil || len(got) != 1 || got[0].ID != "opencode/big-pickle" {
		t.Fatalf("verbose catalog = %+v, err=%v", got, err)
	}
}

func TestDriverSelectionByMajor(t *testing.T) {
	for version, wantMajor := range map[string]string{"": "1", "1.19.6": "1", "2.6.3": "2", "2.7.0": "2", "10.0.0": "1", "x": "1"} {
		if got := driverFor(version).Major(); got != wantMajor {
			t.Errorf("driverFor(%q).Major() = %q, want %q", version, got, wantMajor)
		}
	}
}

func TestV2TurnArgsDropDirAndCarryVariantInModel(t *testing.T) {
	argv, err := OpenCodeCommand("linux", "/bin/opencode", Turn{Invite: "hi", Folder: "/r", Model: "opencode/big-pickle",
		Variant: "high", Resumption: "ses_abc12345", Major: "2"})
	if err != nil {
		t.Fatal(err)
	}
	line := " " + joinArgs(argv) + " "
	for _, bad := range []string{" --dir ", " --variant ", " --model ", " --session ", " --attach "} {
		if contains(line, bad) {
			t.Errorf("v2 command carries %q: %v", bad, argv)
		}
	}
	for _, want := range []string{" --standalone ", " -m opencode/big-pickle#high ", " -s ses_abc12345 ", " --auto ", " --format json "} {
		if !contains(line, want) {
			t.Errorf("v2 command misses %q: %v", want, argv)
		}
	}
}

func joinArgs(a []string) string  { return strings.Join(a, " ") }
func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestVersionIn(t *testing.T) {
	for out, want := range map[string]string{"1.19.6\n": "1.19.6", "opencode v2.6.3\n": "2.6.3", "v2.6.3": "2.6.3", "opencode\n": "", "": ""} {
		if got := versionIn(out); got != want {
			t.Errorf("versionIn(%q) = %q, want %q", out, got, want)
		}
	}
}

func TestLogLevelIsLowercaseOnlyForV2(t *testing.T) {
	level := func(major string) string {
		argv, err := OpenCodeCommand("linux", "/bin/opencode", Turn{Invite: "hi", Folder: "/r", Major: major})
		if err != nil {
			t.Fatal(err)
		}
		for i, a := range argv {
			if a == "--log-level" {
				return argv[i+1]
			}
		}
		return ""
	}
	if got := level("2"); got != "error" {
		t.Errorf("v2 --log-level = %q, want error", got)
	}
	if got := level("1"); got != "ERROR" {
		t.Errorf("v1 --log-level = %q, want ERROR", got)
	}
}
