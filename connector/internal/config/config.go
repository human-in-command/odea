// Stdlib only, so every package that reads ODEA_* can import it without an import cycle.
package config

import (
	"os"
	"strings"
)

type Config struct {
	URL           string
	MachineConfig string
	TokenFile     string
	Socket        string
	BinDir        string
	Browser       string
	QuietOutageS  string
	NoSystemctl   bool
	NoDocker      bool
	NoStartup     bool
	NoUpdate      bool
	// Kept raw: the trial page parses ODEA_PAGE_DURATION_S itself.
	PageDurationS string
}

func Read() Config {
	return Config{
		URL:           os.Getenv("ODEA_URL"),
		MachineConfig: os.Getenv("ODEA_MACHINE_CONFIG"),
		TokenFile:     os.Getenv("ODEA_TOKEN_FILE"),
		Socket:        os.Getenv("ODEA_SOCKET"),
		BinDir:        os.Getenv("ODEA_BIN_DIR"),
		Browser:       os.Getenv("ODEA_BROWSER"),
		QuietOutageS:  strings.TrimSpace(os.Getenv("ODEA_QUIET_OUTAGE_S")),
		NoSystemctl:   os.Getenv("ODEA_NO_SYSTEMCTL") == "1",
		NoDocker:      os.Getenv("ODEA_NO_DOCKER") == "1",
		NoStartup:     os.Getenv("ODEA_NO_STARTUP") == "1",
		NoUpdate:      os.Getenv("ODEA_NO_UPDATE") == "1",
		PageDurationS: os.Getenv("ODEA_PAGE_DURATION_S"),
	}
}
