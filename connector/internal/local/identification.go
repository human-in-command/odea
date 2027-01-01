package local

// Identification of the caller (formerly `agora_local.choisir`), and the
// guard "the signal comes from the session"
// (`agora_livraison.verifier_ascendance`), ported as they are.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const MaxAncestry = 15

// LocalRefusal: a refusal from the connector itself. WhatToDo: "" for a
// delivery refusal (DeliveryRefusal, merged here: the two types were almost
// identical), which has none.
type LocalRefusal struct {
	Code, Why, WhatToDo string
}

func (e *LocalRefusal) Error() string { return e.Code + ": " + e.Why }

// Line: `refusal <code>: <why> → <what to do>`.
func (e *LocalRefusal) Line() string {
	return "refusal " + e.Code + ": " + e.Why + " → " + e.WhatToDo
}

type Identification struct {
	SessionID int64
	Code      string // "": None
	Handle    string // "": None
	AgentType string // "": None
	Source    string // ascendance | variable | code
	Detail    string
	Link      CallerLink
	Notes     []string
}

// SessionName: `"code"`, otherwise `#<id>`.
func (i Identification) SessionName() string {
	if i.Code != "" {
		return "\"" + i.Code + "\""
	}
	return fmt.Sprintf("#%d", i.SessionID)
}

// Ancestry follows `ascendance`: the process and its ancestors, from the
// closest to the farthest, up to init (excluded). Without the `parent`
// primitive: the pid alone.
func Ancestry(m contract.Machine, pid int, levels int) []int {
	var out []int
	for pid > 1 && len(out) < levels {
		out = append(out, pid)
		p, err := m.Parent(pid)
		if err != nil {
			break
		}
		pid = p
	}
	return out
}

// ToolProcesses follows `processus_des_outils`: pid → (tool, key), the
// tool processes that carry a live session on this machine.
func ToolProcesses(tools []contract.Tool) map[int][2]string {
	out := map[int][2]string{}
	for _, a := range tools {
		s, ok := a.(contract.ProcessSessions)
		if !ok {
			continue
		}
		for pid, key := range s.ProcessSessions() {
			out[pid] = [2]string{a.Name(), key}
		}
	}
	return out
}

// UndeclaredRemedy: what an agent does on its own to declare its session: replay
// the startup hook from its shell ("resume the conversation" is out of its reach).
// The key is the tool's identification variable, otherwise named to be filled in.
func UndeclaredRemedy(tool string, tools []contract.Tool) string {
	short, key := tool, "<session key>"
	if short == "" {
		short = "<tool>"
	}
	for _, o := range tools {
		if o.Name() != tool {
			continue
		}
		short = o.ShortName()
		if io, ok := o.(contract.IdentificationHints); ok {
			if v := io.IdentificationVariables(); len(v) > 0 {
				key = "$" + v[0]
			}
		}
	}
	return `declare it from this shell by replaying the startup hook: echo "{\"session_id\":\"` + key +
		`\"}" | odea shim ` + short + ` demarrer (outside an approved project the session is not declared: ` +
		`approve its folder in the Machines view; after odea off, odea on first); a shim that declares nothing says why ` +
		`in ~/.odea/logs/odea.log ("hook ignored: …")`
}

const NoSession = "odea -s <code> <command> (the code of your session is at the head of its " +
	"welcome sheet); without an Odea session, nothing to do"

func multiSessionTool(tool string, tools []contract.Tool) bool {
	for _, o := range tools {
		if o.Name() != tool {
			continue
		}
		p, ok := o.(contract.MultipleSessionsPerProcess)
		return ok && p.MultipleSessionsPerProcess()
	}
	return false
}

func toolVariable(tool string, tools []contract.Tool, indices map[string]string) string {
	if len(indices) == 0 {
		return ""
	}
	for _, o := range tools {
		if o.Name() != tool {
			continue
		}
		io, ok := o.(contract.IdentificationHints)
		if !ok {
			return ""
		}
		for _, v := range io.IdentificationVariables() {
			if val := indices[v]; val != "" {
				return val
			}
		}
		return ""
	}
	return ""
}

