package zcode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/tools/turnspine"
)

// errTurn: a failed turn, with the payload of turn.failed (the engine's "retryable"
// lives there) and what the engine's standard error gained during the turn (the
// plan's 429).
type errTurn struct {
	payload json.RawMessage
	stderr  string
}

func (e *errTurn) Error() string {
	b := []byte("{}")
	if len(e.payload) > 0 {
		b = e.payload
	}
	return fmt.Sprintf("turn failed: %s %s", b, e.stderr)
}

// Auth and configuration failures are not resumed: restarting the same engine does not repair them.
// Judged on the error text (engine payload, standard error, sentinel messages).
var noResumeWords = []string{
	"unauthorized", "forbidden", "invalid api key", "invalid_api_key",
	"authentication unavailable", "key unavailable", "key reader not wired",
	"unknown model", "model not found", "invalid request",
}

var noResumeCodes = []string{"401", "403"}

// statusCodeIn: code stands in s as a number of its own — the digits of a path, of
// a name or of a longer number are not a status.
func statusCodeIn(s, code string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], code)
		if i < 0 {
			return false
		}
		start := from + i
		// a dot ends a sentence or joins a name: what lies beyond it decides
		before, _ := utf8.DecodeLastRuneInString(strings.TrimSuffix(s[:start], "."))
		after, _ := utf8.DecodeRuneInString(strings.TrimPrefix(s[start+len(code):], "."))
		if !joins(before) && !joins(after) {
			return true
		}
		from = start + 1
	}
}

// joins: r, next to a number, makes it a part of a path, a name or a longer number.
func joins(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(`/\_-~`, r)
}

// The engine's `retryable` may sit at the first level or nested; its form varies with the failure.
func retryableIn(raw json.RawMessage) (value, found bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return false, false
	}
	if r, ok := obj["retryable"]; ok {
		var b *bool
		if json.Unmarshal(r, &b) == nil && b != nil {
			return *b, true
		}
	}
	for _, v := range obj {
		if r, ok := retryableIn(v); ok {
			return r, true
		}
	}
	return false, false
}

// The engine's `retryable` is authoritative when present; without it, the auth and configuration words say no,
// and doubt favors the resume (bounded by maxResumeAttempts).
func resumePossible(why error) bool {
	if why == nil {
		return false
	}
	var t *errTurn
	if errors.As(why, &t) {
		if r, ok := retryableIn(t.payload); ok {
			return r
		}
	}
	s := strings.ToLower(why.Error())
	for _, m := range noResumeWords {
		if strings.Contains(s, m) {
			return false
		}
	}
	for _, c := range noResumeCodes {
		if statusCodeIn(s, c) {
			return false
		}
	}
	return true
}

// A failed hold is retried on the holding, never elsewhere. On a resumable failure the session is neither closed (it would be
// archived and detached, killing the retry's watch) nor the engine cut (the resume needs it). An ENDED conversation has nothing
// more to set: its failure is logged only.
func (z *ZCode) holdFailure(r *launchedConversation, orElse string, why error) {
	z.lmu.Lock()
	finished := r.Terminated
	z.lmu.Unlock()
	if finished {
		z.journal("conversation %s: terminal failure (%s: %s) — ended", r.Key, orElse, contract.JournalCause(why.Error()))
		return
	}
	// Recognized by type before anything reads the text, which names servers and
	// files chosen by the owner.
	if mcpconf.IsGlobalRefusal(why) {
		z.holdRefused(r, why)
		return
	}
	if contract.ModelGone(why.Error()) {
		// model gone: no resume attempt — abandonHold reports TurnGaveUp and
		// closes the session; the session state says to relaunch with another model
		z.abandonHold(r, fmt.Sprintf("model gone (%s)", orElse), why)
		return
	}
	if turnAlreadyRunning(why) {
		z.waitTurnEnd(r, orElse, why)
		return
	}
	z.lmu.Lock()
	r.busySince = time.Time{}
	z.lmu.Unlock()
	if !resumePossible(why) {
		z.abandonHold(r, fmt.Sprintf("resume not attempted, non-retryable failure (%s)", orElse), why)
		return
	}
	z.lmu.Lock()
	r.Hold = false
	r.resumeAttempts++
	abandon := r.resumeAttempts > maxResumeAttempts
	var pause time.Duration
	if !abandon {
		pause = resumePause(r.resumeAttempts)
		r.nextTry = time.Now().Add(pause)
	}
	z.persist()
	z.lmu.Unlock()
	if abandon {
		z.abandonHold(r, fmt.Sprintf("resume abandoned after %d attempts (%s)", maxResumeAttempts, orElse), why)
		return
	}
	z.journal("conversation %s: hold failure (%s): %s — messages kept in mailbox, resuming in %s (attempt %d/%d)",
		r.Key, orElse, contract.JournalCause(why.Error()), pause, r.resumeAttempts, maxResumeAttempts)
}

