// The stream: Odea's long poll, per served session, and its loop.
package delivery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// -- the stream ------------------------------------------------------------

// StreamSessionRequest is one session entry in POST /api/v3/connector/wait.
type StreamSessionRequest struct {
	SessionID int64   `json:"session_id"`
	After     *string `json:"after"`
	Listening bool    `json:"listening"`
	State     string  `json:"state"`
	Blocked   *string `json:"blocked,omitempty"`
}

type waitRequest struct {
	Wait     int                    `json:"wait"`
	Sessions []StreamSessionRequest `json:"sessions"`
}

// Request follows `demande`: what the stream asks for a session.
func (l *Deliverer) Request(s *Served) StreamSessionRequest {
	tool := l.Tools[s.Tool]
	listener, _, _ := contract.Properties(tool)
	if !listener && l.WatchUp != nil && l.WatchUp(s.Tool, s.Key) {
		// The idle watch holds its connection to the service: the session is
		// listening (the watch itself no longer beats to Odea).
		listener = true
	}
	if r, ok := tool.(contract.ConnectorWakeup); ok && !listener && r.WokenByConnector(s.Key) {
		// the connector restarts it itself (spawned ZCode).
		listener = true
	}
	currentState := "alive_idle"
	if t, ok := tool.(contract.ReadsTurnState); ok && listener {
		func() {
			defer func() {
				if r := recover(); r != nil {
					l.journal(fmt.Sprintf("ReadTurnState(%s): recovered panic (%v)", s.Key, r))
				}
			}()
			if inTurn, known, err := t.ReadTurnState(s.Session); err == nil && known && inTurn {
				currentState = "alive_busy"
			}
		}()
	}
	var after *string
	if s.After != "" {
		a := s.After
		after = &a
	}
	d := StreamSessionRequest{
		SessionID: s.SessionID,
		After:     after,
		Listening: listener,
		State:     currentState,
	}
	if b, ok := s.Delivery.(contract.BlockableDelivery); ok {
		// said at each call, "" included — the block is thus lifted even
		// after a restart of the connector or an outage.
		blk := boundBlockage(b.Blockage())
		d.Blocked = &blk
	}
	return d
}

// maxBlockage: the server's bound on `blocked`; beyond it, the
// whole call of the stream would be refused.
const maxBlockage = 200

func boundBlockage(reason string) string {
	r := []rune(strings.Join(strings.Fields(reason), " "))
	if len(r) > maxBlockage {
		r = append(r[:maxBlockage-1], '…')
	}
	return string(r)
}

// OneTurn follows `un_tour`: one call of the stream and what it brings back.
// False if there was nothing to ask.
func (l *Deliverer) OneTurn() bool {
	if l.Suspended() {
		return false // suspended, the stream asks nothing any more
	}
	now := l.Clock()
	l.mu.Lock()
	l.Wakeup.Clear()
	var readyList []*Served
	var later []float64
	for _, s := range l.list() {
		if s.closed {
			continue
		}
		if l.held(s.Tool) {
			later = append(later, now+EntriesS)
			continue
		}
		if s.nextTry <= now {
			readyList = append(readyList, s)
		} else {
			later = append(later, s.nextTry)
		}
	}
	l.mu.Unlock()
	if len(readyList) == 0 {
		return false
	}
	l.SendAcks()
	// What Odea had taken when this poll leaves: those receipts exist, it
	// will not serve them again; only the ones taken while the poll is in
	// flight stay aside from its page (pendingAck).
	l.mu.Lock()
	for _, s := range readyList {
		s.pollSeq = l.ackSeq
		clear(s.acked)
	}
	l.mu.Unlock()
	requests := make([]StreamSessionRequest, len(readyList))
	for i, s := range readyList {
		requests[i] = l.Request(s)
	}
	wait := PollWait(now, later)
	raw, err := l.send("POST", "/api/v3/connector/wait", waitRequest{Wait: wait, Sessions: requests},
		time.Duration(wait+20)*time.Second, 0)
	if err != nil {
		var rf *api.Refusal
		switch {
		case errors.As(err, &rf):
			kind := fmt.Sprintf("odea-%d", rf.Code)
			if rf.Code >= 500 {
				kind = "odea-http"
			}
			l.inOutage(kind, err.Error())
		default:
			l.inOutage("odea-down", err.Error())
		}
		return true
	}
	l.endOfOutage()
	rejections, pages := decodeConnectorWait(raw)
	for _, rej := range rejections {
		l.applyWaitRejection(rej)
	}
	for _, page := range pages {
		l.mu.Lock()
		s := l.servedList[page.sessionID]
		l.mu.Unlock()
		if s != nil && !s.closed && !l.Suspended() {
			// the suspension fell during the long poll — the page is not
			// dropped off (no new turn starts), and nothing is lost: the
			// cursor does not advance, it will come back at resumption.
			l.depositNormalized(s, page.items)
		}
	}
	l.CollectEntries()
	l.SendAcks()
	return true
}

