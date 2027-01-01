//go:build windows

package main

// --journal (set by the scheduled task, which has no journald) sends the error output to ~/.odea/journal/odea.log (rotating, 5 x 1 MB).
// The starts of a trial version are counted once the single-instance lock is taken: a start stopped on the lock is not a failure.
// A running executable cannot be replaced: the new process starts beside it, and the old one exits only after seeing it answer.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"odea/connector/internal/contract"
	"odea/connector/internal/journal"
	"odea/connector/internal/state"
	"odea/connector/internal/update"
	"odea/connector/internal/version"
)

const restartWait = 45 * time.Second

func beforeService(argv []string) []string {
	var rest []string
	toFile := false
	for _, a := range argv {
		if a == "--log" || a == "--journal" {
			toFile = true
			continue
		}
		rest = append(rest, a)
	}
	ch, err := state.Here()
	if err != nil {
		return rest
	}
	if toFile {
		if f, err := journal.Open(ch.Journal); err == nil {
			os.Stdout, os.Stderr = f, f
			_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
			_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(f.Fd()))
		}
	}
	return rest
}

func afterLock(m contract.Machine, ch state.Paths, locks []contract.Lock, service bool, log func(string)) {
	exe, err := os.Executable()
	if !service || err != nil || !strings.EqualFold(filepath.Dir(exe), ch.Bin) {
		return // a binary outside ~/.odea/bin (trial, compilation)
	}
	e := update.Read(ch.Update)
	if e.Trial == "" || e.Trial != version.Version || e.Ready {
		return
	}
	now := time.Now().UTC()
	e2, rollBack := update.AtStartupLock(e, version.Version, now, true)
	_ = update.Write(ch.Update, e2)
	if !rollBack {
		return
	}
	reason := update.FallbackReason(e2, now)
	v, err := update.RollBack(ch)
	if err != nil {
		log(fmt.Sprintf("update: version %s failed (%s), rollback impossible (%v): still serving", e.Trial, reason, err))
		return
	}
	log(fmt.Sprintf("update: version %s fails to start (%s): rolled back to %s, %s refused until the next release", v, reason, e.Previous, v))
	for _, vr := range locks {
		_ = vr.Release()
	}
	checkedRestart(m, ch.Binary, e.Previous, log)
}

// Closing the service is what restarts it: without it, nothing restarts a process started outside the task.
func restartAfterFallback(m contract.Machine, ch state.Paths, previousOne string, log func(string)) {
	if closeService != nil {
		closeService()
	}
	checkedRestart(m, ch.Binary, previousOne, log)
}

// Release the lock and socket before the new version starts: it is seen answering before this process exits.
func restartAfterUpdate(m contract.Machine, ch state.Paths, fresh string, log func(string)) {
	checkedRestart(m, ch.Binary, fresh, log)
}

// No answer: restart the scheduled task and exit with a failure (RestartOnFailure applies when this process is the task's own).
func checkedRestart(m contract.Machine, binary, expectedOne string, log func(string)) {
	pid, err := startOn(binary)
	if err != nil {
		log(fmt.Sprintf("restart on %s failed (%v): connector ABSENT; restarting scheduled task", binary, err))
		restartTask(m, log)
		os.Exit(1)
	}
	view, answers := awaitVersion(m, expectedOne, restartWait)
	if view == expectedOne {
		log(fmt.Sprintf("restarted on %s (pid %d): socket answers", expectedOne, pid))
		os.Exit(0)
	}
	if answers && view == "" {
		// A version from before 0.1.40 does not say its own: after falling
		// back to it, answering is enough.
		log(fmt.Sprintf("restarted on %s (pid %d): socket answers (without reporting its version, pre-0.1.40)", expectedOne, pid))
		os.Exit(0)
	}
	what := "no socket answers: connector ABSENT"
	if view != "" {
		what = "socket answers with " + view
	}
	log(fmt.Sprintf("restart on %s (pid %d): %s after %s; restarting scheduled task", expectedOne, pid, what, restartWait))
	restartTask(m, log)
	os.Exit(1)
}

func restartTask(m contract.Machine, log func(string)) {
	if s := m.Service(); s != nil {
		if err := s.Start(); err != nil {
			log(fmt.Sprintf("task restart failed (%v) → schtasks /Run /TN Odea", err))
		}
	}
}
