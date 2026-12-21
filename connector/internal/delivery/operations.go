// The operations of the welcome: start, declare, deliver.
package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

type decodedDeclareSession struct {
	sid    int64
	hasSID bool
	code   string
	role   string
	name   string
	wake   any
	ident  *pyjson.Object
}

func decodeDeclareSession(raw []byte, rep any) decodedDeclareSession {
	ro := pyjson.Obj(rep)
	if len(raw) > 0 {
		var resp apiv3.DeclareSessionResponse
		if json.Unmarshal(raw, &resp) == nil && resp.SessionID > 0 {
			var wake any
			if resp.WakeMode != "" {
				wake = string(resp.WakeMode)
			} else {
				var probe struct {
					WakeMode *string `json:"wake_mode"`
				}
				if json.Unmarshal(raw, &probe) == nil && probe.WakeMode != nil {
					wake = *probe.WakeMode
				}
			}
			ident := pyjson.Obj(ro.Get("identity"))
			if ident == nil {
				ident = pyjson.O(
					"handle", resp.Identity.Handle,
					"name", resp.Identity.Name,
					"machine", resp.Identity.Machine,
					"agent_type", resp.Identity.AgentType,
					"repo", resp.Identity.Repo,
				)
			}
			return decodedDeclareSession{
				sid:    resp.SessionID,
				hasSID: true,
				code:   resp.Code,
				role:   resp.Role,
				name:   resp.Identity.Name,
				wake:   wake,
				ident:  ident,
			}
		}
	}
	if ro == nil {
		ro = pyjson.New()
	}
	sid, ok := pyjson.Int(ro.Get("session_id"))
	_, isBool := ro.Get("session_id").(bool)
	ident := pyjson.Obj(pyjson.Or(ro.Get("identity"), pyjson.New()))
	return decodedDeclareSession{
		sid:    sid,
		hasSID: ok && !isBool,
		code:   pyjson.Str(pyjson.Or(ro.Get("code"), "")),
		role:   pyjson.Str(pyjson.Or(ro.Get("role"), "")),
		name:   pyjson.Str(pyjson.Or(ident.Get("name"), "")),
		wake:   ro.Get("wake_mode"),
		ident:  ident,
	}
}

// receive follows `_recevoir`: (signal valid and coming from the session,
// nil) or (nil, refusal response).
func (a *Welcome) receive(raw any, peerPID int, aPID bool) (*contract.Signal, *pyjson.Object) {
	sig, err := a.ReadWelcome(raw)
	if err == nil {
		pid := sig.PID
		pair := peerPID
		if !aPID {
			pair = 0
		}
		err = local.VerifyAncestry(sig.Tool, pid, true, pair, a.Machine)
		if err == nil {
			// The passed PID must be plausible for the tool, if it can say
			// so (contract.ChecksProcess — ZCode: its CLI).
			if vp, ok := a.tool(sig.Tool).(contract.ChecksProcess); ok {
				if argv, e := a.Machine.CommandLine(pid); e == nil && !vp.IsProcess(argv) {
					err = refusal("outside_session", fmt.Sprintf("process %d is not a process %s",
						pid, a.tool(sig.Tool).Label()))
				}
			}
		}
	}
	var rl *DeliveryRefusal
	if errors.As(err, &rl) {
		a.journal(fmt.Sprintf("shim refused: %s (%s)", rl.Code, rl.Why))
		return nil, pyjson.O("code", 1, "output", "Odea — refusal "+rl.Code+": "+rl.Why+".", "refusal", rl.Code)
	}
	if err != nil {
		return nil, pyjson.O("code", 1, "output", fmt.Sprintf("Odea — refusal connector_error: %T.", err), "refusal", "connector_error")
	}
	if cs, ok := a.tool(sig.Tool).(contract.SignalFix); ok {
		sig = cs.FixSignal(sig)
	}
	if a.toolState(sig.Tool) == "excluded" {
		return nil, pyjson.O("code", 0, "refusal", "excluded_tool", "output",
			"Odea — "+sig.Tool+" is excluded by the owner on this machine (Machines view "+
				"of Odea): session not declared, no wake-up.")
	}
	return &sig, nil
}