type decodedWaitRejection struct {
	sessionID int64
	code      string
	cause     string
}

type decodedWaitPage struct {
	sessionID int64
	items     []normalizedItem
}

type rawWaitSessionPage struct {
	SessionID json.RawMessage   `json:"session_id"`
	Items     []json.RawMessage `json:"items"`
}

type rawWaitEnvelope struct {
	Sessions []json.RawMessage `json:"sessions"`
	Rejected []json.RawMessage `json:"rejected"`
}

func decodeWaitRejectionsTyped(list []apiv3.ConnectorWaitRejected) ([]decodedWaitRejection, bool) {
	out := make([]decodedWaitRejection, 0, len(list))
	for _, r := range list {
		if r.SessionID <= 0 || r.Code == "" || r.Cause == "" {
			return nil, false
		}
		out = append(out, decodedWaitRejection{
			sessionID: r.SessionID,
			code:      string(r.Code),
			cause:     r.Cause,
		})
	}
	return out, true
}

func decodeWaitRejectionsRaw(rawList []json.RawMessage) []decodedWaitRejection {
	out := make([]decodedWaitRejection, 0, len(rawList))
	for _, elem := range rawList {
		xo, _ := rawObjectMap(elem)
		sid, _ := jsonInt(xo["session_id"])
		out = append(out, decodedWaitRejection{
			sessionID: sid,
			code:      jsonPyStr(xo["code"]),
			cause:     jsonPyStr(xo["cause"]),
		})
	}
	return out
}

func hasLegacyMessageFields(itemRaw json.RawMessage) bool {
	item, ok := rawObjectMap(itemRaw)
	if !ok {
		return false
	}
	mo, ok := rawObjectMap(item["message"])
	if !ok {
		return false
	}
	if _, hasFor := mo["for"]; hasFor {
		return true
	}
	req, ok := rawObjectMap(mo["request"])
	if !ok {
		return false
	}
	_, hasAnn := req["announcement"]
	return hasAnn
}

func decodeWaitPagesTyped(pages []apiv3.ConnectorWaitSessionPage, raw []byte, rawPages []rawWaitSessionPage) ([]decodedWaitPage, bool) {
	checkLegacy := bytes.Contains(raw, []byte(`"for"`)) || bytes.Contains(raw, []byte(`"announcement"`))
	out := make([]decodedWaitPage, 0, len(pages))
	for pi, p := range pages {
		if p.SessionID <= 0 {
			return nil, false
		}
		var rawItems []json.RawMessage
		if pi < len(rawPages) {
			rawItems = rawPages[pi].Items
		}
		items := make([]normalizedItem, 0, len(p.Items))
		for ii, it := range p.Items {
			var rawItem json.RawMessage
			if ii < len(rawItems) {
				rawItem = rawItems[ii]
			}
			if checkLegacy && len(rawItem) > 0 && hasLegacyMessageFields(rawItem) {
				msg, err := Normalize(rawItem)
				items = append(items, normalizedItem{msg: msg, err: err})
				continue
			}
			if msg, ok := NormalizeDeliveryItem(it); ok {
				items = append(items, normalizedItem{msg: msg})
				continue
			}
			if len(rawItem) == 0 {
				return nil, false
			}
			msg, err := Normalize(rawItem)
			items = append(items, normalizedItem{msg: msg, err: err})
		}
		out = append(out, decodedWaitPage{sessionID: p.SessionID, items: items})
	}
	return out, true
}

func decodeWaitPagesRaw(rawList []json.RawMessage) []decodedWaitPage {
	out := make([]decodedWaitPage, 0, len(rawList))
	for _, elem := range rawList {
		po, _ := rawObjectMap(elem)
		sid, _ := jsonInt(po["session_id"])
		var rawItems []json.RawMessage
		if !isJSONNullOrEmpty(po["items"]) {
			_ = json.Unmarshal(po["items"], &rawItems)
		}
		items := make([]normalizedItem, len(rawItems))
		for i, rawIt := range rawItems {
			msg, err := Normalize(rawIt)
			items[i] = normalizedItem{msg: msg, err: err}
		}
		out = append(out, decodedWaitPage{sessionID: sid, items: items})
	}
	return out
}

func decodeConnectorWait(raw []byte) ([]decodedWaitRejection, []decodedWaitPage) {
	if len(raw) == 0 {
		return nil, nil
	}
	var env rawWaitEnvelope
	_ = json.Unmarshal(raw, &env)
	var resp apiv3.ConnectorWaitResponse
	if json.Unmarshal(raw, &resp) == nil {
		rej, okRej := decodeWaitRejectionsTyped(resp.Rejected)
		if !okRej {
			rej = decodeWaitRejectionsRaw(env.Rejected)
		}
		rawPages := make([]rawWaitSessionPage, len(env.Sessions))
		for i, rp := range env.Sessions {
			_ = json.Unmarshal(rp, &rawPages[i])
		}
		pages, okPages := decodeWaitPagesTyped(resp.Sessions, raw, rawPages)
		if !okPages {
			pages = decodeWaitPagesRaw(env.Sessions)
		}
		return rej, pages
	}
	return decodeWaitRejectionsRaw(env.Rejected), decodeWaitPagesRaw(env.Sessions)
}

