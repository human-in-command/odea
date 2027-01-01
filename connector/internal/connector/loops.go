package connector

// The background loops (extracted from loops.go, which mixed actions,
// loops and detection): the main loop (choices, detection, declaration,
// actions) and its neighbours (sessions, accounts, restart if the binary
// changes on disk).

import (
	"errors"
	"fmt"
	"os"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/machine"
)

func isAgora(err error) (bool, int) {
	var r *api.Refusal
	if errors.As(err, &r) {
		return true, r.Code
	}
	var i *api.Unreachable
	return errors.As(err, &i), 0
}

// TimeoutsBeforeClose: after that many timeouts in a row, Loop closes the
// idle connections of the transport, as a reinforcement of the HTTP/2 health
// check of api.Transport (a dead connection that would still be reused).
const TimeoutsBeforeClose = 3

// consecutiveTimeouts: the count of timeouts in a row after `err` (a timeout
// increases it, a success or another error resets it).
func consecutiveTimeouts(n int, err error) int {
	if errors.Is(err, api.ErrTimeout) {
		return n + 1
	}
	return 0
}

// Loop follows `boucle`: choices, detection, declaration, actions.
func (c *Connector) Loop() {
	c.runLoop(nil)
}

type loopState struct {
	lastOne    time.Time
	loadedConf time.Time
	pause      time.Duration
	timeouts   int
}

func (c *Connector) runLoop(stop <-chan struct{}) {
	// Signal readiness as soon as the main loop starts, before any network call.
	c.notifyReady()
	wdStop := make(chan struct{})
	defer close(wdStop)
	var watchdog *loopWatchdog
	if c.WatchdogInterval > 0 && c.Notify != nil {
		watchdog = newLoopWatchdog(c.WatchdogInterval, c.Notify, time.Now)
		watchdog.start(wdStop)
	}
	go c.reportInterrupted(func(id string, res *ActionResult) { c.reportAction(id, res) })
	state := loopState{pause: time.Second}
	for {
		if loopStopped(stop) {
			return
		}
		watchdog.beat()
		err := c.loopStep(&state, watchdog)
		state.timeouts = consecutiveTimeouts(state.timeouts, err)
		if err == nil {
			continue
		}
		c.handleLoopError(&state, err)
		watchdog.beat()
		if sleepOrStop(stop, state.pause) {
			return
		}
		state.pause = min(state.pause*2, 60*time.Second)
		c.resetStaleConnections(&state)
	}
}

