package connector

// Remote Control is no longer the default of a spawn; the machine has to ask
// for it (`remote_control` true in its configuration).

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
)

func TestLaunchRemoteControlOnlyIfMachineAsks(t *testing.T) {
	root := machine.RealPath(t.TempDir())
	folder := filepath.Join(root, "ws")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		conf *config.MachineConfig
		want bool
	}{
		{"défaut", &config.MachineConfig{}, false},
		{"explicite faux", remoteControlSetting(false), false},
		{"explicite vrai", remoteControlSetting(true), true},
	} {
		o := &launcherTool{}
		cn := &Connector{Conf: c.conf, Machine: machine.LocalePath(), Tools: []contract.Tool{o},
			Journal:       func(string) {},
			states:        map[string]string{o.Name(): "confirmed"},
			installations: map[string]*contract.Installation{o.Name(): {Binary: "/nulle/part/cursor-agent"}},
			repos:         map[string]repos{},
			rules:         &contract.Rules{Roots: []string{root}}}
		res, err := cn.Run(servedAction(pyjson.O("id", "13", "type", CapLaunch, "parametres", pyjson.O("outil", o.Name(),
			"dossier", folder, "nom", "n", "consigne", "Accueil"))))
		if err != nil || res.Get("status") != "done" || o.received == nil {
			t.Fatalf("%s : lancement : %v %v", c.name, pyjson.Dumps(res, -1), err)
		}
		if o.received.RemoteControl != c.want {
			t.Errorf("%s : RemoteControl %v, attendu %v", c.name, o.received.RemoteControl, c.want)
		}
	}
}

func remoteControlSetting(enabled bool) *config.MachineConfig {
	return &config.MachineConfig{Tools: map[string]*config.ToolConfig{"cursor-agent": {RemoteControl: &enabled}}}
}
