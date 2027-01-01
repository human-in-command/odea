package delivery

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const TurnWaitS = 120.0

type pendingLineRequest struct {
	MessageIDs []int64 `json:"message_ids"`
	Since      string  `json:"since"`
}

type deposited struct {
	thread  string
	le      float64
	message bool
}

type turnWait struct {
	turn        string
	turnThreads map[string]bool
	announced   map[string]int64
	remaining   map[int64]int
}

func (s *Served) noteDeposited(id string, d deposited) {
	if s.depositedList == nil {
		s.depositedList = map[string]deposited{}
	}
	s.depositedList[id] = d
}

func ToAnnounce(depositedList map[string]deposited, announced map[string]int64, turnThreads map[string]bool,
	now, threshold float64) map[string][]int64 {
	out := map[string][]int64{}
	for id, d := range depositedList {
		if !d.message || d.thread == "" || turnThreads[d.thread] || now-d.le < threshold {
			continue
		}
		if _, already := announced[id]; already {
			continue
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			continue
		}
		out[d.thread] = append(out[d.thread], n)
	}
	for _, ids := range out {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	return out
}

func (l *Deliverer) AnnounceWaits() {
	type batch struct {
		s        *Served
		turn     time.Time
		byThread map[string][]int64
	}
	l.mu.Lock()
	var servedList []*Served
	for _, s := range l.list() {
		if _, ack, _ := contract.Properties(l.Tools[s.Tool]); !s.closed && ack && len(s.depositedList) > 0 {
			servedList = append(servedList, s)
		}
	}
	l.mu.Unlock()
	now := l.Clock()
	var batches []batch
	for _, s := range servedList {
		t, ok := s.Delivery.(contract.CurrentTurn)
		if !ok {
			continue
		}
		turn, since, alive := t.CurrentTurn()
		if !alive {
			continue
		}
		l.mu.Lock()
		if s.waiting == nil {
			s.waiting = &turnWait{announced: map[string]int64{}, remaining: map[int64]int{}}
		}
		a := s.waiting
		if a.turn != turn {
			a.turn, a.turnThreads = turn, map[string]bool{}
		}
		byThread := ToAnnounce(s.depositedList, a.announced, a.turnThreads, now, TurnWaitS)
		// Announced before the call: a refusal (an older Odea, closed
		// thread) is not retried at each reading.
		for thread := range byThread {
			a.turnThreads[thread] = true
		}
		l.mu.Unlock()
		if len(byThread) > 0 {
			batches = append(batches, batch{s, since, byThread})
		}
	}
	for _, x := range batches {
		for thread, ids := range x.byThread {
			l.announce(x.s, thread, ids, x.turn)
		}
	}
}

func decodePendingLineID(raw []byte) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var resp apiv3.PendingLineResponse
	if json.Unmarshal(raw, &resp) == nil && resp.LineID > 0 {
		return resp.LineID, true
	}
	var probe struct {
		LineID json.RawMessage `json:"line_id"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return 0, false
	}
	return jsonInt(probe.LineID)
}

func (l *Deliverer) announce(s *Served, thread string, ids []int64, since time.Time) {
	raw, err := l.send("POST", fmt.Sprintf("/api/v3/connector/sessions/%d/pending", s.SessionID),
		pendingLineRequest{MessageIDs: ids, Since: since.UTC().Format(time.RFC3339)}, 15*time.Second, 0)
	if err != nil {
		l.journal(fmt.Sprintf("⏳ line for session %d (thread %s) refused: %s", s.SessionID, thread, err))
		return
	}
	line, ok := decodePendingLineID(raw)
	if !ok || line == 0 {
		return
	}
	l.mu.Lock()
	n := 0
	for _, id := range ids {
		k := strconv.FormatInt(id, 10)
		if _, waits := s.depositedList[k]; waits {
			s.waiting.announced[k] = line
			n++
		}
	}
	if n > 0 {
		s.waiting.remaining[line] = n
	}
	l.mu.Unlock()
	l.journal(fmt.Sprintf("⏳ line %d: session %d busy with a turn, %d message(s) in thread %s held",
		line, s.SessionID, len(ids), thread))
	if n == 0 {
		l.redeliver(s, []int64{line})
	}
}

func (s *Served) enters(id string) int64 {
	delete(s.depositedList, id)
	if s.waiting == nil {
		return 0
	}
	line, ok := s.waiting.announced[id]
	if !ok {
		return 0
	}
	delete(s.waiting.announced, id)
	s.waiting.remaining[line]--
	if s.waiting.remaining[line] > 0 {
		return 0
	}
	delete(s.waiting.remaining, line)
	return line
}

func (l *Deliverer) redeliver(s *Served, lines []int64) {
	for _, line := range lines {
		_, err := l.Call("POST", fmt.Sprintf("/api/v3/connector/sessions/%d/pending/%d/delivered", s.SessionID, line),
			struct{}{}, 15*time.Second, 0)
		if err != nil {
			l.journal(fmt.Sprintf("✅ on ⏳ line %d (session %d) refused: %s", line, s.SessionID, err))
			continue
		}
		l.journal(fmt.Sprintf("⏳ line %d: messages delivered to session %d", line, s.SessionID))
	}
}
