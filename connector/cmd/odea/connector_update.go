package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/delivery"
	"odea/connector/internal/grammar"
	"odea/connector/internal/machine"
	"odea/connector/internal/operations"
	"odea/connector/internal/state"
	"odea/connector/internal/tools"
	"odea/connector/internal/update"
	"odea/connector/internal/version"
)

const (
	firstUpdate    = 2 * time.Minute
	betweenUpdates = time.Hour
)

const stopSignal = contract.SignalStop

var closeService func()

// Keep the "pour" key beside "for": a connector of a previous version reads only "pour".
// Senders (Windows) and reader share these keys: a key mismatch once refused every stop on request.
func stopPayload(version string) stopSignalPayload {
	return stopSignalPayload{For: version, Pour: version}
}

func stopPurpose(sig json.RawMessage) string {
	b := bytes.TrimSpace(sig)
	if len(b) == 0 || b[0] != '{' {
		return ""
	}
	var p stopSignalPayload
	_ = json.Unmarshal(b, &p)
	if p.For != "" {
		return p.For
	}
	return p.Pour
}

func shutdownSignal(c *connector.Connector, log func(string)) operations.Signal {
	return func(sig json.RawMessage, _ int, _ bool) ([]byte, error) {
		purpose := stopPurpose(sig)
		ok, reason := update.AcceptShutdown(version.Version, purpose)
		if !ok {
			return encodeSignalJSON(signalMessageReply{Code: grammar.REFUSAL, Output: "stop refused: " + reason})
		}
		log("shutdown requested via socket: " + reason)
		go func() {
			time.Sleep(300 * time.Millisecond) // the response leaves first
			if c.Stop != nil {
				c.Stop()
			}
		}()
		return encodeSignalJSON(signalMessageReply{Code: grammar.OK, Output: reason})
	}
}

// Fallback: exit and let the service manager restart the previous version; on Windows, restart it and check it answers.
func updateGuard(m contract.Machine, ch state.Paths, log func(string)) {
	e := update.Read(ch.Update)
	if !e.OnTrial(version.Version) {
		return
	}
	log(fmt.Sprintf("update: version %s on trial (previous %s)", e.Trial, e.Previous))
	go func() {
		time.Sleep(max(time.Second, time.Until(e.Since.Add(update.ReadyTimeout))))
		if update.Read(ch.Update).Ready {
			return
		}
		v, err := update.RollBack(ch)
		if err != nil {
			log(fmt.Sprintf("update: version %s not ready in %s, rollback failed (%v)", e.Trial, update.ReadyTimeout, err))
			return
		}
		log(fmt.Sprintf("update: version %s not ready in %s: rolled back to %s", v, update.ReadyTimeout, e.Previous))
		restartAfterFallback(m, ch, e.Previous, log)
	}()
}

func markReady(c *connector.Connector, ch state.Paths, loadedConf bool, log func(string)) {
	for i := 0; !loadedConf && i < 6; i++ {
		time.Sleep(10 * time.Second)
		_, err := c.ReadConfig()
		loadedConf = err == nil
		if loadedConf {
			reparerHooks(c, ch, log) // the choices read late, the startup repair too
			c.PurgeSessionSecrets()
		}
	}
	if !loadedConf {
		return
	}
	e := update.Read(ch.Update)
	if e.OnTrial(version.Version) {
		if err := update.MarkReady(ch); err == nil {
			log(fmt.Sprintf("update: version %s ready", version.Version))
		}
	}
}

const turnsInFlightSignal = contract.SignalTurnsInFlight

const (
	suspendDeliverySignal = contract.SignalSuspendDelivery
	liftDeliverySignal    = contract.SignalLiftDelivery
)

func turnsInFlight(tools []contract.Tool) []string {
	var out []string
	for _, o := range tools {
		if t, ok := o.(contract.TurnsInFlight); ok {
			out = append(out, t.TurnsInFlight()...)
		}
	}
	return out
}

type drainSignalPayload struct {
	Update string            `json:"update"`
	Hints  map[string]string `json:"hints"`
}

// A bare signal, or one from a version before the payload, means no drain: empty version, no hints.
func drainSignal(sig json.RawMessage) (version string, hints map[string]string) {
	b := bytes.TrimSpace(sig)
	if len(b) == 0 || b[0] != '{' {
		return "", nil
	}
	var p drainSignalPayload
	_ = json.Unmarshal(b, &p)
	version = strings.TrimSpace(p.Update)
	if p.Hints != nil {
		hints = map[string]string{}
		for k, v := range p.Hints {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				hints[k] = trimmed
			}
		}
	}
	return version, hints
}

// The drain's wait excludes the calling session: the command's own variables first, ancestry as fallback.
// Known limit: with two ZCode turns in flight in one engine, the ancestry cannot tell them apart.
func callingSession(sv *operations.Service, pid int, aPID bool, hints map[string]string) string {
	for _, trial := range []struct {
		pid  int
		aPID bool
	}{{0, false}, {pid, aPID}} {
		id, err := sv.Identifier(trial.pid, trial.aPID, hints, "")
		if err != nil || id == nil || id.SessionID == 0 {
			continue
		}
		sessions, err := sv.Sessions(operations.FreshSessionsS)
		if err != nil {
			continue
		}
		for _, entry := range sessions {
			if entry.SessionID == id.SessionID {
				return entry.SessionKey
			}
		}
	}
	return ""
}

