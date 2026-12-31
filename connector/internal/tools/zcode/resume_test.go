package zcode

// Test pids are implausible (4,000,000,000 and a few): no real process can answer and
// no cut can disturb anyone.

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
)

type processMachine struct {
	simulatedMachine
	process map[int]string
}

func (m *processMachine) ProcessAlive(pid int, start string) (bool, error) {
	d, ok := m.process[pid]
	return ok && start != "" && d == start, nil
}

func (m *processMachine) ProcessStart(pid int) (string, error) {
	return m.process[pid], nil
}

func shortenCut(t *testing.T) {
	t.Helper()
	oldest := cutTimeout.Load()
	cutTimeout.Store(int64(30 * time.Millisecond))
	t.Cleanup(func() { cutTimeout.Store(oldest) })
}

const (
	relayPID  = 4000000001
	enginePID = 4000000002
)

func resumeBench(t *testing.T) (*ZCode, *processMachine, string) {
	t.Helper()
	outsideDevMachine(t)
	shortenCut(t)
	d := t.TempDir()
	mach := &processMachine{process: map[int]string{relayPID: "d1", enginePID: "d2"}}
	if err := os.MkdirAll(filepath.Join(d, "etat"), 0o700); err != nil {
		t.Fatal(err)
	}
	z := &ZCode{gitRoot: fakeRepo, machine: mach, base: filepath.Join(d, "absente.sqlite"),
		mailboxes: filepath.Join(d, "mailbox"), stateDir: filepath.Join(d, "etat"),
		conf: &config.ToolConfig{}, metrics: map[string]datedMetric{},
		launchedList: map[string]*launchedConversation{}, Journal: func(string) {},
		holding: holding{byFolder: map[string]*heldEngine{}}}
	// A re-adopted monitor writes its state until its last line, sometimes after the last
	// assertion: the directory is removed only after it.
	t.Cleanup(func() {
		done := make(chan struct{})
		go func() { z.followedSet.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("suivi de tour réadopté encore en cours à la fin de l'essai")
		}
	})
	return z, mach, filepath.Join(d, "etat", "m.sock")
}

// TurnsInFlight also drops ENDED conversations, in case a watcher lingered.
func TestInFlightTurnsFiltersFinished(t *testing.T) {
	fake := newFakeEngine()
	z, _, _ := holdBench(t, fake)
	mt := &heldEngine{m: fake, ends: map[string]chan string{}}
	mt.ends["sess_morte"] = make(chan string, 1)
	mt.ends["sess_vivante"] = make(chan string, 1)
	z.holding.mu.Lock()
	z.holding.byFolder = map[string]*heldEngine{"/w": mt}
	z.holding.mu.Unlock()
	z.lmu.Lock()
	z.launchedList["jm"] = &launchedConversation{Job: "jm", Key: "sess_morte", Folder: "/w", Terminated: true}
	z.launchedList["jv"] = &launchedConversation{Job: "jv", Key: "sess_vivante", Folder: "/w"}
	z.lmu.Unlock()
	v := z.TurnsInFlight()
	if len(v) != 1 || v[0] != "conversation tenue sess_vivante" {
		t.Fatalf("seule la vivante compte : %v", v)
	}
}

func TestSetEngineRelayWithoutScope(t *testing.T) {
	z, _, _ := resumeBench(t)
	cfg := SentinelConfig{Binary: "/x/zcode", Folder: "/w", Builtin: "/x/b.json", Personal: "/x/p.json"}
	if _, err := z.setEngineRelay(cfg, "/w"); !errors.Is(err, errNoRelay) {
		t.Fatalf("sans horsService : errPasDeRelais, pas %v", err)
	}
	z.holding.offService = func(cmd []string, _ string) []string { return cmd }
	if _, err := z.setEngineRelay(cfg, "/w"); !errors.Is(err, errNoRelay) {
		t.Fatalf("scope refusé : errPasDeRelais, pas %v", err)
	}
	z.holding.offService = func(cmd []string, u string) []string {
		return append([]string{"/bin/systemd-run", "--user"}, cmd...)
	}
	// The guard stops here: the real command would otherwise really go out.
}

// Wiring is tested, not only the brick: the real New must set offService, or the relay is
// never set up. The REAL TOOL is built here.
func TestNewPlugsOutsideService(t *testing.T) {
	outsideDevMachine(t)
	z := New(machine.LocalePath(), &config.ToolConfig{}, nil)
	if z.holding.offService == nil {
		t.Fatal("Nouveau branche machine.HorsDuService : sans lui, le relais " +
			"ne se pose jamais (repli silencieux en tuyaux directs)")
	}
	if reflect.ValueOf(z.holding.offService).Pointer() != reflect.ValueOf(machine.OutsideService).Pointer() {
		t.Fatal("c'est machine.HorsDuService qui est branché, pas un autre geste")
	}
}
