package gemini

// The turn state, activity, context and tokens of a Gemini conversation held by
// `agy acp`.

import (
	"time"

	"odea/connector/internal/contract"
)

// geminiTokens: the persisted total of a conversation.
type geminiTokens struct {
	Input          int64  `json:"input"`
	Output         int64  `json:"output"`
	CacheRead      int64  `json:"cache_read"`
	CacheWrite     int64  `json:"cache_write"`
	Turns          int64  `json:"turns"`
	Requests       *int64 `json:"requests,omitempty"`
	WithCacheWrite bool   `json:"with_cache_write,omitempty"`
	// Context: the context fill (`usage_update` of agy acp), and ContextAt the
	// moment it was taken.
	Context   int64  `json:"context,omitempty"`
	ContextAt string `json:"context_at,omitempty"`
}

// geminiStepTokens: the counters carried by one completed step of a turn,
// as agy writes them in transcript.jsonl.
type geminiStepTokens struct {
	Input     int64
	CacheRead int64
	Output    int64
}

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z") }

func (a *Agent) nowISO() string {
	return a.now().UTC().Format("2006-01-02T15:04:05.000000Z")
}

// saidReply: what the log says of a turn's reply.
func (a *Agent) saidReply(c *conversation, text string) string {
	a.mu.Lock()
	since := c.TurnSince
	a.mu.Unlock()
	return contract.JournalReply(text, since, time.Now())
}

// acpPromptWaitsBackground: under `agy acp`, when a turn starts a `run_command`
// background task (`IsDaemon: false`), `agy acp` keeps the JSON-RPC
// `session/prompt` request open (`WaitForConversationFullyIdle`) even after the
// model has finished its turn (`PLANNER_RESPONSE` without `tool_calls`). Returns
// true (and the timestamp of the end of the model step) if and only if the current
// ACP prompt has already gone past `acpStepBefore` in `transcript.jsonl` and the
// model has come back to rest there: the session is then free to receive a new
// `session/prompt` (ACP steering) at once, without waiting for the end of the task.
func (a *Agent) acpPromptWaitsBackgroundWith(c *conversation, ts transcriptState) (bool, string) {
	if c == nil {
		return false, ""
	}
	a.mu.Lock()
	inACPTurn := c.inACPTurn
	promptID := c.promptIDACP
	stepBefore := c.acpStepBefore
	conv := c.Conversation
	finished := c.Terminated
	acpAlive := c.acp != nil && c.acp.Alive()
	awaitsFirst := c.awaitsFirst
	a.mu.Unlock()
	if finished || !inACPTurn || awaitsFirst || !acpAlive || conv == "" {
		return false, ""
	}
	if !ts.known || ts.working || ts.lastStep <= stepBefore {
		return false, ""
	}
	a.mu.Lock()
	samePrompt := !c.Terminated && c.inACPTurn && c.promptIDACP == promptID
	a.mu.Unlock()
	if !samePrompt {
		return false, ""
	}
	return true, ts.since
}

const maxTranscriptWakeTimeout = 10 * time.Minute

func (a *Agent) now() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}

// transcriptStateOutsideTurnFrom: interprets `transcript.jsonl` when no `session/prompt`
// of the connector is in flight (`!occ`). An unfinished step of the transcript only
// signals an autonomous internal wake-up of `agy acp`:
//  1. if it is after the end of the connector's last turn (`lastStep >
//     *turnEndStep` when known, otherwise `ModTime > turnEnded`) — rules out a
//     `session/prompt` cut upstream (e.g. `⚠ NOT_FOUND (code 404)`) without a
//     final `PLANNER_RESPONSE` nor `ERROR_MESSAGE` in the transcript;
//  2. and if the file has moved less than `maxTranscriptWakeTimeout` ago — rules
//     out an internal wake-up that itself aborted silently.
func (a *Agent) transcriptStateOutsideTurnFrom(ts transcriptState, turnEnded string, turnEndStep *int) (working bool, since string, known bool) {
	if !ts.known {
		return false, "", false
	}
	if !ts.working {
		return false, ts.since, true
	}
	if turnEndStep != nil && ts.lastStep <= *turnEndStep {
		return false, turnEnded, true
	}
	if ts.modTime.IsZero() {
		return false, turnEnded, true
	}
	if turnEndStep == nil && turnEnded != "" {
		if tFin, err := time.Parse(time.RFC3339Nano, turnEnded); err == nil && !ts.modTime.After(tFin) {
			return false, turnEnded, true
		}
	}
	if a.now().Sub(ts.modTime) > maxTranscriptWakeTimeout {
		return false, turnEnded, true
	}
	return true, ts.since, true
}