func loopStopped(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

func sleepOrStop(stop <-chan struct{}, delay time.Duration) bool {
	select {
	case <-stop:
		return true
	case <-time.After(delay):
		return false
	}
}

func (c *Connector) loopStep(state *loopState, watchdog *loopWatchdog) error {
	if err := c.syncLoopState(state, watchdog); err != nil {
		return err
	}
	watchdog.beat()
	path := fmt.Sprintf("/api/v3/connector/actions?wait=%d", WaitS)
	c.mu.Lock()
	cfgVersion := c.configVersion
	c.mu.Unlock()
	if cfgVersion.Truthy() {
		path += "&configuration=" + cfgVersion.String()
	}
	if !c.beginPoll() {
		time.Sleep(time.Second)
		return nil
	}
	raw, err := c.CallRaw("GET", path, nil, (WaitS+15)*time.Second, 0)
	watchdog.beat()
	if err != nil {
		c.endPoll(nil)
		return err
	}
	nextVersion, hasCfgVersion, servedVersion, actions := decodeConnectorActionsResponse(raw)
	c.endPoll(actions)
	if hasCfgVersion && !nextVersion.Equal(cfgVersion) {
		c.mu.Lock()
		c.configToReread = true
		c.mu.Unlock()
	}
	// the served version said by Odea wakes the update loop (once
	// per version — said_update.go).
	c.SayServedVersion(servedVersion)
	state.pause = time.Second
	for _, action := range actions {
		c.handleDecodedAction(action)
		watchdog.beat()
	}
	return nil
}

func (c *Connector) syncLoopState(state *loopState, watchdog *loopWatchdog) error {
	c.mu.Lock()
	toReread := c.configToReread
	c.mu.Unlock()
	if toReread || time.Since(state.loadedConf) > ConfigS {
		change, err := c.ReadConfig()
		if err != nil {
			return err
		}
		if change {
			c.invalidateDiscovery(state)
			select {
			case c.wakeup <- struct{}{}:
			default:
			}
		}
		state.loadedConf = time.Now()
		watchdog.beat()
	}
	if c.MaybeRefreshCatalog() {
		c.invalidateDiscovery(state)
	}
	if c.discoveryDue() {
		change := c.Detect()
		if (c.Reread(true) || change) && !state.lastOne.IsZero() {
			state.lastOne = time.Time{}
		}
		watchdog.beat()
	}
	for _, line := range c.HookConfirmedTools() {
		c.Journal(line)
	}
	if c.consentsChanged() {
		state.lastOne = time.Time{}
	}
	if time.Since(state.lastOne) > RedeclareS {
		if err := c.Declare(); err != nil {
			return err
		}
		state.lastOne = time.Now()
		watchdog.beat()
	}
	return nil
}

func (c *Connector) invalidateDiscovery(state *loopState) {
	c.mu.Lock()
	c.discoveredAt = time.Time{}
	c.mu.Unlock()
	state.lastOne = time.Time{}
}

func (c *Connector) discoveryDue() bool {
	period := machine.DiscoveryS
	if rules := c.Rules(); rules != nil && rules.EveryS != 0 {
		period = rules.EveryS
	}
	c.mu.Lock()
	discovered := c.discoveredAt
	c.mu.Unlock()
	return time.Since(discovered).Seconds() > period
}

func (c *Connector) handleLoopError(state *loopState, err error) {
	if ok, code := isAgora(err); ok {
		if code == 404 {
			state.lastOne = time.Time{}
		}
		c.Journal(fmt.Sprintf("Odea: %s; retrying in %.0f s", err, state.pause.Seconds()))
		return
	}
	c.Journal(fmt.Sprintf("error %T; retrying in %.0f s", err, state.pause.Seconds()))
}

func (c *Connector) resetStaleConnections(state *loopState) {
	// After the pause, not before: the expired stream of the last call
	// is only freed a moment after its return, and a connection that
	// still carries it is not idle — CloseIdleConnections would leave
	// it.
	if state.timeouts >= TimeoutsBeforeClose {
		api.Transport.CloseIdleConnections()
		c.Journal(fmt.Sprintf("%d consecutive timeouts: closing Odea connections, next one will be fresh", state.timeouts))
		state.timeouts = 0
	}
}

// SessionsLoop follows `boucle_sessions`.
func (c *Connector) SessionsLoop() {
	var sessions []ServedSession
	var readAt time.Time
	sentOnes := map[string]sentOk{}
	inError := false
	for {
		err := func() error {
			if time.Since(readAt) >= SessionsS || c.TakeRereadSessions() {
				s, err := c.ReadSessions()
				if err != nil {
					return err
				}
				sessions, readAt = c.closeEndedSessions(s), time.Now()
				opened := map[string]bool{}
				for _, x := range sessions {
					opened[x.idKey] = true
				}
				for k := range sentOnes {
					if !opened[k] {
						delete(sentOnes, k)
					}
				}
			}
			return c.SessionsRound(sessions, sentOnes)
		}()
		switch {
		case err == nil:
			if inError {
				c.Journal("sessions: restored")
			}
			inError = false
		default:
			if ok, _ := isAgora(err); ok {
				if !inError {
					c.Journal("sessions: Odea " + err.Error())
				}
				inError = true
			} else {
				c.Journal(fmt.Sprintf("sessions: error %T", err))
			}
		}
		step := time.Duration(*c.Metrics * float64(time.Second))
		if c.wakeSessionsCh == nil {
			time.Sleep(step)
			continue
		}
		select {
		case <-c.wakeSessionsCh:
			// a short debounce to let the tool start its turn right after
			// the delivery or declaration before reading ReadActivity.
			time.Sleep(250 * time.Millisecond)
			select {
			case <-c.wakeSessionsCh:
			default:
			}
		case <-time.After(step):
		}
	}
}

// AccountsLoop follows `boucle_comptes`: every QuotasS, earlier after a
// choice of the owner, never more than one reading every MinQuotasS. Each
// push first asks Odea for the slot of the accounts to read again
// (PushAccounts); the reading follows, for those it gives.
func (c *Connector) AccountsLoop() {
	for {
		start := time.Now()
		if err := c.PushAccounts(); err != nil {
			if ok, _ := isAgora(err); ok {
				c.Journal("accounts: Odea " + err.Error())
			} else {
				c.Journal(fmt.Sprintf("accounts: error %T", err))
			}
		}
		select {
		case <-c.wakeup:
		// earlier if Odea allows reading an account again before then.
		case <-time.After(c.accountsWait(time.Now())):
		}
		if rest := time.Duration(MinQuotasS*float64(time.Second)) - time.Since(start); rest > 0 {
			time.Sleep(rest)
		}
	}
}

// RestartLoop follows `boucle_relance`: the binary changed on disk
// (update): we stop, the service manager restarts.
func (c *Connector) RestartLoop() {
	for {
		time.Sleep(RestartS)
		if Fingerprint() != c.Fingerprint {
			c.Journal("connector files changed: stopping to restart on new version")
			if c.Stop != nil {
				c.Stop()
			} else {
				os.Exit(0)
			}
			return
		}
	}
}
