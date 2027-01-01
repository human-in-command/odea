package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

type Served struct {
	SessionID   int64
	Tool        string
	Key         string
	Signal      contract.Signal // what the hook shim said (token included): never logged
	Session     *contract.LocalSession
	Delivery    contract.Delivery
	After       string
	seenThreads map[string]bool
	toAck       string
	entries     map[string]string
	// acking: the ids whose entry was read (CollectEntries) and whose acknowledgement Odea has not confirmed yet — Odea
	// serves them again until then, and they must not be written a second time.
	acking map[string]bool
	// A poll's page may still carry a message acked after that poll left: it is not written again.
	acked         map[string]int64
	pollSeq       int64
	failingSince  float64
	failingNow    bool
	backoff       float64
	nextTry       float64
	outageNotice  bool
	closed        bool
	depositedList map[string]deposited
	waiting       *turnWait
}

type Deliverer struct {
	Call         Call
	Tools        map[string]contract.Tool
	Machine      contract.Machine
	ToolState    func(string) string
	Journal      func(string)
	File         string
	KeepTokens   bool
	QuietOutageS float64
	Clock        func() float64
	WatchUp      func(tool, key string) bool
	OnActivity   func(rereadList bool)
	OnEnded      func(tool, key string, session int64)
	Use          func(tool string) (release func(), free bool)

	mu          sync.Mutex
	persistMu   sync.Mutex
	acksM       sync.Mutex
	servedList  map[int64]*Served
	order       []int64
	Wakeup      *Event
	entriesWake *Event
	Stop        *Event
	outage      *outage
	backoff     float64
	toResume    []persistedEntry
	resumedAt   float64
	suspended   bool
	ackSeq      int64
}

type outage struct {
	kind  string
	start float64
}

type claimDeliveryRequest struct {
	Deliverer apiv3.Deliverer `json:"deliverer"`
}

type detachSessionRequest struct {
	Reason string `json:"reason"`
}

func NewDeliverer(call Call, tools []contract.Tool, m contract.Machine) *Deliverer {
	l := &Deliverer{Call: call, Tools: map[string]contract.Tool{}, Machine: m,
		QuietOutageS: QuietOutageS, servedList: map[int64]*Served{}, Wakeup: NewEvent(),
		entriesWake: NewEvent(), Stop: NewEvent(), backoff: 1}
	for _, o := range tools {
		l.Tools[o.Name()] = o
	}
	start := time.Now()
	l.Clock = func() float64 { return time.Since(start).Seconds() }
	return l
}

func (l *Deliverer) send(method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	if l.Call == nil {
		return nil, nil
	}
	return l.Call(method, path, body, timeout, session)
}

func (l *Deliverer) journal(m string) {
	if l.Journal != nil {
		l.Journal(m)
	}
}

func (l *Deliverer) use(tool string) (func(), bool) {
	if l.Use == nil {
		return func() {}, true
	}
	return l.Use(tool)
}

func (l *Deliverer) held(tool string) bool {
	release, free := l.use(tool)
	if free {
		release()
	}
	return !free
}

func (l *Deliverer) reportActivity(rereadList bool) {
	if l.OnActivity != nil {
		l.OnActivity(rereadList)
	}
}

func (l *Deliverer) reportEnded(s *Served) {
	if l.OnEnded != nil {
		l.OnEnded(s.Tool, s.Key, s.SessionID)
	}
}

func (l *Deliverer) toolState(name string) string {
	if l.ToolState == nil {
		return ""
	}
	return l.ToolState(name)
}

func (l *Deliverer) put(s *Served) {
	if _, ok := l.servedList[s.SessionID]; !ok {
		l.order = append(l.order, s.SessionID)
	}
	l.servedList[s.SessionID] = s
}