type SessionEntry struct {
	SessionID  int64  `json:"session_id"`
	Code       string `json:"code"`
	Handle     string `json:"handle"`
	AgentType  string `json:"agent_type"`
	SessionKey string `json:"session_key"`
	HasKey     bool   `json:"-"`
	PID        int64  `json:"pid"`
	HasPID     bool   `json:"-"`
}

func SessionEntryFromAPIV3(sess apiv3.Session) SessionEntry {
	out := SessionEntry{
		SessionID: sess.SessionID,
		Code:      sess.Code,
		Handle:    sess.Handle,
		AgentType: sess.AgentType,
	}
	if sess.SessionKey != nil {
		out.SessionKey = *sess.SessionKey
		out.HasKey = true
	}
	if sess.PID != nil {
		out.PID = int64(*sess.PID)
		out.HasPID = true
	}
	return out
}

// UnmarshalJSON decodes a session entry from apiv3.Session when canonical,
// falling back to strict integer session_id/pid and scalar-tolerant
// code/handle fields for older servers.
func (s *SessionEntry) UnmarshalJSON(b []byte) error {
	var sess apiv3.Session
	if json.Unmarshal(b, &sess) == nil && sess.SessionID > 0 {
		*s = SessionEntryFromAPIV3(sess)
		return nil
	}
	type rawSession struct {
		SessionID  json.RawMessage `json:"session_id"`
		Code       json.RawMessage `json:"code"`
		Handle     json.RawMessage `json:"handle"`
		AgentType  json.RawMessage `json:"agent_type"`
		SessionKey json.RawMessage `json:"session_key"`
		PID        json.RawMessage `json:"pid"`
	}
	var r rawSession
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	id, ok := jsonInt64Value(r.SessionID)
	if !ok {
		return fmt.Errorf("missing session_id")
	}
	s.SessionID = id
	s.Code = jsonScalarString(r.Code)
	s.Handle = jsonScalarString(r.Handle)
	_ = json.Unmarshal(r.AgentType, &s.AgentType)
	var key string
	if json.Unmarshal(r.SessionKey, &key) == nil && len(bytes.TrimSpace(r.SessionKey)) > 0 && r.SessionKey[0] == '"' {
		s.SessionKey = key
		s.HasKey = true
	}
	if pid, ok := jsonInt64Value(r.PID); ok {
		s.PID = pid
		s.HasPID = true
	}
	return nil
}

func jsonScalarString(raw json.RawMessage) string {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return ""
	}
	var s string
	if json.Unmarshal(t, &s) == nil {
		return s
	}
	var b bool
	if json.Unmarshal(t, &b) == nil {
		if b {
			return "True"
		}
		return "False"
	}
	return string(t)
}

func (s SessionEntry) designates(value string) bool {
	v := stripPy(value)
	if v == "" {
		return false
	}
	return v == strconv.FormatInt(s.SessionID, 10) || v == s.Code
}

func newerEntry(cands []SessionEntry) SessionEntry {
	best := cands[0]
	for _, c := range cands[1:] {
		if c.SessionID > best.SessionID {
			best = c
		}
	}
	return best
}

func (s SessionEntry) nameOf() string {
	if s.Code != "" {
		return "\"" + s.Code + "\""
	}
	return "#" + strconv.FormatInt(s.SessionID, 10)
}

func (s SessionEntry) ident(source, detail string, link CallerLink, notes []string) *Identification {
	return &Identification{
		Link:      link,
		SessionID: s.SessionID,
		Code:      s.Code,
		Handle:    s.Handle,
		AgentType: s.AgentType,
		Source:    source,
		Detail:    detail,
		Notes:     notes,
	}
}

// Pick follows `choisir` (pure): ancestry is authoritative; otherwise `-s`, the
// tool's identification variables (contract.IdentificationHints, in registry
// order), then ODEA_SESSION_ID and ODEA_SESSION_CODE; otherwise refusal.
func Pick(asc []int, process map[int][2]string, sessions []SessionEntry,
	tools []contract.Tool, indices map[string]string, explicit string) (*Identification, error) {
	found, detail, link, ok, err := pickByAncestry(asc, process, sessions, tools, indices)
	if err != nil {
		return nil, err
	}
	if ok {
		var notes []string
		if explicit != "" && !found.designates(explicit) {
			notes = append(notes, "-s "+explicit+" ignored: this shell belongs to session "+found.nameOf())
		}
		for _, v := range []string{"ODEA_SESSION_ID", "ODEA_SESSION_CODE"} {
			if x := indices[v]; x != "" && !found.designates(x) {
				notes = append(notes, "variable "+v+"="+x+" stale, ignored")
				break
			}
		}
		return found.ident("ascendance", detail, link, notes), nil
	}
	return pickByTrials(sessions, tools, indices, explicit)
}

