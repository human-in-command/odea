package zcode

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

var _ contract.HoldsScopes = (*ZCode)(nil)

func (z *ZCode) HeldScopes() (names []string, pids []int) {
	engines := z.readEngines()
	z.lmu.Lock()
	defer z.lmu.Unlock()
	for _, r := range z.launchedList {
		if r.Terminated || r.Abandoned {
			continue
		}
		names = append(names, r.Scopes...)
		pids = append(pids, r.FirstPID)
		if ev := engines[r.Folder]; ev != nil {
			unit := ev.SystemdUnit
			if unit == "" {
				unit = machine.UnitName(scopePrefix + shortHash(r.Folder))
			}
			names = append(names, unit)
			pids = append(pids, ev.PID)
		}
	}
	return names, pids
}