func (l *Deliverer) remove(sid int64) {
	if _, ok := l.servedList[sid]; !ok {
		return
	}
	delete(l.servedList, sid)
	for i, x := range l.order {
		if x == sid {
			l.order = append(l.order[:i:i], l.order[i+1:]...)
			break
		}
	}
}

func (l *Deliverer) list() []*Served {
	out := make([]*Served, 0, len(l.order))
	for _, sid := range l.order {
		out = append(out, l.servedList[sid])
	}
	return out
}

func (l *Deliverer) ServedOf(sid int64) *Served {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.servedList[sid]
	if s == nil || s.closed {
		return nil
	}
	return s
}

func (l *Deliverer) ServedByKey(tool, key string) *Served {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.list() {
		if s.Tool == tool && s.Key == key && !s.closed {
			return s
		}
	}
	return nil
}

func manyPerProcess(o contract.Tool) bool {
	p, ok := o.(contract.MultipleSessionsPerProcess)
	return ok && p.MultipleSessionsPerProcess()
}

func open(delivered contract.Delivers, s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	liv, err := delivered.OpenDelivery(s, sig)
	if err == nil {
		return liv, nil
	}
	// Matched by a sentinel (contract.AlreadyDeliveredRefusal), not by a substring of the refusal message.
	// It belongs to the contract.Refusal family: errors.Is matches it.
	var r *contract.Refusal
	if errors.As(err, &r) {
		if errors.Is(err, contract.AlreadyDeliveredRefusal) {
			return nil, refusal("deja_livree", r.Reason)
		}
		return nil, refusal("livraison_refusee", r.Reason)
	}
	if contract.IsNotSupported(err) {
		return nil, refusal("livraison_non_portee", err.Error())
	}
	return nil, refusal("livraison_refusee", err.Error())
}

func localSession(o contract.Tool, ref contract.SessionRef) (s *contract.LocalSession, no *contract.No, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = refusal("session_introuvable", fmt.Sprintf("unreadable session (%T)", r))
		}
	}()
	s, no = o.LocalSession(ref)
	return s, no, nil
}

func (l *Deliverer) ServeSignal(sig contract.Signal, peerPID int, aPID bool, resumed bool) (string, error) {
	return l.serve(sig, peerPID, aPID, resumed)
}

func (l *Deliverer) serve(sig contract.Signal, peerPID int, aPID bool, resumed bool) (string, error) {
	name := sig.Tool
	tool := l.Tools[name]
	if tool == nil {
		return "", refusal("outil_inconnu", "the connector does not know tool "+name)
	}
	if l.toolState(name) == "excluded" {
		return "", refusal("outil_exclu", name+" is excluded by the owner on this machine (Machines view of Odea): its sessions are not served")
	}
	delivered, ok := tool.(contract.Delivers)
	if !ok {
		return "", refusal("livraison_non_portee", "the connector cannot deliver to "+name)
	}
	pid, withPID := pidOf(sig)
	if !resumed {
		pair := peerPID
		if !aPID {
			pair = 0
		}
		if err := local.VerifyAncestry(name, pid, withPID, pair, l.Machine); err != nil {
			return "", err
		}
	}
	sid := sig.SessionID
	key := sig.Key
	ref := contract.SessionRef{SessionID: &sid, SessionKey: key, AgentType: name}
	if withPID {
		p := pid
		ref.PID = &p
	}
	session, no, err := localSession(tool, ref)
	if err != nil {
		return "", err
	}
	if no != nil {
		return "", refusal("session_introuvable", no.Reason)
	}
	l.mu.Lock()
	var already *Served
	var replacedList []*Served
	for _, s := range l.list() {
		if s.Tool == name && s.Key == key && !s.closed {
			already = s
			break
		}
	}
	if withPID && !manyPerProcess(tool) {
		for _, s := range l.list() {
			if s != already && s.Tool == name && !s.closed {
				if p, ok := pidOf(s.Signal); ok && p == pid {
					replacedList = append(replacedList, s)
				}
			}
		}
	}
	l.mu.Unlock()
	for _, s := range replacedList {
		// Same process, another key: a /clear starts a new conversation, and only one of the two is served.
		l.shut(s, fmt.Sprintf("replaced by session %d (same process %d)", sid, pid), false)
	}
	var liv contract.Delivery
	fresh := false
	if already != nil {
		already.Delivery.Refresh(sig)
		liv = already.Delivery
	} else {
		liv, err = open(delivered, session, sig)
		if err != nil {
			return "", err
		}
		fresh = true
	}
	raw, err := l.send("POST", fmt.Sprintf("/api/v3/connector/sessions/%d/delivery", sid),
		claimDeliveryRequest{Deliverer: apiv3.DelivererConnector}, 5*time.Second, 0)
	if err != nil {
		if !isAgora(err) {
			return "", err
		}
		if fresh {
			_ = liv.Close()
		} else if already != nil {
			l.shut(already, "claim refused", false)
		}
		return "", refusal(agoraCode(err), "Odea did not hand the session over to the connector ("+err.Error()+")")
	}
	liv, err = l.commitServed(already, delivered, session, liv, sig)
	if err != nil {
		return "", err
	}
	l.Persist()
	l.Wakeup.Set()
	l.reportActivity(true)
	what := "served"
	if resumed {
		what = "resumed"
	}
	end := ""
	if !decodeClaimDeliverer(raw) {
		end = " (Odea response without deliverer)"
	}
	l.journal(fmt.Sprintf("session %d (%s) %s by connector%s", sid, name, what, end))
	p := liv.Detail()
	if p == "" {
		p = "by the machine connector"
	}
	return "delivered " + p, nil
}