// Start follows `Welcome.demarrer`: declares (or attaches) the session,
// reads the welcome sheet, hands it over to the deliverer. Returns `{code,
// output, env, session_id, served}`: `output` is the text the hook shim
// prints, `env` the variables it sets for Bash commands. `output` is bounded
// to the tool's cap (BoundWelcome, served.go), then pushed to Odea without
// the hook shim waiting for it — custom welcome (ZCode) included.
func (a *Welcome) Start(raw any, peerPID int, aPID bool) *pyjson.Object {
	sig, rep := a.receive(raw, peerPID, aPID)
	if sig == nil {
		return rep
	}
	if ap, ok := a.tool(sig.Tool).(contract.CustomWelcome); ok {
		r := ap.StartWelcome(a, *sig, peerPID, aPID, sig.LiveWatch)
		o := pyjson.O("code", r.Code, "output", r.Output, "served", r.Served)
		if r.WithSessionID {
			o.Set("session_id", r.SessionID)
			a.pushServed(sig.Tool, sig.Source, r.SessionID, r.Output, r.Short)
			if a.OnDeclaration != nil {
				a.OnDeclaration()
			}
		}
		return o
	}
	repo := machine.EffectiveRepository(sig.Cwd, sig.Repository, a.projectRoot)
	rawDecl, r, err := a.declareRaw(*sig, repo)
	if err != nil {
		var inj *api.Unreachable
		var rf *api.Refusal
		switch {
		case errors.As(err, &inj):
			a.mu.Lock()
			var rest []*waiting
			for _, x := range a.pending {
				if x.sig.Key != sig.Key {
					rest = append(rest, x)
				}
			}
			a.pending = append(rest, &waiting{*sig, repo, a.Clock()})
			a.mu.Unlock()
			a.journal(fmt.Sprintf("session %s…: Odea unreachable, declaration pending", contract.Prefix(sig.Key, 8)))
			return pyjson.O("code", 0, "served", false, "output",
				"Odea — unreachable ("+inj.Error()+"): session not yet declared; the connector will "+
					"declare and deliver it once Odea is back. The welcome sheet will arrive at the next "+
					"conversation start.")
		case errors.As(err, &rf):
			return pyjson.O("code", 0, "served", false, "refusal", rf.ErrorName, "output",
				"Odea — declaration refused ("+RefusalText(rf)+"). The session continues without Odea.")
		}
		return pyjson.O("code", 0, "served", false, "output", fmt.Sprintf("Odea — connector error (%T).", err))
	}
	dec := decodeDeclareSession(rawDecl, r)
	if !dec.hasSID {
		return pyjson.O("code", 0, "served", false, "output", "Odea — unexpected response from Odea on declaration.")
	}
	sid, code, role := dec.sid, dec.code, dec.role
	text, err := a.readSheet(sid, sig.Source != "startup")
	sheet := sheetText(sid, text, err)
	// a single identity line, that of the welcome sheet (the server puts the
	// session number and the tool there); the connector's one only precedes
	// what is not a sheet (refused, unreachable).
	identity := a.IdentityLine(dec.ident, sid, code, role)
	var before []string
	if err != nil || text == "" {
		before = []string{identity}
	}
	served, wakeup := a.Deliver(*sig, sid, dec.name, repo, dec.wake, peerPID, aPID, false)
	// bounded to the tool's cap (short welcome sheet, then a line), then
	// pushed to Odea without waiting. The "Réveil" line, and that of
	// permissions if the mode is known.
	output, short := a.BoundWelcome(sig.Tool, sig.Source, sid, identity, before, sheet, wakeup)
	a.pushServed(sig.Tool, sig.Source, sid, output, short)
	env := pyjson.O("ODEA_SESSION_ID", fmt.Sprint(sid))
	if code != "" {
		env.Set("ODEA_SESSION_CODE", code)
	}
	return pyjson.O("code", 0, "output", output, "env", env, "session_id", sid, "served", served)
}

// Declare: `POST /api/v3/sessions` with the machine's token.
func (a *Welcome) Declare(sig contract.Signal, repo string) (any, error) {
	_, r, err := a.declareRaw(sig, repo)
	return r, err
}

func (a *Welcome) declareRaw(sig contract.Signal, repo string) ([]byte, any, error) {
	if repo == "" {
		return nil, nil, api.NewRefusal(409, map[string]any{"error": "outside_project",
			"why":        "this folder is not inside a project approved on this machine",
			"what_to_do": "approve the folder in the Machines view (odea install --review), then start the session again"})
	}
	var sy contract.System
	func() {
		defer func() {
			if r := recover(); r != nil {
				a.journal(fmt.Sprintf("Machine.System(): recovered panic (%v)", r))
			}
		}()
		sy = a.Machine.System()
	}()
	repoRoot := sig.RepoRoot
	if sig.Cwd != "" {
		if repoRoot == "" && a.Root != nil {
			repoRoot = a.Root(sig.Cwd)
		}
		if repoRoot != "" {
			sig.RepoRoot = repoRoot
			if sig.Remote == "" && a.Remote != nil {
				sig.Remote = a.Remote(repoRoot)
			}
		}
	}
	raw, r, err := a.callRaw("POST", "/api/v3/sessions", DeclarationBody(sig, repo, sy, a.tool(sig.Tool)), 10*time.Second, 0)
	if err == nil {
		if r == nil {
			r = pyjson.New()
		}
		if repoRoot != "" {
			dec := decodeDeclareSession(raw, r)
			if dec.hasSID && dec.sid > 0 {
				a.recordBaseline(dec.sid, sig.Key, repoRoot)
			}
		}
		if a.OnDeclaration != nil {
			a.OnDeclaration()
		}
	}
	return raw, r, err
}

