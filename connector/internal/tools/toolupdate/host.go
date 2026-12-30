package toolupdate

import (
	"path/filepath"

	"odea/connector/internal/machine"
)

type Host struct {
	GOOS     string
	Resolve  func(path string) (string, error)
	Writable func(dir string) bool
	FindNPM  func(prefix string) string
}

func RealHost(goos string) Host {
	return Host{GOOS: goos, Resolve: filepath.EvalSymlinks, Writable: writable, FindNPM: func(prefix string) string {
		if own := filepath.Join(prefix, "bin", "npm"); machine.IsExecutable(own, goos) {
			return own
		}
		return machine.FindExecutable("npm")
	}}
}

func (h Host) UpdateCondition(found Install) string {
	if reason := found.ReadCondition(); reason != "" {
		return reason
	}
	if found.Method != MethodNPM {
		return h.notWritable(filepath.Dir(found.Binary))
	}
	if found.NPM == "" {
		return "npm not found on this machine"
	}
	modules := filepath.Join(found.Prefix, "lib", "node_modules")
	if reason := h.notWritable(modules); reason != "" {
		return reason
	}
	return h.notWritable(filepath.Join(found.Prefix, "bin"))
}

func (h Host) notWritable(dir string) string {
	if h.Writable(dir) {
		return ""
	}
	return dir + " is not writable by this user"
}