func decodeClaimDeliverer(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var resp apiv3.ClaimDeliveryResponse
	if json.Unmarshal(raw, &resp) == nil {
		return resp.Deliverer == apiv3.DelivererConnector
	}
	var probe struct {
		Deliverer json.RawMessage `json:"deliverer"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return false
	}
	d, ok := jsonStringStrict(probe.Deliverer)
	return ok && d == string(apiv3.DelivererConnector)
}

func (l *Deliverer) commitServed(already *Served, delivered contract.Delivers, session *contract.LocalSession, liv contract.Delivery, sig contract.Signal) (contract.Delivery, error) {
	sid, name, key := sig.SessionID, sig.Tool, sig.Key
	l.mu.Lock()
	defer l.mu.Unlock()
	if already != nil && already.closed {
		// Closed during the claim (the pulse of the old process said it dead): its lock is released, we take it back.
		n, err := open(delivered, session, sig)
		if err != nil {
			return nil, err
		}
		liv, already = n, nil
	}
	var s *Served
	if already != nil {
		if already.SessionID != sid {
			l.remove(already.SessionID)
			already.SessionID, already.After = sid, ""
			already.toAck = ""
			already.acking = nil
			already.acked = nil
			clear(already.entries)
		}
		already.Signal, already.Session = sig, session
		s = already
	} else {
		s = &Served{SessionID: sid, Tool: name, Key: key, Signal: sig, Session: session, Delivery: liv,
			seenThreads: map[string]bool{}, entries: map[string]string{}, backoff: 1}
	}
	l.restorePendingAcks(s)
	l.put(s)
	if n, ok := liv.(interface{ SetOnEntry(func()) }); ok {
		n.SetOnEntry(l.NotifyEntered)
	}
	return liv, nil
}

// The reason of the detachment, said in the threads the session leaves: one line, 200 characters at most (the server's bound).
func detachReason(why string) string {
	m := []rune(strings.Join(strings.Fields(why), " "))
	if len(m) > 200 {
		m = append(m[:199], '…')
	}
	return string(m)
}

func (l *Deliverer) shut(s *Served, why string, detach bool) {
	l.mu.Lock()
	if s.closed {
		l.mu.Unlock()
		return
	}
	s.closed = true
	if l.servedList[s.SessionID] == s {
		l.remove(s.SessionID)
	}
	l.mu.Unlock()
	if detach {
		l.reportEnded(s)
		_, err := l.Call("DELETE", fmt.Sprintf("/api/v3/sessions/%d", s.SessionID),
			detachSessionRequest{Reason: detachReason(why)}, 5*time.Second, s.SessionID)
		if err == nil {
			l.journal(fmt.Sprintf("session %d detached: %s", s.SessionID, why))
		} else {
			l.journal(fmt.Sprintf("failed to detach session %d (%s)", s.SessionID, err))
		}
	} else {
		l.journal(fmt.Sprintf("session %d plus servie : %s", s.SessionID, why))
	}
	if n, ok := s.Delivery.(interface{ SetOnEntry(func()) }); ok {
		n.SetOnEntry(nil)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				l.journal(fmt.Sprintf("closing delivery %d: %T", s.SessionID, r))
			}
		}()
		if err := s.Delivery.Close(); err != nil {
			l.journal(fmt.Sprintf("closing delivery %d: %T", s.SessionID, err))
		}
	}()
	l.Persist()
}

func (l *Deliverer) Drop(sid int64, why string) bool {
	s := l.ServedOf(sid)
	if s == nil {
		return false
	}
	l.shut(s, why, false)
	return true
}

// Never detaches here: the reported action already detaches the session server-side, and a second detachment raced that report.
// fermer() is idempotent, so a pulse that sees the same end meanwhile does not detach a second time.
func (l *Deliverer) DropByKey(tool, key, why string) bool {
	s := l.ServedByKey(tool, key)
	if s == nil {
		return false
	}
	return l.Drop(s.SessionID, why)
}

func (l *Deliverer) Shutdown() {
	l.Stop.Set()
	l.Wakeup.Set()
	if l.entriesWake != nil {
		l.entriesWake.Set()
	}
	l.CollectEntries()
	l.Persist()
	l.mu.Lock()
	servedList := l.list()
	l.mu.Unlock()
	for _, s := range servedList {
		if n, ok := s.Delivery.(interface{ SetOnEntry(func()) }); ok {
			n.SetOnEntry(nil)
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					l.journal(fmt.Sprintf("Close() of %s: recovered panic (%v)", s.Key, r))
				}
			}()
			_ = s.Delivery.Close()
		}()
	}
}

func (l *Deliverer) OnePulse() {
	l.mu.Lock()
	var servedList []*Served
	for _, s := range l.list() {
		if !s.closed {
			servedList = append(servedList, s)
		}
	}
	l.mu.Unlock()
	for _, s := range servedList {
		if l.toolState(s.Tool) == "excluded" {
			l.resumeLater(s)
			l.shut(s, "tool excluded by owner (Machines view)", false)
			continue
		}
		var alive, endDecided bool
		var why string
		read := func() (ok bool) {
			defer func() {
				if r := recover(); r != nil {
					l.journal(fmt.Sprintf("unreadable pulse for session %d (%T)", s.SessionID, r))
					ok = false
				}
			}()
			alive, why, endDecided = s.Delivery.Pulse()
			return true
		}()
		if read && !alive {
			// A termination an action already decided is not detached here: reporting the action does it server-side.
			// Only a death observed on its own detaches.
			l.shut(s, why, !endDecided)
		}
	}
}

func (l *Deliverer) loop(period float64, name string, f func()) {
	for !l.Stop.Wait(time.Duration(period * float64(time.Second))) {
		func() {
			defer func() {
				if r := recover(); r != nil {
					l.journal(fmt.Sprintf("%s: error %T", name, r))
				}
			}()
			f()
		}()
	}
}

func (l *Deliverer) Start() *Deliverer {
	go l.StreamLoop()
	go l.loop(LifetimeS, "session lifetime", l.OnePulse)
	go l.entriesLoop()
	return l
}
