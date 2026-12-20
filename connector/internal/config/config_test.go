package config

import "testing"

func TestReadEnglishEnvSettings(t *testing.T) {
	t.Setenv("ODEA_MACHINE_CONFIG", "/tmp/machine.json")
	t.Setenv("ODEA_BROWSER", "none")
	t.Setenv("ODEA_NO_SYSTEMCTL", "1")
	t.Setenv("ODEA_NO_DOCKER", "1")
	t.Setenv("ODEA_NO_STARTUP", "1")
	t.Setenv("ODEA_PAGE_DURATION_S", "15")

	cfg := Read()
	if cfg.MachineConfig != "/tmp/machine.json" {
		t.Fatalf("MachineConfig = %q", cfg.MachineConfig)
	}
	if cfg.Browser != "none" {
		t.Fatalf("Browser = %q", cfg.Browser)
	}
	if !cfg.NoSystemctl || !cfg.NoDocker || !cfg.NoStartup {
		t.Fatalf("flags = (%v, %v, %v)", cfg.NoSystemctl, cfg.NoDocker, cfg.NoStartup)
	}
	if cfg.PageDurationS != "15" {
		t.Fatalf("PageDurationS = %q", cfg.PageDurationS)
	}
}
