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
)

// Unsubscription: what `off` needs.
type Unsubscription struct {
	Call       Call
	Deliverer  *Deliverer // nil: delivery turned off
	Welcome    *Welcome
	Sessions   func() ([]local.SessionEntry, error)
	Identifier func(pid int, aPID bool, indices map[string]string, explicit string) (*local.Identification, error)
	Journal    func(string)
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

func offRefusal(line string) offReply {
	return offReply{code: 1, output: line, simple: true}
}

func (d *Unsubscription) resolveTargetByID(rawSID json.RawMessage, key string) (int64, string, *offReply) {
	n, ok := jsonInt(rawSID)
	if !ok {
		r := offReply{code: 2, output: "usage: --session-id <n> (an Odea session number)", simple: true}
		return 0, "", &r
	}
	sessions, err := d.Sessions()
	if err != nil {
		r := offRefusal("refusal agora_unreachable: " + err.Error() + " → retry in a minute")
		return 0, "", &r
	}
	var sid int64
	for _, s := range sessions {
		if s.SessionID == n {
			sid = n
			if s.HasKey {
				key = s.SessionKey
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
	sessions, err := d.Sessions()
	if err != nil {
		r := offRefusal("refusal agora_unreachable: " + err.Error() + " → retry in a minute")
		return 0, &r
	}
	var sid int64
	for _, s := range sessions {
		if s.HasKey && s.SessionKey == key && s.SessionID > sid {
			sid = s.SessionID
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
	sessions, _ := d.Sessions()
	for _, s := range sessions {
		if s.SessionID == id.SessionID {
			key = s.SessionKey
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

type offSimpleReply struct {
	Code   int    `json:"code"`
	Output string `json:"output"`
}

type offFullReply struct {
	Code               int    `json:"code"`
	Output             string `json:"output"`
	Delivery           string `json:"delivery"`
	Detachment         string `json:"detachment"`
	SessionKey         string `json:"session_key"`
	RepositoryQuestion string `json:"repository_question,omitempty"`
}

// Off: the `off` signal, `{session_id?, session_key?, hints?}`. Returns
// `{code, output, delivery, detachment, session_key}` as raw JSON bytes.
func (d *Unsubscription) Off(raw json.RawMessage, pid int, aPID bool) ([]byte, error) {
	r := d.offTyped(raw, pid, aPID)
	if r.simple {
		return encodeJSON(offSimpleReply{Code: r.code, Output: r.output})
	}
	return encodeJSON(offFullReply{
		Code:               r.code,
		Output:             r.output,
		Delivery:           r.delivery,
		Detachment:         r.detachment,
		SessionKey:         r.sessionKey,
		RepositoryQuestion: r.repositoryQuestion,
	})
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
