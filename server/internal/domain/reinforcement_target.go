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
	hasHolderCWD := false
	seen := make(map[int64]bool, len(online))
	var targets []ReinforcementTarget
	for _, holder := range holders {
		repo := strings.TrimSpace(holder.Repo)
		cwd := strings.TrimSpace(holder.CWD)
		if cwd != "" {
			hasHolderCWD = true
		}
		if fallbackRepo == "" && repo != "" {
			fallbackRepo = repo
		}
		machine, isOnline := online[holder.MachineID]
		if !isOnline || seen[holder.MachineID] {
			continue
		}
		seen[holder.MachineID] = true
		targets = append(targets, ReinforcementTarget{
			MachineID:   machine.MachineID,
			MachineName: cmp.Or(strings.TrimSpace(machine.MachineName), strings.TrimSpace(holder.MachineName)),
			Repo:        cmp.Or(repo, cleanCrewRepo),
			CWD:         cwd,
		})
	}
	if fallbackRepo == "" && hasHolderCWD {
		return targets
	}
	for _, machine := range onlineList {
		if seen[machine.MachineID] {
			continue
		}
		if fallbackRepo != "" && !machine.DeclaresRepo(fallbackRepo) {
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
