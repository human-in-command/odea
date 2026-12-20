// Sessions (PUT /api/v3/connector/sessions/metrics): the round of sessions, one
// registry opened per served tool for the whole round, and the measurement
// of each session.
package connector

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

type turnContext struct {
	// registries: the contract.OpenableRegistry snapshot of each tool that
	// provides it, opened once for the whole round (key: ShortName()).
	registries map[string]contract.Registry
	keptList   map[string]map[string]bool
}

// openRegistries: the registry of each served tool that holds one (it
// replaces the former type assertion on the Claude Code adapter, the only
// one to hold one so far). Key: Name() (`agent_type`), like
// `ref["agent_type"]` and turnContext.gardees.
func openRegistries(tools []contract.Tool, servedTools []string) map[string]contract.Registry {
	out := map[string]contract.Registry{}
	for _, o := range tools {
		if !contract.Contains(servedTools, o.Name()) {
			continue
		}
		if ro, ok := o.(contract.OpenableRegistry); ok {
			out[o.Name()] = ro.OpenRegistry()
		}
	}
	return out
}

// Item follows `element`: nil for a tool the connector does not serve.
func (c *Connector) Item(ref contract.SessionRef, ctx *turnContext) *Item {
	name := ref.AgentType
	o := c.tool(name)
	if o == nil || !contract.Contains(c.ServedTools(), name) {
		return nil
	}
	var s *contract.LocalSession
	var no *contract.No
	func() {
		defer func() {
			if r := recover(); r != nil {
				s, no = nil, &contract.No{Reason: fmt.Sprintf("unreadable session (%T)", r)}
			}
		}()
		if ro, ok := o.(contract.OpenableRegistry); ok {
			s, no = ro.LocalSessionWithRegistry(ref, ctx.registries[name])
		} else {
			s, no = o.LocalSession(ref)
		}
	}()
	var states map[string]contract.State
	if no != nil {
		states = contract.CapabilitiesOf(o, contract.LevelTool, contract.ScopeSession, *no)
	} else {
		states = contract.CapabilitiesOf(o, contract.LevelTool, contract.ScopeSession, s)
	}
	var sid any
	if ref.SessionID != nil {
		sid = *ref.SessionID
	}
	m := &Metrics{}
	var act *SessionActivity
	if s != nil {
		if ctx.keptList[name] == nil {
			ctx.keptList[name] = map[string]bool{}
		}
		withPID := false
		if cc, ok := o.(contract.CompositeKey); ok {
			withPID = cc.KeyWithPID()
		}
		ctx.keptList[name][contract.KeptKey(s, withPID)] = true
		if err := measure(o, s, states, m); err != nil {
			sidTxt := "None"
			if ref.SessionID != nil {
				sidTxt = pyjson.Str(*ref.SessionID)
			}
			c.Journal(fmt.Sprintf("failed to measure session %s (%s)", sidTxt, err))
		}
		var err error
		if act, err = readActivity(o, s, states, sid); err != nil {
			c.Journal(fmt.Sprintf("unreadable activity for session %s (%s)", pyjson.Str(sid), err))
		}
	}
	p, a, mk := ToOrderedDeclarationWithKinds(states)
	v := ""
	if s != nil {
		v = s.Version
	}
	return &Item{SessionID: sid, Tool: name, Version: v, Present: p, Missing: a, MissingKinds: mk, Metrics: m, Activity: act}
}

func yes(states map[string]contract.State, id string) bool {
	_, ok := states[id].(contract.Yes)
	return ok
}

func measure(o contract.Tool, s *contract.LocalSession, states map[string]contract.State, m *Metrics) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%T", r)
		}
	}()
	if yes(states, CapContext) {
		cx, err := o.(contract.ReadsContext).ReadContext(s)
		if err != nil {
			// the failure leaves with the measurement — the local log keeps
			// its line, and Odea sees why the gauge is missing.
			e, r := contract.FailureState, BoundReason(err.Error())
			m.State, m.Reason = &e, &r
			return err
		}
		if cx != nil {
			u := cx.Used
			m.ContextUsed = &u
			if cx.Max != 0 {
				mx := cx.Max
				m.ContextMax = &mx
			}
			// the date of the value leaves with it.
			if cx.At != "" {
				du := cx.At
				m.MeasuredAt = &du
			}
			// the nature of the value, and the failure said by the adapter
			// (the read failed on its side, without error).
			if cx.Nature != "" {
				n := cx.Nature
				m.Nature = &n
			}
			if cx.State == contract.FailureState {
				e, r := contract.FailureState, BoundReason(cx.Reason)
				m.State, m.Reason = &e, &r
			}
		}
	}
	if yes(states, CapModel) {
		md, err := o.(contract.ReadsModel).ReadModel(s)
		if err != nil {
			return err
		}
		if md != "" {
			m.Model = &md
		}
		// the reasoning level, with the model (a tool that reads it; no
		// extra capability: it only makes sense with it).
		if lr, ok := o.(contract.ReadsReasoning); ok {
			if n := lr.ReadReasoning(s); n != "" {
				m.Reasoning = &n
			}
		}
	}
	if yes(states, CapTurn) {
		t, known, err := o.(contract.ReadsTurnState).ReadTurnState(s)
		if err != nil {
			return err
		}
		if known {
			m.InTurn = &t
		}
	}
	return nil
}

