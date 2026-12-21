package delivery

// `odea off` on the service side (formerly `agora-off`): the session is no
// longer delivered to (without dropping anything in it), then it is detached
// at Odea. The unsubscription mark (one per session key, which the hook
// shim reads at startup) is set by the command itself, which needs nobody to
// write it; `odea on` erases it, without the service.

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

// Unsubscription: what `off` needs. Sessions preserves the []*pyjson.Object
// signature wired by cmd/odea/connector_service.go.
type Unsubscription struct {
	Call       Call
	Deliverer  *Deliverer // nil: delivery turned off
	Welcome    *Welcome
	Sessions   func() ([]*pyjson.Object, error)
	Identifier func(pid int, aPID bool, indices map[string]string, explicit string) (*local.Identification, error)
	Journal    func(string)
}

type offSessionEntry struct {
	SessionID  json.RawMessage `json:"session_id"`
	SessionKey json.RawMessage `json:"session_key"`
}

type offReply struct {
	code               int
	output             string
	simple             bool
	delivery           string
	detachment         string
	sessionKey         string
	repositoryQuestion string
}

func (d *Unsubscription) journal(m string) {
	if d.Journal != nil {
		d.Journal(m)
	}
}

func (d *Unsubscription) readSessions() ([]offSessionEntry, error) {
	rawList, err := d.Sessions()
	if err != nil {
		return nil, err
	}
	b, err := encodeJSON(rawList)
	if err != nil {
		return nil, nil
	}
	var out []offSessionEntry
	_ = json.Unmarshal(b, &out)
	return out, nil
}

func offRefusal(line string) offReply {
	return offReply{code: 1, output: line, simple: true}
}

func (d *Unsubscription) resolveTargetByID(rawSID json.RawMessage, key string) (int64, string, *offReply) {
	n, ok := jsonInt(rawSID)
	if !ok {
		r := offReply{code: 2, output: "usage: --session-id <n> (an Odea session number)", simple: true}
		return 0, "", &r
	}
	sessions, err := d.readSessions()
	if err != nil {
		r := offRefusal("refusal agora_unreachable: " + err.Error() + " → retry in a minute")
		return 0, "", &r
	}
	var sid int64
	for _, s := range sessions {
		if v, ok := jsonInt(s.SessionID); ok && v == n {
			sid = n
			if k, ok := jsonStringStrict(s.SessionKey); ok {
				key = k
			}
		}
	}
	if sid == 0 {
		r := offRefusal(fmt.Sprintf("refusal unknown_session: session %d is not an open session on this machine", n))
		return 0, "", &r
	}
	return sid, key, nil
}

func (d *Unsubscription) resolveTargetByKey(key string) (int64, *offReply) {
	sessions, err := d.readSessions()
	if err != nil {
		r := offRefusal("refusal agora_unreachable: " + err.Error() + " → retry in a minute")
		return 0, &r
	}
	var sid int64
	for _, s := range sessions {
		if k, ok := jsonStringStrict(s.SessionKey); ok && k == key {
			if v, ok := jsonInt(s.SessionID); ok && v > sid {
				sid = v
			}
		}
	}
	return sid, nil
}

func (d *Unsubscription) resolveTargetByAncestry(rawHints json.RawMessage, pid int, aPID bool) (int64, string, *offReply) {
	indices := map[string]string{}
	if im, ok := rawObjectMap(rawHints); ok {
		for k, v := range im {
			if s, ok := jsonStringStrict(v); ok && s != "" {
				indices[k] = s
			}
		}
	}
	id, err := d.Identifier(pid, aPID, indices, "")
	if err != nil {
		var rl *local.LocalRefusal
		if errors.As(err, &rl) {
			r := offRefusal(rl.Line())
			return 0, "", &r
		}
		r := offRefusal("refusal agora_unreachable: " + err.Error() + " → retry in a minute")
		return 0, "", &r
	}
	var key string
	sessions, _ := d.readSessions()
	for _, s := range sessions {
		if v, ok := jsonInt(s.SessionID); ok && v == id.SessionID {
			key, _ = jsonStringStrict(s.SessionKey)
		}
	}
	return id.SessionID, key, nil
}

