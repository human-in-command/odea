package codex

// The welcome of a Codex session, composed by the adapter
// (contract.CustomWelcome): the generic welcome requires Claude Code's
// messaging socket to deliver; a Codex session is served through the daemon, with
// nothing in its environment. The hook shim has already filtered (ODEA_OFF,
// unsubscribe); the service has checked that the signal's pid (the daemon, or the
// TUI) is indeed in the hook shim's ancestry, and that it is a Codex.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// WelcomeCap: contract.WelcomeCap — the SessionStart hook carries
// additionalContextLimit = 5,000 tokens (hooks.go): beyond it, Codex only gives
// the model a preview. 16,000 characters stay below.
func (*Codex) WelcomeCap() (int, int) { return 16000, 0 }

// readyWait: a daemon just started has this long to be joined before the
// "Réveil" line is written.
const readyWait = 3 * time.Second

// AwaitReady: waits until the daemon is joined, `timeout` at most. A client not
// joined yet is woken first: it may be held in its backoff while the daemon is
// back (the session that asks runs through it).
func (d *Daemon) AwaitReady(timeout time.Duration) bool {
	if ready, _, _ := d.State(); !ready {
		d.Wake()
	}
	end := time.Now().Add(timeout)
	for {
		if ready, _, _ := d.State(); ready {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func refusalText(rf *api.Refusal) string {
	if rf == nil {
		return "refusal"
	}
	return strings.TrimSpace(rf.ErrorName + ": " + strings.TrimSpace(rf.Why()) + " " + strings.TrimSpace(rf.WhatToDo()))
}

// textField reads a text of a loosely typed response: empty when absent.
func textField(o *pyjson.Object, key string) string {
	return pyjson.Str(pyjson.Or(o.Get(key), ""))
}

func decodeDeclareSession(r any) (sid int64, ok bool, code, role, name string, ident *pyjson.Object) {
	ro := pyjson.Obj(r)
	identObj := pyjson.Obj(pyjson.Or(ro.Get("identity"), pyjson.New()))
	if r != nil {
		var resp apiv3.DeclareSessionResponse
		if json.Unmarshal([]byte(pyjson.Dumps(r, -1)), &resp) == nil && resp.SessionID > 0 {
			return resp.SessionID, true, resp.Code, resp.Role, resp.Identity.Name, identObj
		}
	}
	sidVal, sidOK := pyjson.Int(ro.Get("session_id"))
	_, isBool := ro.Get("session_id").(bool)
	return sidVal, sidOK && !isBool && sidVal > 0, textField(ro, "code"), textField(ro, "role"), textField(identObj, "name"), identObj
}

func decodeWelcomeText(r any) string {
	if r != nil {
		var resp apiv3.SessionWelcomeResponse
		if json.Unmarshal([]byte(pyjson.Dumps(r, -1)), &resp) == nil {
			return strings.TrimRight(resp.Text, "\n")
		}
	}
	return strings.TrimRight(textField(pyjson.Obj(r), "text"), "\n")
}

// StartWelcome: contract.CustomWelcome.
func (c *Codex) StartWelcome(a contract.WelcomeContext, sig contract.Signal, peerPID int, aPID bool, _ bool) contract.RenderedWelcome {
	quietTime := func(l string) contract.RenderedWelcome {
		return contract.RenderedWelcome{Output: "Odea — " + l + " The session continues without Odea."}
	}
	repo := machine.EffectiveRepository(sig.Cwd, sig.Repository, a.RootOf)
	r, err := a.Declare(sig, repo)
	if err != nil {
		var rf *api.Refusal
		if errors.As(err, &rf) {
			return quietTime(fmt.Sprintf("declaration refused by %s (%s).", a.AgoraAddress(), refusalText(rf)))
		}
		return quietTime(fmt.Sprintf("unreachable (%s: %s).", a.AgoraAddress(), err))
	}
	sid, ok, code, role, name, ident := decodeDeclareSession(r)
	if !ok {
		return quietTime(fmt.Sprintf("unexpected response from %s on declaration.", a.AgoraAddress()))
	}
	identStr := func(k string) string { v, _ := ident.Get(k).(string); return v }
	identity := a.IdentityLine(contract.WelcomeIdentity{
		Machine: identStr("machine"), Repo: identStr("repo"), AgentType: identStr("agent_type"), Handle: identStr("handle"), Name: name,
	}, sid, code, role)

	var sheet string
	received := false
	if r, err := a.Do("GET", a.WelcomeSheetPath(sid, sig.Source), nil, 10*time.Second, sid); err == nil {
		sheet = decodeWelcomeText(r)
		received = sheet != ""
	} else {
		var rf *api.Refusal
		if errors.As(err, &rf) {
			sheet = fmt.Sprintf("welcome sheet refused (%s).", refusalText(rf))
		} else {
			sheet = fmt.Sprintf("welcome sheet unreachable (%v).", err)
		}
	}
	var before []string
	if !received {
		before = []string{identity}
	}

	// Delivery: handed to the deliverer (Codex daemon). The daemon has a few
	// seconds to be joined, so that the "Wake-up" line tells the truth.
	c.Daemon().AwaitReady(readyWait)
	var lines []string
	served := false
	deliverer := a.DelivererOf()
	switch {
	case name == "":
		lines = a.WakeupLines(sig, sid, false, "identity name not returned by Odea")
	case deliverer == nil:
		lines = a.WakeupLines(sig, sid, false, "delivery disabled on this machine")
	default:
		s, err := a.ValidateSignal(contract.Signal{Tool: Tool, SessionID: sid, WithSessionID: true, Key: sig.Key,
			PID: sig.PID, WithPID: sig.WithPID, Name: name, Repository: repo, Cwd: sig.Cwd, Access: "commande"})
		if err == nil {
			_, err = deliverer.ServeSignal(s, peerPID, aPID, false)
		}
		var rl *local.DeliveryRefusal
		switch {
		case err == nil:
			served = true
			lines = a.WakeupLines(sig, sid, true, "")
		case errors.As(err, &rl):
			a.Record(fmt.Sprintf("session %d not delivered: %s (%s)", sid, rl.Code, rl.Why))
			lines = a.WakeupLines(sig, sid, false, "connector refused ("+rl.Code+")")
		default:
			a.Record(fmt.Sprintf("session %d not delivered: %v", sid, err))
			lines = a.WakeupLines(sig, sid, false, "connector refused")
		}
	}
	output, short := a.BoundWelcome(Tool, sig.Source, sid, identity, before, sheet, lines)
	return contract.RenderedWelcome{Output: output, SessionID: sid, WithSessionID: true, Served: served, Short: short}
}
