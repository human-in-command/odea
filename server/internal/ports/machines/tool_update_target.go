package machines

import (
	"time"
)

type ToolUpdateTarget struct {
	MachineID        int64
	Machine          string
	InstallationID   int64
	Tool             string
	Version          string
	AvailableVersion string
	Capabilities     []byte
	LastActivityAt   *time.Time
}
