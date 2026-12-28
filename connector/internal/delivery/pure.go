// Reading the raw signal sent by a hook shim, and formatting: pure
// functions.
package delivery

import (
	"fmt"
	"path/filepath"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/sessionsecrets"
	"odea/shared/apiv3"
	"odea/shared/gitremote"
)

func dans(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// ReadWelcome follows `lire_accueil`: the `start` signal of a hook
// shim, validated. The PID is required (then checked against the
// caller's ancestry); the messaging token is never returned. ZCode: the key
// is a `sess_…`, and the PID that of the hook shim's ZCode process.
func (a *Welcome) ReadWelcome(raw any) (contract.Signal, error) {
	var zero contract.Signal
	obj, ok := rawObjectMap(raw)
	if !ok {
		return zero, refusal("unreadable_signal", "a JSON object is expected")
	}
	m := renameRawKeys(obj, contract.LegacySignalKeys)
	tool, _ := jsonStringStrict(m["tool"])
	o := a.tool(tool)
	if o == nil {
		return zero, refusal("unknown_tool", "only the shims of Claude Code and ZCode send this signal")
	}
	key, ok := jsonStringStrict(m["key"])
	if !ok || !reKey.MatchString(key) {
		return zero, refusal("unreadable_signal", "session key missing or unreadable")
	}
	p, ok := jsonIntValue(m["pid"])
	if !ok || p <= 1 {
		return zero, refusal("outside_session", "the signal does not carry the session's "+
			"process (pid): it can only come from its shim")
	}
	cwd, ok := jsonStringStrict(m["cwd"])
	if !ok || cwd == "" {
		return zero, refusal("unreadable_signal", "session folder (cwd) missing")
	}
	s := contract.Signal{Tool: tool, Key: key, PID: p, WithPID: true, Cwd: cwd}
	texts := map[string]*string{"mode": &s.Mode, "source": &s.Source, "socket": &s.Socket,
		"token": &s.Token, "repository": &s.Repository, "role": &s.Role, "shell": &s.Shell}
	for _, k := range []string{"mode", "source", "socket", "token", "repository", "role", "shell"} {
		if v, present := m[k]; present && !isJSONNullOrEmpty(v) {
			sv, ok := jsonStringStrict(v)
			if !ok {
				return zero, refusal("unreadable_signal", k+": a text is expected")
			}
			*texts[k] = sv
		}
	}
	if b, ok := jsonBoolStrict(m["mailbox"]); ok {
		s.Inbox, s.WithInbox = b, true
	}
	if bv, ok := jsonBoolStrict(m["live_watch"]); ok {
		s.LiveWatch = bv
	}
	// the spawn the session is born from, and the Claude Code job from which
	// the hook shim draws it (the adapter reads it, FixSignal).
	s.Action = actionOfRaw(m["action"])
	if j, ok := jsonStringStrict(m["job"]); ok {
		s.Job = j
	}
	if !dans(permissionModes, s.Mode) {
		s.Mode = ""
	}
	valid := dans(Sources, s.Source)
	if !valid {
		if sv, ok := o.(contract.ExtraSource); ok {
			valid = sv.ValidSource(s.Source)
		}
	}
	if !valid {
		s.Source = "startup"
	}
	role := strings.Join(strings.Fields(s.Role), " ")
	if r := []rune(role); len(r) > apiv3.RoleMaxLen {
		role = string(r[:apiv3.RoleMaxLen])
	}
	s.Role = role
	return s, nil
}

// ModeClass follows `classe_de_mode`: `bypass` / `prompting`, or ""
// (None).
func ModeClass(mode string) string {
	if !dans(permissionModes, mode) {
		return ""
	}
	if mode == "bypassPermissions" {
		return "bypass"
	}
	return "prompting"
}

// DeclarationSystem is the typed system sub-object sent in POST /api/v3/sessions.
type DeclarationSystem struct {
	OS      string `json:"os,omitempty"`
	Kernel  string `json:"kernel,omitempty"`
	Arch    string `json:"arch,omitempty"`
	WSL     *bool  `json:"wsl,omitempty"`
	Version string `json:"version,omitempty"`
	Shell   string `json:"shell,omitempty"`
}

func (s DeclarationSystem) empty() bool {
	return s.OS == "" && s.Kernel == "" && s.Arch == "" && s.WSL == nil && s.Version == "" && s.Shell == ""
}

// DeclarationPayload is the typed request body sent to POST /api/v3/sessions.
type DeclarationPayload struct {
	AgentType  string             `json:"agent_type"`
	Repo       string             `json:"repo"`
	Adapter    string             `json:"adapter"`
	Cwd        string             `json:"cwd"`
	SessionKey string             `json:"session_key"`
	PID        int                `json:"pid,omitempty"`
	System     *DeclarationSystem `json:"system,omitempty"`
	Role       string             `json:"role,omitempty"`
	Action     int64              `json:"action,omitempty"`
	Remote     string             `json:"remote,omitempty"`
	RepoRoot   string             `json:"repo_root,omitempty"`
	// FolderProof: the identity of the git root folder, empty for a linked worktree.
	FolderProof           string              `json:"folder_proof,omitempty"`
	PathCaseInsensitive   bool                `json:"path_case_insensitive,omitempty"`
	SessionSecret         apiv3.SessionSecret `json:"session_secret,omitempty"`
	PreviousSessionSecret apiv3.SessionSecret `json:"previous_session_secret,omitempty"`
}

func (p DeclarationPayload) WithSecrets(pair sessionsecrets.Pair) DeclarationPayload {
	if !pair.Next.Empty() {
		p.SessionSecret = apiv3.SessionSecret(pair.Next.Reveal())
	}
	if !pair.Previous.Empty() {
		p.PreviousSessionSecret = apiv3.SessionSecret(pair.Previous.Reveal())
	}
	return p
}

// DeclarationBody follows `corps_declaration`: the body of `POST
// /api/v3/sessions` for a hook shim session. `o`: the tool's adapter (its
// adapter name and its own fields are optional capabilities,
// contract.AdapterName and contract.DeclarationFields — ZCode: the
// `zcode-boite` adapter, and never a pid, one ZCode process carries several
// sessions: it does not designate its own, as the ZCode hook declared it).
func DeclarationBody(sig contract.Signal, repo string, system contract.System, o contract.Tool) DeclarationPayload {
	tool := sig.Tool
	adapter := tool
	if na, ok := o.(contract.AdapterName); ok {
		adapter = na.Adapter()
	}
	body := DeclarationPayload{
		AgentType:  tool,
		Repo:       repo,
		Adapter:    adapter,
		Cwd:        sig.Cwd,
		SessionKey: sig.Key,
		Role:       sig.Role,
	}
	if cd, ok := o.(contract.DeclarationFields); ok {
		ch := cd.AddFields(sig)
		if ch.PID > 0 {
			body.PID = ch.PID
		}
		sy := DeclarationSystem{
			OS:      system.OS,
			Kernel:  system.Kernel,
			Arch:    system.Arch,
			WSL:     system.WSL,
			Version: system.Version,
			Shell:   ch.Shell,
		}
		if !sy.empty() {
			body.System = &sy
		}
	}
	// the spawn the session is born from — Odea attaches it as soon as it
	// is declared, its welcome sheet says its birth.
	if sig.Action > 0 {
		body.Action = sig.Action
	}
	if rem := gitremote.Normalize(sig.Remote); rem != "" {
		body.Remote = rem
	}
	if root := strings.TrimSpace(sig.RepoRoot); root != "" && filepath.Clean(root) != filepath.Clean(sig.Cwd) {
		body.RepoRoot = root
	}
	body.FolderProof = sig.FolderProof
	body.PathCaseInsensitive = sig.PathCaseInsensitive
	return body
}

// IdentityLine follows `ligne_identite`. The displayed label of the tool
// ("Claude Code", "ZCode"…) comes from its adapter (Label()), looked up in
// the welcome's registry; "?" or the raw name if unknown locally (for
// example the identity comes from Odea, not from this machine).
func (a *Welcome) IdentityLine(ident contract.WelcomeIdentity, sid int64, code, role string) string {
	repo := ident.Repo
	if repo == "" {
		repo = "none"
	}
	tool := ident.AgentType
	if tool == "" {
		tool = "?"
	} else if o := a.tool(ident.AgentType); o != nil {
		tool = o.Label()
	}
	handle := ident.Handle
	if handle == "" {
		handle = "?"
	}
	var sess, end string
	if code != "" {
		sess = "session \"" + code + "\""
		if role != "" {
			sess += " · " + role
		}
		end = fmt.Sprintf(" (#%d, handle %s)", sid, handle)
	} else {
		sess, end = fmt.Sprintf("session #%d", sid), " (handle "+handle+")"
	}
	machine := ident.Machine
	if machine == "" {
		machine = "?"
	}
	if repo == "aucun" || repo == "none" {
		repo = "no repository"
	}
	return "Odea — " + machine + " › " + repo + " › " + tool + " · " + sess + end
}

// WelcomeSheetPath follows `chemin_fiche`: full at startup only, short otherwise.
func WelcomeSheetPath(sid int64, source string) string {
	return welcomeSheetPath(sid, source != "startup")
}

// welcomeSheetPath: the path of the welcome sheet of all tools
// (`access=command`), full or short — the short one is also asked again when
// the full one exceeds the tool's cap (BoundWelcome, served.go).
func welcomeSheetPath(sid int64, short bool) string {
	c := ""
	if short {
		c = "&short=true"
	}
	return fmt.Sprintf("/api/v3/sessions/%d/welcome?format=json&access=command%s", sid, c)
}

// RefusalText follows `texte_refus`.
func RefusalText(e *api.Refusal) string {
	var parts []string
	for _, x := range []string{e.ErrorName + ":", strings.TrimSpace(e.Why()), strings.TrimSpace(e.WhatToDo())} {
		if x != "" {
			parts = append(parts, x)
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