func filterSessions(opened []SessionEntry, f func(SessionEntry) bool) []SessionEntry {
	var out []SessionEntry
	for _, s := range opened {
		if f(s) {
			out = append(out, s)
		}
	}
	return out
}

func pickByAncestry(asc []int, process map[int][2]string, opened []SessionEntry,
	tools []contract.Tool, indices map[string]string) (SessionEntry, string, CallerLink, bool, error) {
	for _, pid := range asc {
		if gate, ok := process[pid]; ok {
			return pickByGateProcess(pid, gate[0], gate[1], opened, tools, indices)
		}
		cands := filterSessions(opened, func(s SessionEntry) bool {
			return s.HasPID && s.PID == int64(pid)
		})
		if len(cands) > 0 {
			found, link := newerEntry(cands), LinkProcess
			if multiSessionTool(found.AgentType, tools) {
				link = LinkDesignation
			}
			return found, fmt.Sprintf("process %d declared by the session", pid), link, true, nil
		}
	}
	return SessionEntry{}, "", LinkDesignation, false, nil
}

func pickByGateProcess(pid int, tool, key string, opened []SessionEntry,
	tools []contract.Tool, indices map[string]string) (SessionEntry, string, CallerLink, bool, error) {
	multi := multiSessionTool(tool, tools)
	link := LinkProcess
	// The zcode app-server sets the exact key in each child shell (ZCODE_SESSION_ID):
	// it prevails over the key guessed by the shared engine, so that a sister or an
	// internal sub-agent cannot borrow an identity.
	if multi {
		link = LinkDesignation
		if v := toolVariable(tool, tools, indices); v != "" {
			key, link = v, LinkToolProcessVariable
		}
	}
	cands := filterSessions(opened, func(s SessionEntry) bool {
		return s.AgentType == tool && s.HasKey && s.SessionKey == key
	})
	if len(cands) == 0 && !multi {
		cands = filterSessions(opened, func(s SessionEntry) bool {
			return s.AgentType == tool && s.HasPID && s.PID == int64(pid)
		})
	}
	if len(cands) == 0 {
		who := " " + tool
		if tool == "" {
			who = " of a tool"
		}
		return SessionEntry{}, "", LinkDesignation, false, &LocalRefusal{"undeclared_session",
			fmt.Sprintf("this shell belongs to a session%s (process %d) "+
				"that is not declared on Odea (ODEA_OFF, odea off, startup hook "+
				"ignored, or declaration failed)", who, pid),
			UndeclaredRemedy(tool, tools)}
	}
	return newerEntry(cands), fmt.Sprintf("process %s %d", tool, pid), link, true, nil
}

// provenSession picks among sessions sharing a designation by proof, never by age (#3109).
func provenSession(cands []SessionEntry, tools []contract.Tool, indices map[string]string) (SessionEntry, error) {
	if len(cands) == 1 {
		return cands[0], nil
	}
	declared := stripPy(indices["ODEA_SESSION_ID"])
	for _, s := range cands {
		if strconv.FormatInt(s.SessionID, 10) == declared {
			return s, nil
		}
	}
	for _, tool := range tools {
		key := toolVariable(tool.Name(), tools, indices)
		found := filterSessions(cands, func(s SessionEntry) bool {
			return s.AgentType == tool.Name() && s.HasKey && s.SessionKey == key
		})
		if key != "" && len(found) == 1 {
			return found[0], nil
		}
	}
	numbers := make([]string, 0, len(cands))
	for _, s := range cands {
		numbers = append(numbers, strconv.FormatInt(s.SessionID, 10))
	}
	return SessionEntry{}, &LocalRefusal{string(apiv3.CodeSessionAmbiguous),
		"several open sessions of this machine answer to this designation and nothing proves which one is calling",
		"odea -s <number> <command>, with your own number among: " + strings.Join(numbers, ", ")}
}