// busyForDelivery: true if and only if an active model turn holds the
// conversation (active prompt of the connector or internal wake-up of `agy acp`,
// in which case the `PostInvocation` hook delivers in the middle of the turn
// without interrupting a synchronous tool). False when an ACP `session/prompt` is
// only waiting for the end of a background task after `Done.`: `pousser()` then
// immediately sends a new `session/prompt` that makes the old one yield
// (`stopReason: "end_turn"`) while keeping the background task alive.
func (a *Agent) busyForDelivery(c *conversation) bool {
	if c == nil {
		return false
	}
	a.mu.Lock()
	occ := a.turnBusy(c)
	awaitsFirst := c.awaitsFirst
	turnEnded := c.TurnEnd
	var endStep *int
	if c.TurnEndStep != nil {
		sf := *c.TurnEndStep
		endStep = &sf
	}
	var path string
	if !c.Terminated && c.Conversation != "" && ((occ && !awaitsFirst) || (!occ && c.acp != nil && c.acp.Alive())) {
		path = a.transcriptPath(c.Conversation)
	}
	a.mu.Unlock()

	ts := transcriptState{lastStep: -1}
	if path != "" {
		ts = a.readTranscriptState(path)
	}
	if occ {
		// A zombie session/prompt (no ACP progress, no transcript advance)
		// must not freeze delivery on "handed over - agent busy" forever.
		if a.expireStalledACPTurnWith(c, ts) {
			return false
		}
		waitsBackground, _ := a.acpPromptWaitsBackgroundWith(c, ts)
		return !waitsBackground
	}
	if path != "" {
		if working, _, known := a.transcriptStateOutsideTurnFrom(ts, turnEnded, endStep); known && working {
			return true
		}
	}
	return false
}

// ReadTurnState: contract.ReadsTurnState — a turn is still running (active prompt
// started by the connector, or internal wake-up of `agy acp` visible in the
// transcript while the ACP process lives; false if the model has finished speaking
// and is only waiting for a background task).
func (a *Agent) ReadTurnState(s *contract.LocalSession) (bool, bool, error) {
	a.mu.Lock()
	c := a.convs[s.Key]
	a.mu.Unlock()
	if c == nil {
		return false, false, nil
	}
	return a.busyForDelivery(c), true, nil
}

func (a *Agent) ReadTurnStateCondition(s *contract.LocalSession) string {
	return a.followedCondition(s)
}

