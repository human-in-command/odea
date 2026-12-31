package connector

// What Odea hears of the turns that fail: the cause of a spawn whose first
// turn fails, and, once per series, that a session can no longer be woken.

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	// wakeFailures: a wake-up may fail once or twice and then pass; a missing
	// sign-in is said at once.
	wakeFailures = 3
	// turnReportRetry: between two attempts of a report Odea did not take.
	turnReportRetry = time.Minute
)

// turnTroubles: the failures in a row of each session. Its lock is taken under
// no other.
type turnTroubles struct {
	mu        sync.Mutex
	bySession map[string]*turnTrouble
}

type turnTrouble struct {
	failures int  // the current failure series (wake threshold)
	seq      int  // every failure seen, monotonic
	reported bool // the current series was reported
	triedAt  time.Time
	well     bool // the ONE fact: does the server know this session is fine?

	confirmed string
}

type turnSuccessBody struct {
	SessionKey string `json:"session_key"`

	CredentialFingerprint string `json:"credential_fingerprint,omitempty"`
}

type turnFailureBody struct {
	SessionKey string `json:"session_key"`
	Cause      string `json:"cause"`
	Kind       string `json:"kind"`
	SignIn     bool   `json:"sign_in"`
	FirstTurn  bool   `json:"first_turn"`
	GaveUp     bool   `json:"gave_up"`

	CredentialFingerprint string `json:"credential_fingerprint,omitempty"`
}

// due: records how a turn ended; true when Odea must hear of the failure now.
// A success resets the failure series; whether a success is reported is
// successDue, decided by the single fact "well".
func (t *turnTroubles) due(id string, r contract.TurnResult, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r.Cause == "" {
		if x := t.bySession[id]; x != nil {
			x.failures, x.reported, x.triedAt = 0, false, time.Time{}
		}
		return false
	}
	x := t.bySession[id]
	if x == nil {
		if t.bySession == nil {
			t.bySession = map[string]*turnTrouble{}
		}
		x = &turnTrouble{}
		t.bySession[id] = x
	}
	x.failures++
	x.seq++
	if x.reported || now.Sub(x.triedAt) < turnReportRetry {
		return false
	}
	if !r.First && !r.GaveUp && !r.PlanExhausted && x.failures < wakeFailures && !contract.SignInNeeded(r.Cause) &&
		!contract.ModelGone(r.Cause) && !contract.CutByLimit(r.Cause) {
		return false
	}
	x.reported, x.triedAt = true, now
	x.well = false // a reported failure: the server no longer knows the session is fine
	return true
}

// successDue: a success is reported exactly when the server does not know the
// session is fine — the first success since the connector started, or any
// success after a reported failure.
func (t *turnTroubles) successDue(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.bySession[id]
	return x == nil || !x.well
}

func (t *turnTroubles) credentialConfirmed(id, fingerprint string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.bySession[id]
	return fingerprint == "" || x != nil && x.confirmed == fingerprint
}

func (t *turnTroubles) confirmCredential(id, fingerprint string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if x := t.bySession[id]; x != nil {
		x.confirmed = fingerprint
	}
}

// beginSuccess: a success report is being sent; returns the failure counter
// at send time, to compare when the answer arrives.
func (t *turnTroubles) beginSuccess(id string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.bySession[id]
	if x == nil {
		if t.bySession == nil {
			t.bySession = map[string]*turnTrouble{}
		}
		x = &turnTrouble{}
		t.bySession[id] = x
	}
	return x.seq
}

// endSuccess: the server answered the success report — set "well" only if no
// failure arrived while the report was in flight; a lost call changes nothing.
func (t *turnTroubles) endSuccess(id string, seqSent int, answered bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.bySession[id]
	if x == nil {
		return
	}
	if answered && x.seq == seqSent {
		x.well = true
	}
}