type sentOk struct {
	el   *Item
	when time.Time
}

// Sent: the elements already sent, per session (the state of the sessions
// loop).
type Sent = map[string]sentOk

// ServedSession pairs the shared wire Session with whether session_id was
// decoded as an integer (preserving 0 vs null/non-integer/missing).
type ServedSession struct {
	apiv3.Session
	hasIntID bool
	idKey    string
}

// SessionsRound follows `tour_de_sessions`.
func (c *Connector) SessionsRound(sessions []ServedSession, sentOnes map[string]sentOk) error {
	ctx := &turnContext{keptList: map[string]map[string]bool{}, registries: openRegistries(c.Tools, c.ServedTools())}
	now := time.Now()
	roundSeq := c.currentActivitySeq()
	var batch []*Item
	var activities []*SessionActivity
	opened := map[string]bool{}
	for _, ref := range sessions {
		r := refOf(ref)
		el := c.Item(r, ctx)
		if el == nil {
			continue
		}
		k := ref.idKey
		opened[pyjson.Str(el.SessionID)] = true
		if el.Activity != nil {
			activities = append(activities, el.Activity)
		}
		var since float64
		var before *Item
		if e, ok := sentOnes[k]; ok {
			before, since = e.el, now.Sub(e.when).Seconds()
		} else {
			since = float64(now.UnixNano()) / 1e9 // `time.monotonic() - 0.0`
		}
		if ToRepeat(before, el, since) {
			batch = append(batch, el)
		}
	}
	for _, o := range c.Tools {
		if ob, ok := o.(contract.Forgetter); ok {
			g := ctx.keptList[o.Name()]
			if g == nil {
				g = map[string]bool{}
			}
			ob.Forget(g)
		}
	}
	if err := c.sendMetrics(batch, sentOnes, now); err != nil {
		return err
	}
	return c.sendActivitiesAfter(activities, opened, now, roundSeq)
}

type ackRefusal struct {
	code   string
	reason string
}

func strPtrOrNone(p *string) string {
	if p == nil {
		return "None"
	}
	return *p
}

func ackCodeOrNone(c *apiv3.ConnectorAckCode) string {
	if c == nil {
		return "None"
	}
	return string(*c)
}

func pyjsonAckRefusals(rep any) map[string]ackRefusal {
	refusal := map[string]ackRefusal{}
	for _, x := range pyjson.List(pyjson.Obj(rep).Get("sessions")) {
		xo := pyjson.Obj(x)
		if xo != nil && !pyjson.Truthy(xo.Get("taken")) {
			refusal[pyjson.Str(xo.Get("session_id"))] = ackRefusal{
				code:   pyjson.Str(xo.Get("code")),
				reason: pyjson.Str(xo.Get("reason")),
			}
		}
	}
	return refusal
}

func collectTypedAckRefusals[T any](items []T, fields func(T) (int64, bool, *apiv3.ConnectorAckCode, *string)) (map[string]ackRefusal, bool) {
	refusal := map[string]ackRefusal{}
	for _, item := range items {
		id, taken, code, reason := fields(item)
		if id <= 0 {
			return nil, false
		}
		if !taken {
			refusal[strconv.FormatInt(id, 10)] = ackRefusal{
				code:   ackCodeOrNone(code),
				reason: strPtrOrNone(reason),
			}
		}
	}
	return refusal, true
}