func (d *Unsubscription) resolveOffTarget(m map[string]json.RawMessage, pid int, aPID bool) (int64, string, *offReply) {
	key, _ := jsonStringStrict(m["session_key"])
	if m["session_id"] != nil && !isJSONNullOrEmpty(m["session_id"]) {
		return d.resolveTargetByID(m["session_id"], key)
	}
	if key != "" {
		sid, errRep := d.resolveTargetByKey(key)
		return sid, key, errRep
	}
	return d.resolveTargetByAncestry(m["hints"], pid, aPID)
}

func (d *Unsubscription) offTyped(raw any, pid int, aPID bool) offReply {
	m, _ := rawObjectMap(raw)
	sid, key, errRep := d.resolveOffTarget(m, pid, aPID)
	if errRep != nil {
		return *errRep
	}
	rep := offReply{sessionKey: key}
	if sid == 0 {
		rep.delivery = "no open session for key " + key + ": nothing to detach."
		return rep
	}
	if d.Deliverer != nil && d.Deliverer.Drop(sid, "unsubscribed (odea off)") {
		rep.delivery = fmt.Sprintf("delivery stopped for session %d (nothing was dropped off).", sid)
	} else {
		rep.delivery = fmt.Sprintf("session %d was not delivered by this machine.", sid)
	}
	if d.Welcome != nil {
		if ask, question := d.Welcome.EndCheckForSession(sid, key); ask && question != "" {
			rep.repositoryQuestion = question
		}
		if key != "" {
			d.Welcome.forget(key)
		}
		d.Welcome.forgetBaseline(sid, key)
	}
	d.detachOffSession(sid, &rep)
	d.journal(fmt.Sprintf("session %d: unsubscribed (odea off)", sid))
	return rep
}

func (d *Unsubscription) detachOffSession(sid int64, rep *offReply) {
	_, err := d.Call("DELETE", fmt.Sprintf("/api/v3/sessions/%d", sid), detachSessionRequest{Reason: "unsubscribed (odea off)"},
		5*time.Second, sid)
	var rf *api.Refusal
	switch {
	case err == nil:
		rep.detachment = fmt.Sprintf("Odea session %d detached: no more wake-ups for it.", sid)
	case errors.As(err, &rf) && rf.Code == 409 && rf.ErrorName == "session_ended":
		rawEnd, _ := encodeJSON(rf.Body["end_reason"])
		end := jsonPyStrOr(rawEnd, "?")
		rep.detachment = fmt.Sprintf("Odea session %d already closed (%s): nothing to do.", sid, end)
	case errors.As(err, &rf):
		rep.code = 1
		rep.detachment = fmt.Sprintf("detachment of session %d refused (%s).", sid, RefusalText(rf))
	default:
		rep.code = 1
		rep.detachment = fmt.Sprintf("Odea unreachable (%s); delivery is stopped, but "+
			"session %d remains declared — run odea off again when Odea is back.", err, sid)
	}
}

// Off: the `off` signal, `{session_id?, session_key?, hints?}`. Returns
// `{code, output, delivery, detachment, session_key}` (preserving the
// *pyjson.Object signature required by operations.Signal in cmd/odea).
func (d *Unsubscription) Off(raw any, pid int, aPID bool) (*pyjson.Object, error) {
	r := d.offTyped(raw, pid, aPID)
	out := pyjson.O("code", r.code, "output", r.output)
	if !r.simple {
		out.Set("delivery", r.delivery)
		out.Set("detachment", r.detachment)
		out.Set("session_key", r.sessionKey)
		if r.repositoryQuestion != "" {
			out.Set("repository_question", r.repositoryQuestion)
		}
	}
	return out, nil
}

// forget: a pending declaration of this key is no longer to be made.
func (a *Welcome) forget(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var rest []*waiting
	for _, x := range a.pending {
		if x.sig.Key != key {
			rest = append(rest, x)
		}
	}
	a.pending = rest
}
