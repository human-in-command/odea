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
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// -- the stream ------------------------------------------------------------

// Request follows `demande`: what the stream asks for a session.
func (l *Deliverer) Request(s *Served) *pyjson.Object {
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
	var after any
	if s.After != "" {
		after = s.After
	}
	d := pyjson.O("session_id", s.SessionID, "after", after, "listening", listener, "state", currentState)
	if b, ok := s.Delivery.(contract.BlockableDelivery); ok {
		// said at each call, "" included — the block is thus lifted even
		// after a restart of the connector or an outage.
		d.Set("blocked", boundBlockage(b.Blockage()))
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
	requests := make([]any, len(readyList))
	for i, s := range readyList {
		requests[i] = l.Request(s)
	}
	wait := PollWait(now, later)
	raw, r, err := l.callRaw("POST", "/api/v3/connector/wait", pyjson.O("wait", wait, "sessions", requests),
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
	rejections, pages := decodeConnectorWait(raw, r)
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

func ensurePyjsonObj(raw []byte, rep any) *pyjson.Object {
	if o := pyjson.Obj(rep); o != nil {
		return o
	}
	if len(raw) > 0 {
		if v, err := pyjson.Load(raw); err == nil {
			return pyjson.Obj(v)
		}
	}
	return nil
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

func decodeWaitRejectionsPyjson(ro *pyjson.Object) []decodedWaitRejection {
	list := pyjson.List(ro.Get("rejected"))
	out := make([]decodedWaitRejection, 0, len(list))
	for _, x := range list {
		xo := pyjson.Obj(x)
		sid, _ := pyjson.Int(xo.Get("session_id"))
		out = append(out, decodedWaitRejection{
			sessionID: sid,
			code:      pyjson.Str(xo.Get("code")),
			cause:     pyjson.Str(xo.Get("cause")),
		})
	}
	return out
}

func hasLegacyMessageFields(item *pyjson.Object) bool {
	if item == nil {
		return false
	}
	mo := pyjson.Obj(item.Get("message"))
	if mo == nil {
		return false
	}
	if mo.Has("for") {
		return true
	}
	req := pyjson.Obj(mo.Get("request"))
	return req != nil && req.Has("announcement")
}

func lookupRawWaitItem(needPyPages func() []any, pi, ii int) (*pyjson.Object, bool) {
	rawPages := needPyPages()
	if pi >= len(rawPages) {
		return nil, false
	}
	rawItems := pyjson.List(pyjson.Obj(rawPages[pi]).Get("items"))
	if ii >= len(rawItems) {
		return nil, false
	}
	return pyjson.Obj(rawItems[ii]), true
}

func decodeWaitPagesTyped(pages []apiv3.ConnectorWaitSessionPage, raw []byte, rep any) ([]decodedWaitPage, bool) {
	var pyPages []any
	var pyLoaded bool
	needPyPages := func() []any {
		if !pyLoaded {
			pyLoaded = true
			pyPages = pyjson.List(ensurePyjsonObj(raw, rep).Get("sessions"))
		}
		return pyPages
	}
	checkLegacy := bytes.Contains(raw, []byte(`"for"`)) || bytes.Contains(raw, []byte(`"announcement"`))
	out := make([]decodedWaitPage, 0, len(pages))
	for pi, p := range pages {
		if p.SessionID <= 0 {
			return nil, false
		}
		items := make([]normalizedItem, 0, len(p.Items))
		for ii, it := range p.Items {
			if checkLegacy {
				if rawItem, ok := lookupRawWaitItem(needPyPages, pi, ii); ok && hasLegacyMessageFields(rawItem) {
					msg, err := Normalize(rawItem)
					items = append(items, normalizedItem{msg: msg, err: err})
					continue
				}
			}
			if msg, ok := NormalizeDeliveryItem(it); ok {
				items = append(items, normalizedItem{msg: msg})
				continue
			}
			rawItem, ok := lookupRawWaitItem(needPyPages, pi, ii)
			if !ok {
				return nil, false
			}
			msg, err := Normalize(rawItem)
			items = append(items, normalizedItem{msg: msg, err: err})
		}
		out = append(out, decodedWaitPage{sessionID: p.SessionID, items: items})
	}
	return out, true
}

func decodeWaitPagesPyjson(ro *pyjson.Object) []decodedWaitPage {
	rawPages := pyjson.List(ro.Get("sessions"))
	out := make([]decodedWaitPage, 0, len(rawPages))
	for _, p := range rawPages {
		page := pyjson.Obj(p)
		sid, _ := pyjson.Int(page.Get("session_id"))
		rawItems := pyjson.List(page.Get("items"))
		items := make([]normalizedItem, len(rawItems))
		for i, rawIt := range rawItems {
			msg, err := Normalize(pyjson.Obj(rawIt))
			items[i] = normalizedItem{msg: msg, err: err}
		}
		out = append(out, decodedWaitPage{sessionID: sid, items: items})
	}
	return out
}

func decodeConnectorWait(raw []byte, rep any) ([]decodedWaitRejection, []decodedWaitPage) {
	if len(raw) > 0 {
		var resp apiv3.ConnectorWaitResponse
		if json.Unmarshal(raw, &resp) == nil {
			rej, okRej := decodeWaitRejectionsTyped(resp.Rejected)
			pages, okPages := decodeWaitPagesTyped(resp.Sessions, raw, rep)
			if !okRej {
				rej = decodeWaitRejectionsPyjson(ensurePyjsonObj(raw, rep))
			}
			if !okPages {
				pages = decodeWaitPagesPyjson(ensurePyjsonObj(raw, rep))
			}
			return rej, pages
		}
	}
	ro := ensurePyjsonObj(raw, rep)
	return decodeWaitRejectionsPyjson(ro), decodeWaitPagesPyjson(ro)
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
					if first || s.nextTry < waiting {
						waiting, first = s.nextTry, false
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
