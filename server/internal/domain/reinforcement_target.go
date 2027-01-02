package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type ReinforcementTarget struct {
	MachineID   int64
	MachineName string
	Repo        string
	CWD         string
}

func HasReinforcementProject(crewRepo string, holders []ReinforcementHolder) bool {
	if strings.TrimSpace(crewRepo) != "" {
		return true
	}
	for _, holder := range holders {
		if strings.TrimSpace(holder.Repo) != "" || strings.TrimSpace(holder.CWD) != "" {
			return true
		}
	}
	return false
}

func OrderReinforcementTargets(crewRepo string, holders []ReinforcementHolder, machines []ReinforcementMachine, now time.Time) []ReinforcementTarget {
	online := make(map[int64]ReinforcementMachine, len(machines))
	var onlineList []ReinforcementMachine
	for _, machine := range machines {
		if !IsMachineOnline(MachineLiveness{ConnectorSeenAt: machine.ConnectorSeenAt, SessionSeenAt: machine.SessionSeenAt}, now, MachineConnectorWindow, MachineSessionWindow) {
			continue
		}
		online[machine.MachineID] = machine
		onlineList = append(onlineList, machine)
	}
	slices.SortFunc(onlineList, func(left, right ReinforcementMachine) int {
		return cmp.Compare(left.MachineID, right.MachineID)
	})
	cleanCrewRepo := strings.TrimSpace(crewRepo)
	fallbackRepo := cleanCrewRepo
	seen := make(map[int64]bool, len(online))
	var targets []ReinforcementTarget
	for _, holder := range holders {
		repo := strings.TrimSpace(holder.Repo)
		cwd := strings.TrimSpace(holder.CWD)
		if fallbackRepo == "" && repo != "" {
			fallbackRepo = repo
		}
		targetRepo := cmp.Or(repo, cleanCrewRepo)
		if targetRepo == "" && cwd == "" {
			continue
		}
		machine, isOnline := online[holder.MachineID]
		if !isOnline || seen[holder.MachineID] {
			continue
		}
		seen[holder.MachineID] = true
		targets = append(targets, ReinforcementTarget{
			MachineID:   machine.MachineID,
			MachineName: cmp.Or(strings.TrimSpace(machine.MachineName), strings.TrimSpace(holder.MachineName)),
			Repo:        targetRepo,
			CWD:         cwd,
		})
	}
	if fallbackRepo == "" {
		return targets
	}
	for _, machine := range onlineList {
		if seen[machine.MachineID] {
			continue
		}
		if !machine.DeclaresRepo(fallbackRepo) {
			continue
		}
		seen[machine.MachineID] = true
		targets = append(targets, ReinforcementTarget{
			MachineID:   machine.MachineID,
			MachineName: strings.TrimSpace(machine.MachineName),
			Repo:        fallbackRepo,
		})
	}
	return targets
}
