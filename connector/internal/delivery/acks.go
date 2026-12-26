// The acknowledgements: the inputs already dropped off, and their real
// reading.
package delivery

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type ackRequestItem struct {
	SessionID int64  `json:"session_id"`
	UpTo      string `json:"up_to"`
}

type acksRequest struct {
	Acks []ackRequestItem `json:"acks"`
}

type decodedAckEntry struct {
	sessionID int64
	idLabel   string
	taken     bool
	code      string
	cause     string
}

func deliveryAckCodeOrNone(c *apiv3.DeliveryAckCode) string {
	if c == nil {
		return "None"
	}
	return string(*c)
}

func strPtrOrNone(s *string) string {
	if s == nil {
		return "None"
	}
	return *s
}

func decodeConnectorAcks(raw []byte, rep any) []decodedAckEntry {
	if len(raw) == 0 && rep != nil {
		raw, _ = encodeJSON(rep)
	}
	if len(raw) == 0 {
		return nil
	}
	var resp apiv3.ConnectorAcksResponse
	if json.Unmarshal(raw, &resp) == nil {
		out := make([]decodedAckEntry, 0, len(resp.Acks))
		valid := true
		for _, a := range resp.Acks {
			if a.SessionID <= 0 {
				valid = false
				break
			}
			out = append(out, decodedAckEntry{
				sessionID: a.SessionID,
				idLabel:   strconv.FormatInt(a.SessionID, 10),
				taken:     a.Taken,
				code:      deliveryAckCodeOrNone(a.Code),
				cause:     strPtrOrNone(a.Cause),
			})
		}
		if valid {
			return out
		}
	}
	var probe struct {
		Acks []json.RawMessage `json:"acks"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return nil
	}
	out := make([]decodedAckEntry, 0, len(probe.Acks))
	for _, elem := range probe.Acks {
		xo, _ := rawObjectMap(elem)
		sid, _ := jsonInt(xo["session_id"])
		out = append(out, decodedAckEntry{
			sessionID: sid,
			idLabel:   jsonPyStr(xo["session_id"]),
			taken:     jsonTruthy(xo["taken"]),
			code:      jsonPyStr(xo["code"]),
			cause:     jsonPyStr(xo["cause"]),
		})
	}
	return out
}

// SendAcks follows `envoyer_accuses`: the pending acknowledgements, in
// one batch.
func (l *Deliverer) SendAcks() {
	l.acksM.Lock()
	defer l.acksM.Unlock()
	l.mu.Lock()
	type acc struct {
		sid  int64
		upTo string
		ids  []string
	}
	var batch []acc
	for _, s := range l.list() {
		if s.toAck != "" {
			a := acc{sid: s.SessionID, upTo: s.toAck}
			for id := range s.acking {
				a.ids = append(a.ids, id)
			}
			batch = append(batch, a)
		}
	}
	l.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	body := make([]ackRequestItem, len(batch))
	bySid := map[int64]string{}
	idsOf := map[int64][]string{}
	for i, a := range batch {
		body[i] = ackRequestItem{SessionID: a.sid, UpTo: a.upTo}
		bySid[a.sid] = a.upTo
		idsOf[a.sid] = a.ids
	}
	raw, r, err := l.callRaw("POST", "/api/v3/connector/acks", acksRequest{Acks: body}, 15*time.Second, 0)
	if err != nil {
		l.journal(fmt.Sprintf("acks deferred (%s)", err))
		return
	}
	updated := false
	for _, entry := range decodeConnectorAcks(raw, r) {
		sid := entry.sessionID
		if !entry.taken {
			l.journal(fmt.Sprintf("ack refused for session %s: %s (%s)", entry.idLabel, entry.code, entry.cause))
		}
		taken := entry.taken
		l.mu.Lock()
		if s := l.servedList[sid]; s != nil {
			if s.toAck == bySid[sid] && s.toAck != "" {
				s.toAck = ""
				updated = true
			}
			// answered: a refused one may be served again and must go; a
			// taken one stays aside from the pages of the polls that left
			// before this answer (pendingAck).
			if taken && len(idsOf[sid]) > 0 {
				l.ackSeq++
				if s.acked == nil {
					s.acked = map[string]int64{}
				}
			}
			for _, id := range idsOf[sid] {
				if s.acking[id] {
					delete(s.acking, id)
					updated = true
				}
				if taken {
					s.acked[id] = l.ackSeq
				}
			}
		}
		l.mu.Unlock()
	}
	if updated {
		l.Persist()
	}
}

// CollectEntries follows `releve_entrees`: the messages that ACTUALLY entered
// are acknowledged. True if there are any.
func (l *Deliverer) CollectEntries() bool {
	seenSet := false
	l.mu.Lock()
	var servedList []*Served
	for _, s := range l.list() {
		if _, ack, _ := contract.Properties(l.Tools[s.Tool]); !s.closed && ack {
			servedList = append(servedList, s)
		}
	}
	l.mu.Unlock()
	for _, s := range servedList {
		e, ok := s.Delivery.(contract.Entered)
		if !ok {
			continue
		}
		entered := e.Entered()
		if len(entered) == 0 {
			continue
		}
		l.mu.Lock()
		var handedOver []int64
		for _, id := range entered {
			if c, ok := s.entries[id]; ok {
				delete(s.entries, id)
				if c != "" {
					if next := Further(s.toAck, c); next != "" {
						s.toAck = next
						if s.acking == nil {
							s.acking = map[string]bool{}
						}
						s.acking[id] = true
						seenSet = true
					}
				}
			}
			if line := s.enters(id); line != 0 { // ✅
				handedOver = append(handedOver, line)
			}
		}
		l.mu.Unlock()
		l.redeliver(s, handedOver)
		l.journal(fmt.Sprintf("picked up by session %d: %d message(s)", s.SessionID, len(entered)))
	}
	if seenSet {
		l.Persist()
		l.reportActivity(false)
	}
	return seenSet
}

func (l *Deliverer) NotifyEntered() {
	if l != nil && l.entriesWake != nil {
		l.entriesWake.Set()
	}
}

func (l *Deliverer) waitEntries(d time.Duration) bool {
	stopCh, stopped := l.Stop.channel()
	if stopped {
		return false
	}
	if l.entriesWake == nil {
		return !l.Stop.Wait(d)
	}
	wakeCh, woken := l.entriesWake.channel()
	if woken {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-stopCh:
		return false
	case <-wakeCh:
		return !l.Stop.Is()
	case <-t.C:
		return !l.Stop.Is()
	}
}

func (l *Deliverer) entriesLoop() {
	period := time.Duration(EntriesS * float64(time.Second))
	for l.waitEntries(period) {
		if l.entriesWake != nil {
			l.entriesWake.Clear()
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					l.journal(fmt.Sprintf("entries: error %T", r))
				}
			}()
			if l.CollectEntries() {
				l.SendAcks()
			}
			l.AnnounceWaits()
		}()
	}
}