// Deliver follows `Welcome.livrer`: hands the session over to the deliverer;
// (served, wake-up lines — "Réveil : …", then the permissions if the mode is
// known, WakeupLines).
func (a *Welcome) Deliver(sig contract.Signal, sid int64, name, repo string, wake any, peerPID int, aPID, resumed bool) (bool, []string) {
	no := func(reason string) (bool, []string) { return false, a.WakeupLines(sig, sid, false, reason) }
	if a.Deliverer == nil {
		return no(CutDeliveryReason)
	}
	if wake != nil && !pyjson.Equal(wake, "push") {
		return no("Odea set wake mode \"" + pyjson.Str(wake) + "\"")
	}
	if sig.Socket == "" {
		return no("no messaging socket in the session environment " +
			"(CLAUDE_CODE_MESSAGING_SOCKET)")
	}
	signal := contract.Signal{Tool: sig.Tool, SessionID: sid, WithSessionID: true, Key: sig.Key,
		PID: sig.PID, WithPID: sig.WithPID, Socket: sig.Socket, Token: sig.Token, Mode: ModeClass(sig.Mode),
		Name: name, Repository: repo, Cwd: sig.Cwd, Access: "commande"}
	s, err := ReadSignal(signal)
	if err == nil {
		_, err = a.Deliverer.serve(s, peerPID, aPID, resumed)
	}
	if err != nil {
		code, why := "erreur_connecteur", fmt.Sprintf("%T", err)
		var rl *DeliveryRefusal
		if errors.As(err, &rl) {
			code, why = rl.Code, rl.Why
		}
		a.journal(fmt.Sprintf("session %d not delivered: %s (%s)", sid, code, why))
		return no(why + " (" + code + ")")
	}
	return true, a.WakeupLines(sig, sid, true, "")
}

// DeclareLaunched: a session the connector spawned itself and which no hook
// declares (`cursor-agent -p`) — declared here (POST /api/v3/sessions), its
// welcome sheet read, then handed over to the deliverer. Without ancestry
// check: the signal does not come from a hook shim, but from the adapter,
// within the connector's process (contract.DeclaredByConnector).
func (a *Welcome) DeclareLaunched(sig contract.Signal) (contract.Declared, error) {
	var d contract.Declared
	repo := machine.EffectiveRepository(sig.Cwd, sig.Repository, a.projectRoot)
	rawDecl, r, err := a.declareRaw(sig, repo)
	if err != nil {
		return d, err
	}
	dec := decodeDeclareSession(rawDecl, r)
	if !dec.hasSID || dec.sid <= 0 {
		return d, fmt.Errorf("unexpected response from Odea on declaration")
	}
	sid, code, role := dec.sid, dec.code, dec.role
	d.SessionID, d.Code = sid, code
	sheet, err := a.readSheet(sid, false)
	// the connector's identity line only without a welcome sheet — the
	// server's one opens the sheet.
	identity := a.IdentityLine(dec.ident, sid, code, role)
	var before []string
	if err != nil || sheet == "" {
		before = []string{identity}
	}
	if err != nil {
		sheet = fmt.Sprintf("Odea — session %d declared, but welcome sheet unreachable (%s).", sid, err)
	}
	// The session is served BEFORE composing its welcome, which ends with
	// the "Réveil" and permissions lines (WakeupLines), like that of a
	// session that starts on its own (Start). Before, a spawned
	// cursor-agent did not receive them: they only went to the log
	// (d.Wakeup), and the agent did not know whether it would be woken
	// (found in an onboarding trial).
	served, reason := a.serveLaunched(sig, sid, dec.name, repo)
	wakeup := a.WakeupLines(sig, sid, served, reason)
	d.Served, d.Wakeup = served, wakeup[0]
	// bounded to the tool's cap if it has one (cursor-agent: not here), and
	// pushed to Odea without waiting.
	var short bool
	d.Welcome, short = a.BoundWelcome(sig.Tool, "startup", sid, identity, before, sheet, wakeup)
	a.pushServed(sig.Tool, "startup", sid, d.Welcome, short)
	return d, nil
}

// serveLaunched: hands over to the deliverer the session the connector has
// just spawned (DeclareLaunched); (served, reason for not being).
func (a *Welcome) serveLaunched(sig contract.Signal, sid int64, name, repo string) (bool, string) {
	if a.Deliverer == nil {
		return false, CutDeliveryReason
	}
	s, err := ReadSignal(contract.Signal{Tool: sig.Tool, SessionID: sid, WithSessionID: true, Key: sig.Key,
		Name: name, Repository: repo, Cwd: sig.Cwd, Access: "commande"})
	if err == nil {
		// resumption: no ancestry to check (no hook shim on the other end).
		_, err = a.Deliverer.serve(s, 0, false, true)
	}
	if err != nil {
		a.journal(fmt.Sprintf("session %d not delivered: %v", sid, err))
		return false, err.Error()
	}
	return true, ""
}
