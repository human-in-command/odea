//go:build !windows

package opencode

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVersionAndCatalogReReadImmediatelyOnSymlinkSwap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binV1 := filepath.Join(dir, "opencode-v1")
	binV2 := filepath.Join(dir, "opencode-v2")
	fixedTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, path := range []string{binV1, binV2} {
		if err := os.WriteFile(path, []byte("same"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, fixedTime, fixedTime); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "opencode")
	if err := os.Symlink(binV1, link); err != nil {
		t.Fatal(err)
	}

	currentVersion := "1.19.6"
	versionReads := 0
	modelReads := 0

	agent := newTestAgent()
	agent.Candidates = func() []string { return []string{link} }
	agent.readVersion = func(string) string {
		versionReads++
		return currentVersion
	}
	agent.readModels = func(string, string) (string, error) {
		modelReads++
		if currentVersion == "1.19.6" {
			return "opencode/big-pickle\n{\n  \"cost\": {\"input\": 0, \"output\": 0},\n  \"limit\": {\"context\": 200000},\n  \"capabilities\": {\"toolcall\": true}\n}\n", nil
		}
		return "opencode/deepseek-v4.1-flash-free\n", nil
	}

	inst1, _ := agent.DetectInstallation()
	if inst1 == nil || inst1.Version != "1.19.6" || versionReads != 1 {
		t.Fatalf("first detect = (%+v, reads=%d)", inst1, versionReads)
	}
	models1 := agent.CatalogModels()
	if len(models1) != 1 || models1[0].ID != "opencode/big-pickle" || modelReads != 1 {
		t.Fatalf("first models = (%+v, reads=%d)", models1, modelReads)
	}

	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binV2, link); err != nil {
		t.Fatal(err)
	}
	currentVersion = "2.7.0"

	inst2, _ := agent.DetectInstallation()
	if inst2 == nil || inst2.Version != "2.7.0" || versionReads != 2 {
		t.Fatalf("second detect after symlink swap = (%+v, reads=%d)", inst2, versionReads)
	}
	models2 := agent.CatalogModels()
	if len(models2) != 1 || models2[0].ID != "opencode/deepseek-v4.1-flash-free" || modelReads != 2 {
		t.Fatalf("second models after symlink swap = (%+v, reads=%d)", models2, modelReads)
	}
}