// The global MCP audit refused the resume: the conversation and its mailbox stay, no attempt is spent, and each try
// re-reads the files and allowlist. Every try is reported to Odea; the journal logs each reason once.
func (z *ZCode) holdRefused(r *launchedConversation, why error) {
	reason := why.Error()
	z.lmu.Lock()
	newReason := reason != r.refusal
	r.refusal = reason
	r.refusals++
	r.Hold = false
	r.busySince = time.Time{}
	pause := turnspine.RefusalWait(r.refusals)
	r.nextTry = time.Now().Add(pause)
	z.persist()
	z.lmu.Unlock()
	if newReason {
		z.journal("conversation %s: %s — messages kept in mailbox, waiting", r.Key, reason)
	}
	z.TurnFailed(r.Key, false, reason)
}

// 'A prompt is already running' is not a turn failure: the conversation stays spawned and the resume comes back after busyPause,
// without using up resumeAttempts. The wait is bounded by maxBusyWait.
func (z *ZCode) waitTurnEnd(r *launchedConversation, orElse string, why error) {
	z.lmu.Lock()
	if r.busySince.IsZero() {
		r.busySince = time.Now()
	}
	since := time.Since(r.busySince)
	abandon := since > maxBusyWait
	if !abandon {
		r.Hold = false
		r.nextTry = time.Now().Add(busyPause)
	}
	z.persist()
	z.lmu.Unlock()
	if abandon {
		z.abandonHold(r, fmt.Sprintf("resume abandoned: engine still reports a turn in progress after waiting %s (%s)",
			since.Round(time.Second), orElse), why)
		return
	}
	z.journal("conversation %s: a turn is still running in the engine (%s) — waiting without penalty, retrying in %s (waiting %s, max %s)",
		r.Key, orElse, busyPause, since.Round(time.Second), maxBusyWait)
}

// No more automatic resume: the conversation is left to the operator (session closed, engine cut if it no longer serves,
// reason kept in the table). The watcher of a turn in flight is reused: the engine says nothing about a session closed mid-flight,
// and a silent wait counted it dead forever.
func (z *ZCode) abandonHold(r *launchedConversation, what string, why error) {
	pattern := what + ": " + contract.JournalCause(why.Error())
	key, folder := r.Key, r.Folder
	z.lmu.Lock()
	first := r.Turns == 0
	z.lmu.Unlock()
	// Before the polling sees the end: the session still is in its threads.
	z.TurnGaveUp(key, first, fmt.Sprintf("%s: %v", what, why))
	z.holding.mu.Lock()
	mt := z.holding.byFolder[folder]
	z.holding.mu.Unlock()
	if mt != nil && key != "" {
		mt.resolve(key, "echec {\"error\":\"session closed by Odea\"}")
	}
	if mt != nil && key != "" && mt.m.Alive() {
		_, _ = mt.m.Call(context.Background(), "session/close",
			sessionIDParams{SessionID: key})
	}
	z.lmu.Lock()
	r.Hold, r.Terminated = false, true
	r.Abandoned, r.AbandonReason = true, pattern
	r.nextTry, r.resumeAttempts, r.busySince = time.Time{}, 0, time.Time{}
	z.persist()
	z.lmu.Unlock()
	z.closeIfUseless(folder)
	z.journal("conversation %s: %s — messages kept in mailbox, manual resume needed", key, pattern)
}