func pickByTrials(opened []SessionEntry, tools []contract.Tool, indices map[string]string, explicit string) (*Identification, error) {
	type trial struct {
		source, value string
		link          CallerLink
		test          func(SessionEntry) bool
	}
	declared := stripPy(indices["ODEA_SESSION_ID"])
	trials := []trial{
		{"code", explicit, LinkDesignation, func(s SessionEntry) bool { return s.designates(explicit) }},
	}
	for _, o := range tools {
		io, ok := o.(contract.IdentificationHints)
		if !ok {
			continue
		}
		toolName := o.Name()
		for _, v := range io.IdentificationVariables() {
			v := v
			trials = append(trials, trial{"variable " + v, indices[v], LinkToolVariable, func(s SessionEntry) bool {
				return s.AgentType == toolName && s.HasKey && s.SessionKey == indices[v]
			}})
		}
	}
	trials = append(trials,
		trial{"variable ODEA_SESSION_ID", indices["ODEA_SESSION_ID"], LinkDesignation, func(s SessionEntry) bool {
			return s.designates(indices["ODEA_SESSION_ID"])
		}},
		trial{"variable ODEA_SESSION_CODE", indices["ODEA_SESSION_CODE"], LinkDesignation, func(s SessionEntry) bool {
			return declared == "" && s.designates(indices["ODEA_SESSION_CODE"])
		}},
	)
	for _, e := range trials {
		if e.value == "" {
			continue
		}
		if cands := filterSessions(opened, e.test); len(cands) > 0 {
			sess, err := provenSession(cands, tools, indices)
			if err != nil {
				return nil, err
			}
			link := e.link
			if link == LinkDesignation && sess.HasKey && sess.SessionKey != "" && toolVariable(sess.AgentType, tools, indices) == sess.SessionKey {
				link = LinkToolVariable
			}
			if e.source == "code" {
				return sess.ident("code", "-s", link, nil), nil
			}
			return sess.ident("variable", e.source[len("variable "):], link, nil), nil
		}
		if e.source == "code" {
			return nil, &LocalRefusal{"unknown_session",
				"-s " + e.value + " does not designate any open session of this machine",
				"give the code or the number of its session (at the head of its welcome sheet)"}
		}
	}
	if declared != "" {
		return nil, &LocalRefusal{"unknown_session",
			"session " + declared + " of this shell is no longer open on this machine",
			"if this session was handed off, nothing to do: its successor carries on; otherwise " +
				"`odea -s <number> <command>`, with the number of your own session (at the head of its welcome sheet)"}
	}
	return nil, &LocalRefusal{"unknown_session",
		"this shell belongs to no Odea session of this machine (no session " +
			"process among its ancestors, no session variable)",
		NoSession}
}

// DeliveryRefusal: the connector does not take the session (code, why) — an
// alias of LocalRefusal (the two types, almost identical, are merged into a
// single family; WhatToDo stays "" for these refusals).
type DeliveryRefusal = LocalRefusal

// VerifyAncestry follows `verifier_ascendance`: for a session with a process, the
// PID is required and must be in the socket peer's ancestry, so that no other local
// process hands over a session that is not its own (ZCode: the PID bounds the process).
func VerifyAncestry(tool string, pid int, aPID bool, peerPID int, m contract.Machine) error {
	if !aPID {
		return &DeliveryRefusal{Code: "outside_session", Why: "the signal does not carry the session's " +
			"process (pid): it can only come from its shim"}
	}
	if peerPID == 0 || m == nil {
		return &DeliveryRefusal{Code: "outside_session", Why: "unknown caller (no peer on the socket): " +
			"impossible to check that it comes from the session"}
	}
	for _, p := range Ancestry(m, peerPID, MaxAncestry) {
		if p == pid {
			return nil
		}
	}
	return &DeliveryRefusal{Code: "outside_session", Why: fmt.Sprintf("the signal does not come from the session "+
		"(process %d absent from the ancestry)", pid)}
}