func (l *Deliverer) applyWaitRejection(rej decodedWaitRejection) {
	l.mu.Lock()
	s := l.servedList[rej.sessionID]
	l.mu.Unlock()
	if s == nil {
		return
	}
	if rej.code == string(apiv3.WaitRejectedInvalidCursor) {
		s.After = ""
		return
	}
	// Closed, from another machine, unknown, or claimed by its relay: the
	// connector lets it go, without detaching it.
	l.shut(s, fmt.Sprintf("refused by Odea: %s (%s)", rej.code, rej.cause), false)
}

// PollWait: the long poll of the stream, cut short to the next retry of a
// session left out of it (a refused deposit, a page awaiting its
// acknowledgement) — that session's retry, and the messages that came for it
// meanwhile, would otherwise wait for the end of a poll that does not ask for
// it (agora#23). Whole seconds, at least 1, at most WaitS.
func PollWait(now float64, later []float64) int {
	wait := WaitS
	for _, t := range later {
		if w := int(math.Ceil(t - now)); w < wait {
			wait = max(w, 1)
		}
	}
	return wait
}

func (l *Deliverer) inOutage(kind, detail string) {
	now := l.Clock()
	if l.outage == nil {
		l.outage = &outage{kind, now}
		l.journal(fmt.Sprintf("stream: error (%s): %s", kind, detail))
	}
	duration := now - l.outage.start
	if duration >= l.QuietOutageS {
		l.mu.Lock()
		var servedList []*Served
		for _, s := range l.list() {
			if !s.closed && !s.outageNotice {
				servedList = append(servedList, s)
			}
		}
		l.mu.Unlock()
		if len([]rune(detail)) > 300 {
			detail = string([]rune(detail)[:300])
		}
		for _, s := range servedList {
			s.outageNotice = true
			l.say(s, AnnounceOutage(kind, detail, duration))
		}
	}
	l.Stop.Wait(time.Duration(l.backoff * float64(time.Second)))
	l.backoff = min(l.backoff*2, MaxBackoffS)
}

func (l *Deliverer) endOfOutage() {
	l.backoff = 1
	if l.outage == nil {
		return
	}
	p := *l.outage
	duration := int64(l.Clock() - p.start)
	l.outage = nil
	l.mu.Lock()
	var saidList []*Served
	for _, s := range l.list() {
		if !s.closed && s.outageNotice {
			saidList = append(saidList, s)
		}
	}
	l.mu.Unlock()
	for _, s := range saidList {
		s.outageNotice = false
		l.say(s, fmt.Sprintf("restored (%s) after %d s.", p.kind, duration))
	}
	end := ""
	if len(saidList) == 0 {
		end = " (brief outage: sessions were not notified)"
	}
	l.journal(fmt.Sprintf("stream: restored (%s) after %d s%s", p.kind, duration, end))
}

// StreamLoop follows `boucle_flux`.
func (l *Deliverer) StreamLoop() {
	for !l.Stop.Is() {
		func() {
			defer func() {
				if r := recover(); r != nil { // the stream never dies silently
					l.journal(fmt.Sprintf("stream: error %T; retrying", r))
					l.Stop.Wait(time.Second)
				}
			}()
			if l.Suspended() {
				// nothing leaves while delivery is suspended (neither
				// drop-off, nor resumption); lifting it sets the wake-up,
				// pushed back from here.
				l.Wakeup.Clear()
				l.Wakeup.Wait(time.Second)
				return
			}
			l.mu.Lock()
			toResume := len(l.toResume) > 0 && l.Clock()-l.resumedAt >= RetakeS
			l.mu.Unlock()
			if toResume {
				l.ResumePending()
			}
			if !l.OneTurn() {
				l.mu.Lock()
				waiting := maxStreamWait
				first := true
				for _, s := range l.list() {
					if s.closed {
						continue
					}
					next := s.nextTry
					if l.held(s.Tool) {
						next = l.Clock() + EntriesS
					}
					if first || next < waiting {
						waiting, first = next, false
					}
				}
				if !first {
					waiting = max(0.2, waiting-l.Clock())
				}
				if len(l.toResume) > 0 {
					waiting = min(waiting, RetakeS)
				}
				l.mu.Unlock()
				l.Wakeup.Wait(time.Duration(min(waiting, maxStreamWait) * float64(time.Second)))
			}
		}()
	}
}