// ReadActivity: contract.ReadsActivity — working during an active model step
// (connector prompt or internal wake-up of `agy acp`) or while a live
// non-daemon background task (command or subagent) is executing, idle
// otherwise (including when only a standing daemon or schedule timer exists).
// No permission wait (bypass).
func (a *Agent) ReadActivity(s *contract.LocalSession) (contract.Activity, bool, error) {
	a.mu.Lock()
	c := a.convs[s.Key]
	if c == nil {
		a.mu.Unlock()
		return contract.Activity{}, false, nil
	}
	occ := a.turnBusy(c)
	awaitsFirst := c.awaitsFirst
	acpAlive := c.acp != nil && c.acp.Alive()
	since := c.TurnSince
	turnEnded := c.TurnEnd
	var endStep *int
	if c.TurnEndStep != nil {
		sf := *c.TurnEndStep
		endStep = &sf
	}
	var path string
	if !c.Terminated && c.Conversation != "" && ((occ && !awaitsFirst) || (!occ && acpAlive)) {
		path = a.transcriptPath(c.Conversation)
	}
	a.mu.Unlock()

	ts := transcriptState{lastStep: -1}
	if path != "" {
		ts = a.readTranscriptState(path)
	}
	if occ {
		// Same zombie-turn expiry as busyForDelivery: an expired turn reads
		// idle instead of working.
		if a.expireStalledACPTurnWith(c, ts) {
			a.mu.Lock()
			turnEnded = c.TurnEnd
			a.mu.Unlock()
		} else {
			return a.readInTurnActivityWith(c, since, turnEnded, ts), true, nil
		}
	}
	if !occ && path != "" {
		if working, dep, known := a.transcriptStateOutsideTurnFrom(ts, turnEnded, endStep); known {
			if working {
				return contract.Activity{State: contract.ActivityWorking, Detail: "tour", Since: dep}, true, nil
			}
			if dep != "" {
				turnEnded = dep
			}
		}
	}
	if a.hasActiveBackgroundWorkWith(c, false, ts) {
		bgSince := turnEnded
		if bgSince == "" {
			bgSince = since
		}
		return contract.Activity{State: contract.ActivityWorking, Detail: "background", Since: bgSince}, true, nil
	}
	return contract.Activity{State: contract.ActivityIdle, Since: turnEnded}, true, nil
}

func (a *Agent) ReadActivityCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// readInTurnActivityWith: the activity of a conversation still holding an active
// model turn (prompt of the connector); ts is its transcript snapshot.
func (a *Agent) readInTurnActivityWith(c *conversation, since, turnEnded string, ts transcriptState) contract.Activity {
	if waitsBackground, bgEnd := a.acpPromptWaitsBackgroundWith(c, ts); waitsBackground {
		if a.hasActiveBackgroundWorkWith(c, true, ts) {
			bgSince := since
			if bgSince == "" {
				bgSince = bgEnd
			}
			return contract.Activity{State: contract.ActivityWorking, Detail: "background", Since: bgSince}
		}
		if bgEnd != "" {
			turnEnded = bgEnd
		}
		return contract.Activity{State: contract.ActivityIdle, Since: turnEnded}
	}
	return contract.Activity{State: contract.ActivityWorking, Detail: "tour", Since: since}
}

type tokensConfirmedKey struct {
	hasTokens  bool
	input      int64
	output     int64
	cacheRead  int64
	cacheWrite int64
	turns      int64
	withCW     bool
	hasReq     bool
	requests   int64
	hasLCS     bool
	lcs        int
	hasTES     bool
	tes        int
}

type tokensReadCache struct {
	valid     bool
	conv      string
	resetVer  uint64
	stepsVer  uint64
	floor     int
	confirmed tokensConfirmedKey
	nilResult bool
	result    contract.Tokens
}

func confirmedKeyFor(c *conversation) tokensConfirmedKey {
	k := tokensConfirmedKey{}
	if c.Tokens != nil {
		k.hasTokens = true
		k.input = c.Tokens.Input
		k.output = c.Tokens.Output
		k.cacheRead = c.Tokens.CacheRead
		k.cacheWrite = c.Tokens.CacheWrite
		k.turns = c.Tokens.Turns
		k.withCW = c.Tokens.WithCacheWrite
		if c.Tokens.Requests != nil {
			k.hasReq = true
			k.requests = *c.Tokens.Requests
		}
	}
	if c.LastConfirmedStep != nil {
		k.hasLCS = true
		k.lcs = *c.LastConfirmedStep
	}
	if c.TurnEndStep != nil {
		k.hasTES = true
		k.tes = *c.TurnEndStep
	}
	return k
}

func knownConfirmedFloor(c *conversation) (int, bool) {
	if c.LastConfirmedStep != nil {
		return *c.LastConfirmedStep, true
	}
	if c.Tokens != nil && c.Tokens.Turns > 0 {
		if c.TurnEndStep != nil {
			return *c.TurnEndStep, true
		}
		return 0, false
	}
	return -1, true
}

