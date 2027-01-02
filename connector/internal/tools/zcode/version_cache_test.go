package zcode

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
)

func TestDetectInstallationCachesVersionCLIAndReReadsOnBinaryChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binary := filepath.Join(dir, "zcode")
	if runtime.GOOS == "windows" {
		binary += ".cmd"
	}
	if err := os.WriteFile(binary, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}

	reads := 0
	currentVersion := "1.2.3"
	adapter := &ZCode{
		machine: machine.LocalePath(),
		conf:    &config.ToolConfig{Binary: binary},
		base:    filepath.Join(dir, "missing.sqlite"),
		readVersionCLI: func(string) string {
			reads++
			return currentVersion
		},
	}

	first, err := adapter.DetectInstallation()
	if err != nil || first == nil || first.Version != "1.2.3" || reads != 1 {
		t.Fatalf("first detect = (%+v, %v, reads=%d)", first, err, reads)
	}

	second, err := adapter.DetectInstallation()
	if err != nil || second == nil || second.Version != "1.2.3" || reads != 1 {
		t.Fatalf("cached detect = (%+v, %v, reads=%d)", second, err, reads)
	}

	currentVersion = "1.3.0"
	if err := os.WriteFile(binary, []byte("v2-longer"), 0o755); err != nil {
		t.Fatal(err)
	}

	third, err := adapter.DetectInstallation()
	if err != nil || third == nil || third.Version != "1.3.0" || reads != 2 {
		t.Fatalf("after binary change = (%+v, %v, reads=%d)", third, err, reads)
	}

	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	removed, err := adapter.DetectInstallation()
	if err != nil || removed != nil || reads != 2 {
		t.Fatalf("after removal = (%+v, %v, reads=%d)", removed, err, reads)
	}

	currentVersion = "1.3.1"
	if err := os.WriteFile(binary, []byte("v2-longer"), 0o755); err != nil {
		t.Fatal(err)
	}
	reappeared, err := adapter.DetectInstallation()
	if err != nil || reappeared == nil || reappeared.Version != "1.3.1" || reads != 3 {
		t.Fatalf("after reappearance = (%+v, %v, reads=%d)", reappeared, err, reads)
	}
}
