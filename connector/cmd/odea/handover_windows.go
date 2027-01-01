//go:build windows

package main

// Windows takeover: the only process ever terminated is the lock holder, opened ONCE (the handle pins it: a reused pid cannot slip in).
// It must be an agora from ~/.odea/bin and older than this one; the lock is checked again right before TerminateProcess.
// Never its children, never a process outside ~/.odea/bin.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/shim"
	"odea/connector/internal/state"
	"odea/connector/internal/update"
	"odea/connector/internal/version"
)

const shutdownDoneWait = 10 * time.Second

func takeOver(m contract.Machine, path string, ch state.Paths, service bool, log func(string)) contract.Lock {
	if exe, err := os.Executable(); !service || err != nil || !strings.EqualFold(filepath.Dir(exe), ch.Bin) {
		raw, _ := os.ReadFile(path)
		vs, answers, _ := socketState(m, 3*time.Second, "")
		log(refusedLockLine(path, update.ReadLockPID(raw), vs, answers, "no handover outside the service installed in "+ch.Bin))
		return nil
	}
	g := &windowsOperations{m: m, path: path, bin: ch.Bin, log: log}
	defer g.shut()
	r := update.HandOver(version.Version, g, update.Read(ch.Update))
	if r.Taken {
		return g.lock
	}
	log(refusedLockLine(path, r.Holder.PID, r.Holder.SocketVersion, g.answers,
		fmt.Sprintf("%s; lock still held after %d s", r.Decision.Reason, int(update.LockRetakeTimeout.Seconds()))))
	return nil
}

// The holder's handle is opened once per pid: a reused pid cannot slip in between the checks and the stop.
type windowsOperations struct {
	m       contract.Machine
	path    string
	bin     string
	log     func(string)
	lock    contract.Lock
	pid     int
	h       windows.Handle
	answers bool
}

func (g *windowsOperations) TakeLock() bool {
	if v, err := g.m.Lock(g.path); err == nil && v != nil {
		g.lock = v
		return true
	}
	return false
}

func (g *windowsOperations) Observed() update.Holder {
	raw, _ := os.ReadFile(g.path)
	pid := update.ReadLockPID(raw)
	if pid != g.pid {
		g.shut()
		g.pid = pid
		if pid > 0 {
			if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
				g.h = h
			} else if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
				g.h = 0
			}
		}
	}
	vs, answers, shutdown := socketState(g.m, 2*time.Second, stopSignal)
	g.answers = answers
	det := update.Holder{PID: pid, Self: os.Getpid(), SocketVersion: vs, ShutdownSignal: shutdown}
	if pid > 0 && g.h == 0 {
		det.Missing = !processExists(pid)
	}
	if g.h != 0 {
		det.ImageInBin = update.AgoraImage(processImage(g.h), g.bin)
		det.Created = processCreation(g.h)
		var code uint32
		det.Missing = windows.GetExitCodeProcess(g.h, &code) == nil && code != 259 // STILL_ACTIVE (259): the process is still running, not exited.
	}
	return det
}

func (g *windowsOperations) RequestShutdown() {
	shim.SendSignal(g.m, stopSignal, stopPayload(version.Version), 5*time.Second, false)
}

// Check again that the lock is still held by this pid, right before TerminateProcess.
func (g *windowsOperations) Finish(pid int) error {
	if pid != g.pid || g.h == 0 {
		return fmt.Errorf("process %d unreachable: never terminated blindly", pid)
	}
	if !machine.LockHeld(g.path) {
		return nil
	}
	if raw, _ := os.ReadFile(g.path); update.ReadLockPID(raw) != pid {
		return fmt.Errorf("lock holder changed during check: nothing terminated")
	}
	var code uint32
	if windows.GetExitCodeProcess(g.h, &code) != nil || code != 259 { // STILL_ACTIVE (259): the process is still running, not exited.
		return nil
	}
	if err := windows.TerminateProcess(g.h, 1); err != nil {
		return err
	}
	_, _ = windows.WaitForSingleObject(g.h, uint32(shutdownDoneWait/time.Millisecond))
	g.log(fmt.Sprintf("handover: pid %d (%s) terminated", pid, processImage(g.h)))
	return nil
}

func (g *windowsOperations) Now() time.Time        { return time.Now() }
func (g *windowsOperations) Sleep(d time.Duration) { time.Sleep(d) }
func (g *windowsOperations) Journal(l string)      { g.log(l) }

func (g *windowsOperations) shut() {
	if g.h != 0 {
		windows.CloseHandle(g.h)
		g.h = 0
	}
}

// processExists: false only if Windows says this pid does not exist
// (access denied: it exists).
func processExists(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err == nil {
		windows.CloseHandle(h)
		return true
	}
	return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
}

func processImage(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func processCreation(h windows.Handle) time.Time {
	var c, e, k, u windows.Filetime
	if err := windows.GetProcessTimes(h, &c, &e, &k, &u); err != nil {
		return time.Time{}
	}
	return time.Unix(0, c.Nanoseconds()).UTC()
}

// schtasks /End does not reach a connector running outside the task: stop it through its socket first.
func stopBeforeRestart(m contract.Machine, fresh string, say func(string)) {
	vs, answers, shutdown := socketState(m, 3*time.Second, stopSignal)
	send, line := shutdownBeforeRestartDecision(vs, answers, shutdown, fresh)
	if line != "" {
		say(line)
	}
	if !send {
		return
	}
	who := vs
	if who == "" {
		who = "in place"
	}
	shim.SendSignal(m, stopSignal, stopPayload(fresh), 5*time.Second, false)
	end := time.Now().Add(update.WaitShutdownRequested)
	for time.Now().Before(end) {
		if _, r, _ := socketState(m, time.Second, ""); !r {
			say(fmt.Sprintf("connector %s stopped on request", who))
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	say(fmt.Sprintf("connector %s still there after the stop request; the new version will take over at startup", who))
}