func clampReportedFloor(c *conversation, t contract.Tokens) contract.Tokens {
	if t.Input < c.reportedFloor.Input {
		t.Input = c.reportedFloor.Input
	}
	if t.Output < c.reportedFloor.Output {
		t.Output = c.reportedFloor.Output
	}
	if t.CacheRead < c.reportedFloor.CacheRead {
		t.CacheRead = c.reportedFloor.CacheRead
	}
	if t.CacheWrite < c.reportedFloor.CacheWrite {
		t.CacheWrite = c.reportedFloor.CacheWrite
	}
	if c.reportedFloor.WithCacheWrite {
		t.WithCacheWrite = true
	}
	if c.reportedFloor.WithRequests {
		t.WithRequests = true
	}
	if t.Requests < c.reportedFloor.Requests {
		t.Requests = c.reportedFloor.Requests
	}
	c.reportedFloor = t
	return t
}

// ReadTokens: contract.ReadsTokens — the confirmed total of finished turns
// plus the counters of transcript steps still in flight (step_index above the
// confirmed floor), accumulated across reads: confirmed + inFlight(steps >
// floor). At the return of session/prompt, confirmed += resp.Usage and the
// floor jumps to the last step (reconciles thoughtTokens / cache_write, no
// derivation from usage_update). The per-counter reportedFloor guarantees the
// result never decreases (rule 5), even if the transcript is truncated or a
// turn outgrows the 128 KiB read tail. The transcript is read outside a.mu:
// snapshot under the lock, disk I/O unlocked, reconcile under the lock.
func (a *Agent) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	a.mu.Lock()
	c := a.convs[s.Key]
	if c == nil {
		a.mu.Unlock()
		return nil, nil
	}
	conv := c.Conversation
	cache := c.tokensCache
	knownFloor, hasKnownFloor := knownConfirmedFloor(c)
	legacyReqUnknown := c.Tokens != nil && c.Tokens.Requests == nil && c.Tokens.Turns > 0
	a.mu.Unlock()

	var obs transcriptTokenSnap
	if conv != "" {
		useUnchanged := cache.valid && cache.conv == conv
		useDelta := useUnchanged && hasKnownFloor && !legacyReqUnknown
		obs = a.readTranscriptTokens(conv, useUnchanged, useDelta, cache.resetVer, cache.stepsVer, knownFloor)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	confirmed := confirmedKeyFor(c)
	sameConv := c.Conversation == conv
	if sameConv && c.tokensCache.valid && c.tokensCache.conv == conv &&
		c.tokensCache.confirmed == confirmed &&
		(conv == "" || (obs.unchanged && obs.resetVer == c.tokensCache.resetVer && obs.stepsVer == c.tokensCache.stepsVer)) {
		if c.tokensCache.nilResult {
			return nil, nil
		}
		t := c.tokensCache.result
		return &t, nil
	}
	return reconcileTokensLocked(c, conv, sameConv, confirmed, obs)
}

