package opencode

import (
	"path/filepath"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/toolupdate"
)

const (
	npmPackage       = "opencode-ai"
	nextMajorPackage = "@opencode/cli"
	nextMajorURL     = "https://opencode.ai/v2/docs"
	untriedMajor     = "updating OpenCode 2 has not been tried yet: update it with OpenCode itself"
)

type updater struct {
	host  toolupdate.Host
	home  string
	fetch toolupdate.Fetch
	run   toolupdate.Run
}

func (u updater) locate(inst *contract.Installation) toolupdate.Install {
	return u.host.Locate(inst, toolupdate.Layout{Package: npmPackage, Installer: func(resolved string) bool {
		return u.home != "" && strings.HasPrefix(resolved, filepath.ToSlash(filepath.Join(u.home, ".opencode", "bin"))+"/")
	}})
}

func (u updater) readCondition(inst *contract.Installation) string {
	if inst == nil {
		return toolupdate.NotInstalled
	}
	if ModernCLI(inst.Version) {
		return untriedMajor
	}
	return u.locate(inst).ReadCondition()
}

func (u updater) updateCondition(inst *contract.Installation) string {
	if reason := u.readCondition(inst); reason != "" {
		return reason
	}
	return u.host.UpdateCondition(u.locate(inst))
}

func (u updater) sameMajor(installed string) (string, error) {
	major, ok := toolupdate.Major(installed)
	if !ok {
		return "", contract.NewFailure("installed version unknown")
	}
	latest, err := toolupdate.NPMVersion(u.fetch, npmPackage, "latest")
	if err != nil {
		return "", err
	}
	if got, _ := toolupdate.Major(latest); got != major {
		return "", contract.NewFailure("the latest %s is another major version: %s", npmPackage, latest)
	}
	return latest, nil
}

func (u updater) release(inst *contract.Installation) (contract.Release, error) {
	latest, err := u.sameMajor(inst.Version)
	if err != nil {
		return contract.Release{}, err
	}
	next, err := toolupdate.NPMVersion(u.fetch, nextMajorPackage, "latest")
	if err != nil {
		return contract.Release{}, err
	}
	out := contract.Release{Version: latest}
	have, _ := toolupdate.Major(latest)
	if major, _ := toolupdate.Major(next); major > have {
		out.NewerMajor = &contract.NewerMajor{Version: next, Package: nextMajorPackage, URL: nextMajorURL}
	}
	return out, nil
}

func (u updater) update(inst *contract.Installation) (string, error) {
	if reason := u.updateCondition(inst); reason != "" {
		return "", contract.NewRefusal("%s", reason)
	}
	latest, err := u.sameMajor(inst.Version)
	if err != nil {
		return "", err
	}
	if !toolupdate.Newer(latest, inst.Version) {
		return "already up to date: " + inst.Version, nil
	}
	found := u.locate(inst)
	if found.Method == toolupdate.MethodNPM {
		major, _ := toolupdate.Major(inst.Version)
		err = found.NPMInstall(u.run, npmPackage+"@"+strconv.Itoa(major))
	} else {
		err = u.run(found.Binary, "upgrade", "--method", "curl", latest)
	}
	if err != nil {
		return "", err
	}
	return "updated from " + inst.Version + " to " + latest, nil
}

var _ contract.Updates = (*Agent)(nil)

func (a *Agent) AvailableVersion(inst *contract.Installation) (contract.Release, error) {
	return a.updates.release(inst)
}

func (a *Agent) AvailableVersionCondition(inst *contract.Installation) string {
	return a.updates.readCondition(inst)
}

func (a *Agent) Update(inst *contract.Installation) (string, error) { return a.updates.update(inst) }

func (a *Agent) UpdateCondition(inst *contract.Installation) string {
	return a.updates.updateCondition(inst)
}
