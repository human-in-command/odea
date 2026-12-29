// The operations of the welcome: start, declare, deliver.
package delivery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

type decodedDeclareSession struct {
	sid           int64
	hasSID        bool
	code          string
	role          string
	name          string
	wake          *string
	ident         contract.WelcomeIdentity
	secretOutcome apiv3.SessionSecretOutcome
}

func decodeDeclareSession(raw []byte) decodedDeclareSession {
	if len(raw) == 0 {
		return decodedDeclareSession{}
	}
	var resp apiv3.DeclareSessionResponse
	if json.Unmarshal(raw, &resp) == nil && resp.SessionID > 0 {
		var wake *string
		if resp.WakeMode != "" {
			w := string(resp.WakeMode)
			wake = &w
		} else {
			var probe struct {
				WakeMode *string `json:"wake_mode"`
			}
			if json.Unmarshal(raw, &probe) == nil && probe.WakeMode != nil {
				wake = probe.WakeMode
			}
		}
		return decodedDeclareSession{
			sid:           resp.SessionID,
			hasSID:        true,
			code:          resp.Code,
			role:          resp.Role,
			name:          resp.Identity.Name,
			wake:          wake,
			secretOutcome: resp.SessionSecretOutcome,
			ident: contract.WelcomeIdentity{
				Machine:   resp.Identity.Machine,
				Repo:      resp.Identity.Repo,
				AgentType: resp.Identity.AgentType,
				Handle:    resp.Identity.Handle,
				Name:      resp.Identity.Name,
			},
		}
	}
	var probe struct {
		SessionID            json.RawMessage `json:"session_id"`
		Code                 json.RawMessage `json:"code"`
		Role                 json.RawMessage `json:"role"`
		WakeMode             json.RawMessage `json:"wake_mode"`
		Identity             json.RawMessage `json:"identity"`
		SessionSecretOutcome json.RawMessage `json:"session_secret_outcome"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return decodedDeclareSession{}
	}
	sid, hasSID := jsonInt(probe.SessionID)
	identMap, _ := rawObjectMap(probe.Identity)
	ident := contract.WelcomeIdentity{
		Machine:   jsonStringOrEmpty(identMap["machine"]),
		Repo:      jsonStringOrEmpty(identMap["repo"]),
		AgentType: jsonStringOrEmpty(identMap["agent_type"]),
		Handle:    jsonStringOrEmpty(identMap["handle"]),
		Name:      jsonPyStrOr(identMap["name"], ""),
	}
	var wake *string
	if len(probe.WakeMode) > 0 && !isJSONNullOrEmpty(probe.WakeMode) {
		w := jsonPyStr(probe.WakeMode)
		wake = &w
	}
	return decodedDeclareSession{
		sid:           sid,
		hasSID:        hasSID,
		code:          jsonPyStrOr(probe.Code, ""),
		role:          jsonPyStrOr(probe.Role, ""),
		name:          ident.Name,
		wake:          wake,
		ident:         ident,
		secretOutcome: apiv3.SessionSecretOutcome(jsonStringOrEmpty(probe.SessionSecretOutcome)),
	}
}

func jsonStringOrEmpty(raw json.RawMessage) string {
	s, _ := jsonStringStrict(raw)
	return s
}

type startField struct {
	key string
	val any
}

type startReply struct {
	fields          []startField
	envSessionID    string
	envSessionCode  string
	envSessionProof string
}

// receive follows `_recevoir`: (signal valid and coming from the session,
// nil) or (nil, refusal response).
func (a *Welcome) receive(raw any, peerPID int, aPID bool) (*contract.Signal, *startReply) {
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
		return nil, &startReply{fields: []startField{
			{"code", 1}, {"output", "Odea — refusal " + rl.Code + ": " + rl.Why + "."}, {"refusal", rl.Code},
		}}
	}
	if err != nil {
		return nil, &startReply{fields: []startField{
			{"code", 1}, {"output", fmt.Sprintf("Odea — refusal connector_error: %T.", err)}, {"refusal", "connector_error"},
		}}
	}
	if cs, ok := a.tool(sig.Tool).(contract.SignalFix); ok {
		sig = cs.FixSignal(sig)
	}
	if a.toolState(sig.Tool) == "excluded" {
		return nil, &startReply{fields: []startField{
			{"code", 0}, {"refusal", "excluded_tool"}, {"output",
				"Odea — " + sig.Tool + " is excluded by the owner on this machine (Machines view " +
					"of Odea): session not declared, no wake-up."},
		}}
	}
	return &sig, nil
}

func (a *Welcome) startTyped(raw any, peerPID int, aPID bool) startReply {
	sig, rep := a.receive(raw, peerPID, aPID)
	if sig == nil {
		return *rep
	}
	if ap, ok := a.tool(sig.Tool).(contract.CustomWelcome); ok {
		r := ap.StartWelcome(a, *sig, peerPID, aPID, sig.LiveWatch)
		fields := []startField{{"code", r.Code}, {"output", r.Output}, {"served", r.Served}}
		if r.WithSessionID {
			fields = append(fields, startField{"session_id", r.SessionID})
			a.pushServed(sig.Tool, sig.Source, r.SessionID, r.Output, r.Short)
			if a.OnDeclaration != nil {
				a.OnDeclaration()
			}
		}
		return startReply{fields: fields}
	}
	repo := machine.EffectiveRepository(sig.Cwd, sig.Repository, a.projectRoot)
	rawDecl, err := a.declareRaw(*sig, repo)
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
			return startReply{fields: []startField{
				{"code", 0}, {"served", false}, {"output",
					"Odea — unreachable (" + inj.Error() + "): session not yet declared; the connector will " +
						"declare and deliver it once Odea is back. The welcome sheet will arrive at the next " +
						"conversation start."},
			}}
		case errors.As(err, &rf):
			return startReply{fields: []startField{
				{"code", 0}, {"served", false}, {"refusal", rf.ErrorName}, {"output",
					"Odea — declaration refused (" + RefusalText(rf) + "). The session continues without Odea."},
			}}
		}
		return startReply{fields: []startField{
			{"code", 0}, {"served", false}, {"output", fmt.Sprintf("Odea — connector error (%T).", err)},
		}}
	}
	dec := decodeDeclareSession(rawDecl)
	if !dec.hasSID {
		return startReply{fields: []startField{
			{"code", 0}, {"served", false}, {"output", "Odea — unexpected response from Odea on declaration."},
		}}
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
	return startReply{
		fields: []startField{
			{"code", 0}, {"output", output}, {"env", nil}, {"session_id", sid}, {"served", served},
		},
		envSessionID:    fmt.Sprint(sid),
		envSessionCode:  code,
		envSessionProof: a.sessionProof(sig.Tool, sig.Key, sid),
	}
}

// sessionProof omits ODEA_SESSION_PROOF for ShellLinkToolVariable tools (#1641).
func (a *Welcome) sessionProof(tool, key string, sid int64) string {
	if a.Secrets == nil {
		return ""
	}
	if s, ok := a.tool(tool).(contract.LinksShells); ok && s.ShellLink() == contract.ShellLinkToolVariable {
		return ""
	}
	proof, ok, err := a.Secrets.Proof(tool, key, sid)
	if err != nil {
		a.journal(fmt.Sprintf("session secrets: proof read failed (%v)", err))
		return ""
	}
	if !ok || proof.Empty() {
		return ""
	}
	return proof.Reveal()
}

type startEnv struct {
	SessionID    string `json:"ODEA_SESSION_ID"`
	SessionCode  string `json:"ODEA_SESSION_CODE,omitempty"`
	SessionProof string `json:"ODEA_SESSION_PROOF,omitempty"`
}

func encodeStartFields(fields []startField, envSessionID, envSessionCode, envSessionProof string) json.RawMessage {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, _ := encodeJSON(f.key)
		buf.Write(k)
		buf.WriteByte(':')
		if f.key == "env" {
			v, _ := encodeJSON(startEnv{SessionID: envSessionID, SessionCode: envSessionCode, SessionProof: envSessionProof})
			buf.Write(v)
			continue
		}
		v, _ := encodeJSON(f.val)
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

// Start follows `Welcome.demarrer`: declares (or attaches) the session,
// reads the welcome sheet, hands it over to the deliverer.
func (a *Welcome) Start(raw any, peerPID int, aPID bool) json.RawMessage {
	r := a.startTyped(raw, peerPID, aPID)
	return encodeStartFields(r.fields, r.envSessionID, r.envSessionCode, r.envSessionProof)
}

// Declare: `POST /api/v3/sessions` with the machine's token.
func (a *Welcome) Declare(sig contract.Signal, repo string) (json.RawMessage, error) {
	return a.declareRaw(sig, repo)
}

func (a *Welcome) declareRaw(sig contract.Signal, repo string) (json.RawMessage, error) {
	if repo == "" {
		return nil, api.NewRefusal(409, map[string]any{"error": "outside_project",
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
			sig.FolderProof = machine.FolderProof(sig.Cwd, repoRoot)
			sig.PathCaseInsensitive = machine.PathCaseInsensitive(repoRoot)
			if sig.Remote == "" && a.Remote != nil {
				sig.Remote = a.Remote(repoRoot)
			}
		}
	}
	body := DeclarationBody(sig, repo, sy, a.tool(sig.Tool))
	body, prepared := a.withPreparedSecrets(body, sig)
	raw, err := a.send("POST", "/api/v3/sessions", body, 10*time.Second, 0)
	if err == nil {
		dec := decodeDeclareSession(raw)
		if prepared && dec.hasSID && dec.sid > 0 {
			a.settleDeclarationSecret(sig.Tool, sig.Key, dec.sid, dec.secretOutcome)
		}
		if repoRoot != "" && dec.hasSID && dec.sid > 0 {
			a.recordBaseline(dec.sid, sig.Key, repoRoot)
		}
		if a.OnDeclaration != nil {
			a.OnDeclaration()
		}
	}
	return raw, err
}

func (a *Welcome) withPreparedSecrets(body DeclarationPayload, sig contract.Signal) (DeclarationPayload, bool) {
	if a.Secrets == nil || a.onTrial() || sig.Tool == "" || sig.Key == "" || !a.canProtectTool(sig.Tool) {
		return body, false
	}
	pair, err := a.Secrets.Prepare(sig.Tool, sig.Key)
	if err != nil {
		a.journal(fmt.Sprintf("session secrets: prepare skipped (%v)", err))
		return body, false
	}
	return body.WithSecrets(pair), true
}

func (a *Welcome) canProtectTool(tool string) bool {
	if s, ok := a.tool(tool).(contract.LinksShells); ok && s.ShellLink() == contract.ShellLinkNone {
		return false
	}
	return true
}

func (a *Welcome) settleDeclarationSecret(tool, key string, sid int64, outcome apiv3.SessionSecretOutcome) {
	if a.Secrets == nil {
		return
	}
	var err error
	switch outcome {
	case apiv3.SessionSecretAdopted:
		err = a.Secrets.Confirm(tool, key, sid)
	case apiv3.SessionSecretKept:
		err = a.Secrets.Abandon(tool, key, sid)
	default:
		err = a.Secrets.Abandon(tool, key, 0)
	}
	if err != nil {
		a.journal(fmt.Sprintf("session secrets: settle skipped (%v)", err))
	}
}

// Deliver follows `Welcome.livrer`: hands the session over to the deliverer;
// (served, wake-up lines — "Réveil : …", then the permissions if the mode is
// known, WakeupLines).
func (a *Welcome) Deliver(sig contract.Signal, sid int64, name, repo string, wake *string, peerPID int, aPID, resumed bool) (bool, []string) {
	no := func(reason string) (bool, []string) { return false, a.WakeupLines(sig, sid, false, reason) }
	if a.Deliverer == nil {
		return no(CutDeliveryReason)
	}
	if wake != nil && *wake != "push" {
		return no("Odea set wake mode \"" + *wake + "\"")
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
	rawDecl, err := a.declareRaw(sig, repo)
	if err != nil {
		return d, err
	}
	dec := decodeDeclareSession(rawDecl)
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
