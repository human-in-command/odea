package opencode

import (
	"odea/connector/internal/tools/opencode/driver"
	v1 "odea/connector/internal/tools/opencode/v1"
	v2 "odea/connector/internal/tools/opencode/v2"
	"odea/shared/toolcompat"
)

var majorDrivers = map[string]driver.Driver{
	"1": v1.New(),
	"2": v2.New(),
}

// Single selection point for OpenCode major versions: every other file uses the chosen driver
// instead of inspecting version strings.
func driverFor(version string) driver.Driver {
	return driverByMajor(toolcompat.Major(Tool, version))
}

func driverByMajor(major string) driver.Driver {
	if selected, ok := majorDrivers[major]; ok {
		return selected
	}
	return majorDrivers["1"]
}