// unsent: the report did not reach Odea, the next failure tries again.
func (t *turnTroubles) unsent(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if x := t.bySession[id]; x != nil {
		x.reported = false
	}
}

// wait: the spawn did work before its first turn failed; that failure counts
// as one of the wake-ups in a row.
func (t *turnTroubles) wait(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if x := t.bySession[id]; x != nil {
		x.reported, x.triedAt = false, time.Time{}
	}
}

func decodeTurnSuccessResponse(raw []byte) (apiv3.TurnSuccessResponse, bool) {
	if len(raw) == 0 {
		return apiv3.TurnSuccessResponse{}, false
	}
	var resp apiv3.TurnSuccessResponse
	if json.Unmarshal(raw, &resp) != nil {
		return apiv3.TurnSuccessResponse{}, false
	}
	return resp, true
}

func decodeTurnFailureWait(raw []byte) bool {
	payload := raw
	if len(payload) == 0 {
		return false
	}
	var resp apiv3.TurnFailureResponse
	if json.Unmarshal(payload, &resp) == nil {
		return resp.Wait
	}
	var rawResp struct {
		Wait json.RawMessage `json:"wait"`
	}
	if json.Unmarshal(payload, &rawResp) != nil {
		return false
	}
	return rawTruthy(rawResp.Wait)
}

// failureKind (pure): the closed kind of a failed turn. A plan the tool stopped
// on is a quota by its fact; the words of the cause are read only otherwise.
func failureKind(r contract.TurnResult) apiv3.TurnFailureKind {
	if r.CredentialRefused {
		return apiv3.TurnFailureCredential
	}
	if r.PlanExhausted {
		return apiv3.TurnFailureQuota
	}
	return contract.ClassifyFailure(r.Cause)
}

// NoteTurn: contract.ReportsTurns, for the tool `tool`.
func (c *Connector) NoteTurn(tool string, r contract.TurnResult) {
	id := tool + "|" + r.Key
	if r.Cause == "" {
		// a turn that really succeeded: the only report that clears a
		// 'turn' failure state on the session
		report := c.turns.successDue(id) || !c.turns.credentialConfirmed(id, r.CredentialFingerprint)
		c.turns.due(id, r, time.Now()) // resets the failure series
		if !report {
			return
		}
		seqSent := c.turns.beginSuccess(id)
		go func() {
			raw, err := c.CallRaw("POST", "/api/v3/connector/turn-success",
				turnSuccessBody{SessionKey: r.Key, CredentialFingerprint: r.CredentialFingerprint}, 5*time.Second, 0)
			if err != nil {
				// not marked: the next success reports again
				c.turns.endSuccess(id, seqSent, false)
				c.Journal(fmt.Sprintf("%s: successful turn not reported to Odea (%v)", tool, err))
				return
			}
			_, _ = decodeTurnSuccessResponse(raw)
			c.turns.endSuccess(id, seqSent, true)
			c.turns.confirmCredential(id, r.CredentialFingerprint)
		}()
		return
	}
	if !c.turns.due(id, r, time.Now()) {
		return
	}
	send := func() {
		body := turnFailureBody{
			SessionKey: r.Key,
			Cause:      contract.PublicCause(r.Cause),
			Kind:       string(failureKind(r)),
			SignIn:     !r.CredentialRefused && contract.SignInNeeded(r.Cause),
			FirstTurn:  r.First,
			GaveUp:     r.GaveUp,

			CredentialFingerprint: r.CredentialFingerprint,
		}
		raw, err := c.CallRaw("POST", "/api/v3/connector/turn-failures", body, 5*time.Second, 0)
		if err != nil {
			c.turns.unsent(id)
			c.Journal(fmt.Sprintf("%s: failed turn not reported to Odea (%v)", tool, err))
			return
		}
		if decodeTurnFailureWait(raw) {
			c.turns.wait(id)
		}
	}
	if r.First || r.GaveUp {
		send()
		return
	}
	go send()
}
