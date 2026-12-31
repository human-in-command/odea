//go:build !windows

package main

// Outside Windows there is no takeover: systemd (KillMode=control-group) and launchd (kickstart -k) stop the instance in place.

import (
	"os"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/state"
	"odea/connector/internal/update"
)

func takeOver(m contract.Machine, path string, _ state.Paths, _ bool, log func(string)) contract.Lock {
	raw, _ := os.ReadFile(path)
	vs, answers, _ := socketState(m, 3*time.Second, "")
	log(refusedLockLine(path, update.ReadLockPID(raw), vs, answers, "single instance"))
	return nil
}

func stopBeforeRestart(contract.Machine, string, func(string)) {}