func reconcileTokensLocked(c *conversation, conv string, sameConv bool, confirmed tokensConfirmedKey, obs transcriptTokenSnap) (*contract.Tokens, error) {
	// Start from the confirmed totals (from finished turns).
	var t contract.Tokens
	if c.Tokens != nil {
		t.Input = c.Tokens.Input
		t.Output = c.Tokens.Output
		t.CacheRead = c.Tokens.CacheRead
		t.CacheWrite = c.Tokens.CacheWrite
		t.WithCacheWrite = c.Tokens.WithCacheWrite
		if c.Tokens.Requests != nil {
			t.Requests = *c.Tokens.Requests
			t.WithRequests = true
		} else if c.Tokens.Turns == 0 {
			t.WithRequests = true
		}
	} else {
		t.WithRequests = true
	}
	// Confirmed floor: the last step already reflected in the totals above.
	floor := -1
	switch {
	case c.LastConfirmedStep != nil:
		floor = *c.LastConfirmedStep
	case c.Tokens != nil && c.Tokens.Turns > 0:
		// Session persisted before incremental reading: the totals already
		// include every finished turn, so the historical transcript must not
		// be re-counted as in flight. Floor = end of the last turn if known,
		// else the last step currently in the transcript (beginACPTurn
		// persists a stepBefore baseline when the next turn starts).
		if c.TurnEndStep != nil {
			floor = *c.TurnEndStep
		} else if sameConv {
			for step := range obs.steps {
				if step > floor {
					floor = step
				}
			}
		}
	}
	// Pre-upgrade conversation without a persisted request count: start from
	// the historical transcript up to the confirmed floor, not from zero. If
	// the transcript is absent/empty or the conversation changed, leave
	// WithRequests false (unknown, never zero).
	if c.Tokens != nil && c.Tokens.Requests == nil && c.Tokens.Turns > 0 && sameConv && len(obs.steps) > 0 {
		t.WithRequests = true
		for step := range obs.steps {
			if step <= floor {
				t.Requests++
			}
		}
	}
	// Merge the newly observed steps into the accumulator (same conversation
	// only: a re-attach during the unlocked read discards this round's merge).
	if sameConv {
		switch {
		case obs.incremental:
			if len(obs.deltas) > 0 {
				if c.inFlightSteps == nil {
					c.inFlightSteps = map[int]geminiStepTokens{}
				}
				for _, d := range obs.deltas {
					if d.step > floor {
						c.inFlightSteps[d.step] = d.tk
					}
				}
			}
		case !obs.unchanged && len(obs.steps) > 0 && obs.maxPlanStep > floor:
			if c.inFlightSteps == nil {
				c.inFlightSteps = map[int]geminiStepTokens{}
			}
			for step, tk := range obs.steps {
				if step > floor {
					c.inFlightSteps[step] = tk
				}
			}
		}
	}
	for step, tk := range c.inFlightSteps {
		if step > floor {
			t.Input += tk.Input
			t.Output += tk.Output
			t.CacheRead += tk.CacheRead
			t.Requests++
		}
	}
	t = clampReportedFloor(c, t)
	nilResult := c.Tokens == nil && t.Input == 0 && t.Output == 0 && t.CacheRead == 0 && t.CacheWrite == 0 && t.Requests == 0
	if sameConv && !obs.transient {
		c.tokensCache = tokensReadCache{
			valid:     true,
			conv:      conv,
			resetVer:  obs.resetVer,
			stepsVer:  obs.stepsVer,
			floor:     floor,
			confirmed: confirmed,
			nilResult: nilResult,
			result:    t,
		}
	} else {
		c.tokensCache.valid = false
	}
	if nilResult {
		return nil, nil
	}
	return &t, nil
}

func (a *Agent) ReadTokensCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// ReadContext: contract.ReadsContext — the context fill observed on
// `usage_update` of `agy acp` (or the last persisted fill). The window (Max) comes
// from the model catalog.
func (a *Agent) ReadContext(s *contract.LocalSession) (*contract.Context, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.convs[s.Key]
	if c == nil {
		return nil, nil
	}
	// Active agy acp server: usage_update feeds LastContext live.
	if c.acp != nil {
		if n, at := c.acp.LastContext(); n > 0 {
			return &contract.Context{Used: n, At: at, Nature: contract.NatureFill}, nil
		}
	}
	if c.Tokens == nil || c.Tokens.Context <= 0 {
		return nil, nil
	}
	return &contract.Context{Used: c.Tokens.Context, At: c.Tokens.ContextAt,
		Nature: contract.NatureFill}, nil
}

func (a *Agent) ReadContextCondition(s *contract.LocalSession) string { return a.followedCondition(s) }

// followedCondition: the session is a conversation spawned by this connector.
func (a *Agent) followedCondition(s *contract.LocalSession) string {
	if s == nil {
		return "unreadable session"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.convs[s.Key] == nil {
		return "conversation not spawned by this connector"
	}
	return ""
}
