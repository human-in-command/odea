package zcode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/incidents"
)

func (z *ZCode) sendHold(r *launchedConversation, text string) error {
	z.holding.mu.Lock()
	mt := z.holding.byFolder[r.Folder]
	z.holding.mu.Unlock()
	if mt == nil {
		return errors.New("no engine running")
	}
	return mt.send(r.Key, text)
}

type emptyTurnErrorPayload struct {
	Error struct {
		Message   string `json:"message"`
		Retryable bool   `json:"retryable"`
	} `json:"error"`
}

type emptyTurnDetails struct {
	Event      string `json:"event"`
	SessionKey string `json:"session_key"`
}

func (mt *heldEngine) follow() {
	for ev := range mt.m.Events() {
		if ev.Type != "turn.completed" && ev.Type != "turn.failed" {
			continue
		}
		verdict := "ok"
		if ev.Type == "turn.failed" {
			// the payload of the failed turn often carries the cause (the exhausted plan): it
			// follows the verdict.
			if len(ev.Payload) > 0 {
				verdict = "echec " + string(ev.Payload)
			} else {
				verdict = "echec {}"
			}
		}
		if ev.Type == "turn.completed" && emptyTurn(ev.Payload) {
			// The engine reported a clean end, but nothing was produced: no
			// assistant text and no model usage. Delivering that as a success
			// would drop the messages silently, so it is a (retryable) failure.
			msg := "empty turn: the engine ended the turn with no assistant output and zero model usage"
			incidents.Report(incidents.Incident{
				Kind:     incidents.KindEmptyTurn,
				Severity: incidents.SeverityWarning,
				Tool:     "zcode",
				Message:  msg,
				Details:  incidents.MarshalDetails(emptyTurnDetails{Event: ev.Type, SessionKey: ev.SessionID}),
			})
			var p emptyTurnErrorPayload
			p.Error.Message = msg
			p.Error.Retryable = true
			b, _ := json.Marshal(p)
			verdict = "echec " + string(b)
		}
		mt.resolve(ev.SessionID, verdict)
	}
}

type presentRawField struct {
	Present bool
	Raw     json.RawMessage
}

func (f *presentRawField) UnmarshalJSON(b []byte) error {
	f.Present = true
	f.Raw = append([]byte(nil), b...)
	return nil
}

type turnCompletedPayload struct {
	Response   presentRawField `json:"response"`
	TokenCount *float64        `json:"tokenCount"`
}

// Only an explicit empty `response` with a zero or missing `tokenCount` counts: a payload without `response` is never judged empty.
func emptyTurn(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var p turnCompletedPayload
	if json.Unmarshal(raw, &p) != nil || !p.Response.Present {
		return false
	}
	if string(bytes.TrimSpace(p.Response.Raw)) != "null" {
		var s string
		if json.Unmarshal(p.Response.Raw, &s) != nil || strings.TrimSpace(s) != "" {
			return false
		}
	}
	return p.TokenCount == nil || *p.TokenCount == 0
}

// The watcher is set BEFORE the send: a short turn may end before the send returns. The wait lasts as long as the engine lives
// (a turn takes 10 to 40 min): a fixed delay would recreate duplicate turns. The error carries what the standard error gained
// during the turn, never an old line.
func (mt *heldEngine) send(session, text string) error {
	wait, err := mt.setTurn(session, text)
	if err != nil {
		return err
	}
	return wait()
}

type sessionSendParams struct {
	SessionID string `json:"sessionId"`
	Content   string `json:"content"`
}

// The spawn only waits for the send to be accepted: the end of the first turn is awaited in the background.
func (mt *heldEngine) setTurn(session, text string) (func() error, error) {
	before := mt.m.LastError()
	ch := make(chan string, 1)
	mt.mu.Lock()
	mt.ends[session] = ch
	mt.mu.Unlock()
	if _, err := mt.m.Call(context.Background(), "session/send", sessionSendParams{
		SessionID: session, Content: text}); err != nil {
		mt.mu.Lock()
		delete(mt.ends, session)
		mt.mu.Unlock()
		return nil, fmt.Errorf("%w %s", err, newFrom(before, mt.m.LastError()))
	}
	return func() error {
		for {
			select {
			case v := <-ch:
				if v != "ok" {
					payload := json.RawMessage(strings.TrimPrefix(v, "echec "))
					return &errTurn{payload: payload,
						stderr: newFrom(before, mt.m.LastError())}
				}
				return nil
			case <-time.After(30 * time.Second):
				if !mt.m.Alive() {
					mt.mu.Lock()
					delete(mt.ends, session)
					mt.mu.Unlock()
					return errors.New("engine exited mid-turn")
				}
			}
		}
	}, nil
}

// Test `!r.Terminated && !r.Abandoned`, not `r.Hold` alone: holdFailure and waitTurnEnd set `r.Hold = false` during the pause
// before a retry, for a conversation still alive.
func (z *ZCode) closeIfUseless(folder string) {
	z.lmu.Lock()
	stillThere := false
	for _, r := range z.launchedList {
		if r != nil && !r.Terminated && !r.Abandoned && r.Folder == folder {
			stillThere = true
			break
		}
	}
	z.lmu.Unlock()
	if stillThere {
		return
	}
	z.holding.mu.Lock()
	mt, ok := z.holding.byFolder[folder]
	if ok {
		delete(z.holding.byFolder, folder)
	}
	z.holding.mu.Unlock()
	if ok {
		mt.m.Close()
		z.removeEngine(folder)
		z.journal("engine for %s stopped: no held conversations left", folder)
	}
}
