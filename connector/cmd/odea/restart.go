package main

import (
	"fmt"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/shim"
	"odea/connector/internal/update"
)

func serviceRemedy(goos string, held bool) string {
	switch goos {
	case "windows":
		if held {
			return "schtasks /End /TN Odea, then schtasks /Run /TN Odea; log: ~/.odea/logs/odea.log"
		}
		return "schtasks /Run /TN Odea; log: ~/.odea/logs/odea.log"
	case "darwin":
		return "launchctl kickstart -k gui/$(id -u)/org.odea.poste; log: ~/.odea/logs/odea.log"
	}
	return "systemctl --user restart odea.service; log: journalctl --user -u odea.service"
}

func restartLine(expectedOne, view string, answers bool, goos string) (string, bool) {
	switch {
	case view == expectedOne && view != "":
		return "service restarted on the new version (" + expectedOne + " answers on the socket)", true
	case !answers:
		return "service NOT restarted: connector absent, no socket answers → " + serviceRemedy(goos, false), false
	case view == "":
		return "service NOT restarted on the new version: the connector that answers does not say its version (before 0.1.40)" +
			" (" + expectedOne + " expected) → " + serviceRemedy(goos, true), false
	}
	return "service NOT restarted on the new version: the connector that answers is on " + view +
		" (" + expectedOne + " expected) → " + serviceRemedy(goos, true), false
}

func connectorMissingLine(address string, err error, held bool, pid int, goos string) string {
	if held {
		who := "a process"
		if pid > 0 {
			who = fmt.Sprintf("process %d", pid)
		}
		return fmt.Sprintf("connector: ABSENT in fact — %s holds the connector's lock but its socket does not answer (socket %s: %v) → %s",
			who, address, err, serviceRemedy(goos, true))
	}
	return fmt.Sprintf("connector: ABSENT — no connector runs on this machine (socket %s: %v) → %s",
		address, err, serviceRemedy(goos, false))
}

func refusedLockLine(path string, pid int, version string, answers bool, reason string) string {
	switch {
	case !answers:
		return fmt.Sprintf("another connector holds the lock (%s, pid %d) but its socket does not answer: stopping (%s);"+
			" connector ABSENT in fact until it answers", path, pid, reason)
	case version == "":
		version = "unknown: its socket does not report it"
	}
	return fmt.Sprintf("another connector is already running on this machine (lock %s, pid %d, version %s): stopping (%s)",
		path, pid, version, reason)
}

// Versions before 0.1.40 do not report their binary version: the empty string means "not said".
func socketState(m contract.Machine, d time.Duration, signal string) (v string, answers, known bool) {
	rep := shim.Ping(m, d)
	if rep == nil {
		return "", false, false
	}
	for _, x := range rep.Strings("signals") {
		known = known || x == signal
	}
	return update.PingVersion(rep), true, known
}

func awaitVersion(m contract.Machine, expectedOne string, timeout time.Duration) (string, bool) {
	end := time.Now().Add(timeout)
	for {
		v, answers, _ := socketState(m, 2*time.Second, "")
		if v == expectedOne || !time.Now().Before(end) {
			return v, answers
		}
		time.Sleep(time.Second)
	}
}

// A connector of unknown version but a known stop signal (0.1.39) gets the signal: it judges (update.AcceptShutdown).
func shutdownBeforeRestartDecision(view string, answers, shutdown bool, fresh string) (bool, string) {
	switch {
	case !answers:
		return false, ""
	case view != "" && !update.Older(view, fresh):
		return false, ""
	case !shutdown:
		if view == "" {
			view = "unknown version"
		}
		return false, fmt.Sprintf("connector in place: %s, which does not know how to stop on request; the new version will take over at startup", view)
	}
	return true, ""
}