func decodeMetricAckRefusals(raw []byte, rep any) map[string]ackRefusal {
	if len(raw) > 0 {
		var resp apiv3.SessionsMetricsResponse
		if json.Unmarshal(raw, &resp) == nil {
			if refusal, ok := collectTypedAckRefusals(resp.Sessions, func(e apiv3.SessionMetricAckEntry) (int64, bool, *apiv3.ConnectorAckCode, *string) {
				return e.SessionID, e.Taken, e.Code, e.Reason
			}); ok {
				return refusal
			}
		}
	}
	return pyjsonAckRefusals(rep)
}

func decodeActivityAckRefusals(raw []byte, rep any) map[string]ackRefusal {
	if len(raw) > 0 {
		var resp apiv3.ConnectorActivityResponse
		if json.Unmarshal(raw, &resp) == nil {
			if refusal, ok := collectTypedAckRefusals(resp.Sessions, func(e apiv3.ActivityAckEntry) (int64, bool, *apiv3.ConnectorAckCode, *string) {
				return e.SessionID, e.Taken, e.Code, e.Reason
			}); ok {
				return refusal
			}
		}
	}
	return pyjsonAckRefusals(rep)
}

// sendMetrics: the batch of elements worth saying again.
func (c *Connector) sendMetrics(batch []*Item, sentOnes map[string]sentOk, now time.Time) error {
	if len(batch) == 0 {
		return nil
	}
	views := make([]any, len(batch))
	for i, el := range batch {
		views[i] = el.View()
	}
	raw, r, err := c.callRaw("PUT", "/api/v3/connector/sessions/metrics", pyjson.O("sessions", views))
	if err != nil {
		return err
	}
	refusal := decodeMetricAckRefusals(raw, r)
	for _, el := range batch {
		k := pyjson.Str(el.SessionID)
		if x, ok := refusal[k]; ok {
			c.Journal(fmt.Sprintf("session %s refused: %s (%s)", k, x.code, x.reason))
			delete(sentOnes, k)
		} else {
			sentOnes[k] = sentOk{el, now}
		}
	}
	return nil
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func refOf(s ServedSession) contract.SessionRef {
	ref := contract.SessionRef{SessionKey: derefString(s.SessionKey), AgentType: s.AgentType}
	if s.hasIntID {
		id := s.SessionID
		ref.SessionID = &id
	}
	if s.PID != nil {
		p := *s.PID
		ref.PID = &p
	}
	return ref
}

func decodeConnectorSessionEntry(o *pyjson.Object) ServedSession {
	_, hasIntID := pyjson.Int(o.Get("session_id"))
	idKey := pyjson.Str(o.Get("session_id"))
	if raw := []byte(pyjson.Dumps(o, -1)); len(raw) > 0 {
		var s apiv3.Session
		if json.Unmarshal(raw, &s) == nil {
			return ServedSession{Session: s, hasIntID: hasIntID, idKey: idKey}
		}
	}
	var s apiv3.Session
	if n, ok := pyjson.Int(o.Get("session_id")); ok {
		s.SessionID = n
	}
	if key, ok := o.Get("session_key").(string); ok {
		s.SessionKey = &key
	}
	s.AgentType, _ = o.Get("agent_type").(string)
	if n, ok := pyjson.IntValue(o.Get("pid")); ok {
		p := n
		s.PID = &p
	}
	return ServedSession{Session: s, hasIntID: hasIntID, idKey: idKey}
}

func decodeConnectorSessions(raw []byte, rep any) []ServedSession {
	if len(raw) > 0 {
		var resp apiv3.ConnectorSessionsResponse
		if json.Unmarshal(raw, &resp) == nil {
			allHavePositiveID := true
			for _, s := range resp.Sessions {
				if s.SessionID <= 0 {
					allHavePositiveID = false
					break
				}
			}
			if allHavePositiveID {
				out := make([]ServedSession, len(resp.Sessions))
				for i, s := range resp.Sessions {
					out[i] = ServedSession{
						Session:  s,
						hasIntID: true,
						idKey:    strconv.FormatInt(s.SessionID, 10),
					}
				}
				return out
			}
		}
	}
	var out []ServedSession
	for _, x := range pyjson.List(pyjson.Obj(rep).Get("sessions")) {
		if o := pyjson.Obj(x); o != nil && o.Has("session_id") {
			out = append(out, decodeConnectorSessionEntry(o))
		}
	}
	return out
}

// ReadSessions follows `lire_sessions`.
func (c *Connector) ReadSessions() ([]ServedSession, error) {
	raw, r, err := c.callRaw("GET", "/api/v3/connector/sessions", nil)
	if err != nil {
		return nil, err
	}
	return decodeConnectorSessions(raw, r), nil
}
