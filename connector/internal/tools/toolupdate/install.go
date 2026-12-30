package toolupdate

import (
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
)

const (
	NotInstalled   = "not installed"
	SystemManaged  = "installed by the system's package manager: update it there"
	UnknownInstall = "installation method not recognized: update it the way it was installed"
)

type Install struct {
	Method Method
	Binary string
	Prefix string
	NPM    string
}

func (h Host) Locate(inst *contract.Installation, layout Layout) Install {
	if inst == nil || inst.Binary == "" || h.GOOS == "windows" {
		return Install{}
	}
	resolved, err := h.Resolve(inst.Binary)
	if err != nil {
		return Install{}
	}
	resolved = filepath.ToSlash(resolved)
	found := Install{Binary: inst.Binary}
	switch {
	case systemPath(resolved):
		found.Method = MethodSystem
	case strings.Contains(resolved, "/lib/node_modules/"+layout.Package+"/"):
		found.Method = MethodNPM
		found.Prefix, _, _ = strings.Cut(resolved, "/lib/node_modules/"+layout.Package+"/")
		found.NPM = h.FindNPM(found.Prefix)
	case layout.Installer != nil && layout.Installer(resolved):
		found.Method = MethodInstaller
	case strings.HasPrefix(resolved, "/usr/") && !strings.HasPrefix(resolved, "/usr/local/"):
		found.Method = MethodSystem
	}
	return found
}

func systemPath(resolved string) bool {
	for _, mark := range []string{"/Cellar/", "/nix/store/", "/snap/"} {
		if strings.Contains(resolved, mark) {
			return true
		}
	}
	return false
}

func (i Install) ReadCondition() string {
	switch i.Method {
	case MethodNPM, MethodInstaller:
		return ""
	case MethodSystem:
		return SystemManaged
	}
	return UnknownInstall
}