type drainSet struct {
	mu         sync.Mutex
	version    string
	inProgress bool
}

func (d *drainSet) noteDown(version string, turns []string, excluded bool, journal func(string)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case version == "":
		d.version, d.inProgress = "", false
		return
	case version != d.version:
		d.version, d.inProgress = version, len(turns) > 0
	case d.inProgress && len(turns) == 0:
		d.inProgress = false
		journal("update: no more turns in flight")
		return
	case !d.inProgress && len(turns) > 0:
		d.inProgress = true
	default:
		return
	}
	if len(turns) > 0 {
		l := fmt.Sprintf("update %s: waiting for %d turn(s) in flight (%s)", version, len(turns), strings.Join(turns, ", "))
		if excluded {
			l += " — command's own turn excluded"
		}
		journal(l)
	}
}

func updateLoop(c *connector.Connector, ch state.Paths, shut func(), log func(string), deliverer *delivery.Deliverer) {
	if exe, err := os.Executable(); err != nil || filepath.Dir(exe) != ch.Bin {
		return // a binary outside ~/.odea/bin (trial, compilation) is not replaced
	}
	// The keys are read again at each round, so that TOFU pinning done since the last round is taken into account.
	saidNoKey := false
	wakeup := c.UpdateWakeup()
	select {
	case <-wakeup:
	case <-time.After(firstUpdate):
	}
	for {
		if len(update.KeysFromConfig(ch.Config)) == 0 {
			if !saidNoKey {
				log("update: no pinned publication key, waiting")
				saidNoKey = true
			}
			select {
			case <-wakeup:
			case <-time.After(betweenUpdates):
			}
			continue
		}
		saidNoKey = false
		checkForUpdate(c, ch, shut, log, deliverer)
		select {
		case <-wakeup:
			log("update: woken (version announced by Odea or authentication refused): checking right away")
		case <-time.After(betweenUpdates):
		}
	}
}

func checkForUpdate(c *connector.Connector, ch state.Paths, shut func(), log func(string), deliverer *delivery.Deliverer) {
	m, err := update.ReadManifest(c.URL, c.Token())
	if err != nil {
		return
	}
	target, reason := update.Pick(m, c.MachineName(), update.Read(ch.Update))
	if target == nil {
		if !strings.HasPrefix(reason, "up to date") {
			log("update: " + reason)
		}
		return
	}
	installUpdate(c, ch, shut, log, deliverer, m, target)
}

// Drain before replacing: delivery is suspended while the turns in flight finish (at most update.MaxTurnsWait), so no new turn starts.
func installUpdate(c *connector.Connector, ch state.Paths, shut func(), log func(string), deliverer *delivery.Deliverer, m *update.Manifest, target *update.Target) {
	wait := func() {
		log("update " + m.Version + ": binary tested; replacing after draining turns in flight")
		if deliverer != nil {
			deliverer.Suspend("update " + m.Version)
		}
		c.CloseIntake()
		update.AwaitTurns(func() []string { return append(turnsInFlight(c.Tools), c.ActionsInFlight()...) },
			update.MaxTurnsWait, update.TurnsWaitStep, nil, log)
	}
	if err := update.Install(m, target, ch, tryBinary, wait); err != nil {
		log(fmt.Sprintf("update %s refused: %v", m.Version, err))
		if deliverer != nil {
			deliverer.Lift() // nothing was replaced: the machine does not stay mute
		}
		c.OpenIntake()
		return
	}
	log(fmt.Sprintf("update: %s installed, restarting on new version", m.Version))
	shut()
	restartAfterUpdate(c.Machine, ch, m.Version, log)
}

// Only the binary of ~/.odea/bin writes the tools' hooks: a trial or compilation binary must not touch the machine's settings.
func reparerHooks(c *connector.Connector, ch state.Paths, log func(string)) {
	if !installedBinary(ch) {
		return
	}
	for _, l := range c.RepairHooks() {
		log(l)
	}
}

func installedBinary(ch state.Paths) bool {
	exe, err := os.Executable()
	return err == nil && filepath.Dir(exe) == ch.Bin
}

// The configuration is backed up before a repaired one is written.
func reparerBinaires(m contract.Machine, path string, conf *config.MachineConfig, log func(string)) {
	lines, change := connector.RepairBinaries(conf, connector.Executables(tools.All(m, nil, nil)),
		machine.PersonalFolder(), func(exe string) string {
			p, err := exec.LookPath(exe)
			if err != nil {
				return ""
			}
			return p
		})
	for _, l := range lines {
		log("tools: " + l)
	}
	if !change {
		return
	}
	p := machine.Expand(path)
	if ch, err := state.Here(); err == nil && machine.IsRegularFile(p) {
		if _, err := machine.Backup(p, ch.Backups); err != nil {
			log(fmt.Sprintf("tools: cannot back up %s (%v): config.json not rewritten", p, err))
			return
		}
	}
	content, err := config.EncodeConfig(conf)
	if err == nil {
		err = machine.WriteAtomic(p, content, 0o600)
	}
	if err != nil {
		log(fmt.Sprintf("tools: %s not rewritten (%v)", p, err))
	}
}

func frenchUseFile() string {
	paths, err := state.Here()
	if err != nil {
		return ""
	}
	return paths.French
}
