package installation

// Odea's address and the local settings. `decouverte.exclusions` holds absolute paths:
// discovery does not descend into them.

import (
	"errors"
	"os"
	"slices"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func readConf(path string) (*config.MachineConfig, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &config.MachineConfig{}, nil
	}
	if err != nil {
		return nil, err
	}
	return config.DecodeConfig(b)
}

func writeConf(path string, conf *config.MachineConfig) error {
	b, err := config.EncodeConfig(conf)
	if err != nil {
		return err
	}
	return machine.WriteAtomic(path, b, 0o600)
}

func SaveEnrollConfig(configPath, url, machineName string) error {
	if configPath == "" {
		return nil
	}
	conf, err := readConf(configPath)
	if err != nil {
		return err
	}
	changed := false
	if u := strings.TrimRight(strings.TrimSpace(url), "/"); u != "" && conf.URL != u {
		conf.URL = u
		changed = true
	}
	if m := strings.TrimSpace(machineName); m != "" && conf.Machine != m {
		conf.Machine = m
		changed = true
	}
	if !changed && machine.IsRegularFile(configPath) {
		return nil
	}
	return writeConf(configPath, conf)
}

func AddExclusions(conf *config.MachineConfig, paths []string) bool {
	if len(paths) == 0 || conf == nil {
		return false
	}
	if conf.Discovery != nil && conf.Discovery.Disabled {
		return false
	}
	if conf.Discovery == nil {
		conf.Discovery = &config.DiscoveryConfig{}
	}
	var current []string
	if conf.Discovery.Exclusions != nil {
		current = append(current, *conf.Discovery.Exclusions...)
	} else {
		current = append(current, machine.Exclusions...)
	}
	change := false
	for _, c := range paths {
		if !slices.Contains(current, c) {
			current = append(current, c)
			change = true
		}
	}
	if change {
		conf.Discovery.Exclusions = &current
	}
	return change
}

func home() string { return machine.PersonalFolder() }

func LocalService(m contract.Machine) contract.Service { return m.Service() }

func WithoutActivation() bool { return machine.WithoutActivation() }
