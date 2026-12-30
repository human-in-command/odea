package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/toolupdate"
)

const (
	npmPackage    = "@anthropic-ai/claude-code"
	releasesURL   = "https://downloads.claude.ai/claude-code-releases/"
	latestChannel = "latest"
	stableChannel = "stable"
)

type updater struct {
	host  toolupdate.Host
	fetch toolupdate.Fetch
	run   toolupdate.Run
}

func realUpdater(goos string) updater {
	return updater{host: toolupdate.RealHost(goos), fetch: toolupdate.Get, run: toolupdate.Execute}
}

func (u updater) locate(inst *contract.Installation) toolupdate.Install {
	return u.host.Locate(inst, toolupdate.Layout{Package: npmPackage, Installer: func(resolved string) bool {
		return strings.Contains(resolved, "/claude/versions/")
	}})
}

func updateChannel(configFolder string) string {
	raw, err := os.ReadFile(filepath.Join(configFolder, "settings.json"))
	if err != nil {
		return latestChannel
	}
	var settings struct {
		Channel string `json:"autoUpdatesChannel"`
	}
	if json.Unmarshal(raw, &settings) != nil || settings.Channel != stableChannel {
		return latestChannel
	}
	return stableChannel
}

func (u updater) available(found toolupdate.Install, channel string) (string, error) {
	if found.Method == toolupdate.MethodNPM {
		return toolupdate.NPMVersion(u.fetch, npmPackage, channel)
	}
	raw, err := u.fetch(releasesURL + channel)
	if err != nil {
		return "", err
	}
	return toolupdate.Version(string(raw))
}

func (u updater) updateCondition(inst *contract.Installation) string {
	if inst == nil {
		return toolupdate.NotInstalled
	}
	return u.host.UpdateCondition(u.locate(inst))
}

func (u updater) update(inst *contract.Installation, channel string) (string, error) {
	if reason := u.updateCondition(inst); reason != "" {
		return "", contract.NewRefusal("%s", reason)
	}
	found := u.locate(inst)
	target, err := u.available(found, channel)
	if err != nil {
		return "", err
	}
	if !toolupdate.Newer(target, inst.Version) {
		return "already up to date: " + inst.Version, nil
	}
	if found.Method == toolupdate.MethodNPM {
		err = found.NPMInstall(u.run, npmPackage+"@"+channel)
	} else {
		err = u.run(found.Binary, "update")
	}
	if err != nil {
		return "", err
	}
	return "updated from " + inst.Version + " to " + target, nil
}

func (c *Claude) AvailableVersion(inst *contract.Installation) (contract.Release, error) {
	version, err := c.updates.available(c.updates.locate(inst), updateChannel(c.root))
	return contract.Release{Version: version}, err
}

func (c *Claude) AvailableVersionCondition(inst *contract.Installation) string {
	if inst == nil {
		return toolupdate.NotInstalled
	}
	return c.updates.locate(inst).ReadCondition()
}

func (c *Claude) Update(inst *contract.Installation) (string, error) {
	return c.updates.update(inst, updateChannel(c.root))
}

func (c *Claude) UpdateCondition(inst *contract.Installation) string {
	return c.updates.updateCondition(inst)
}

var _ contract.Updates = (*Claude)(nil)
