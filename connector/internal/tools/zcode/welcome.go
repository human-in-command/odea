package zcode

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const PromptSource = "invite"

func (*ZCode) Adapter() string { return "zcode-boite" }

func (*ZCode) ValidSource(source string) bool { return source == PromptSource }

func (*ZCode) IdentificationVariables() []string { return []string{"ZCODE_SESSION_ID"} }

// The app-server sets ZCODE_SESSION_ID in each shell (#1641).
func (*ZCode) ShellLink() contract.ShellLink { return contract.ShellLinkToolVariable }

// Matches the zcode.cjs CLI, or the app's zcode-cli process, which renames its title.
func IsZCode(argv []string) bool {
	if len(argv) > 0 && strings.TrimSpace(argv[0]) == "zcode-cli" {
		return true
	}
	for _, x := range argv {
		if filepath.Base(x) == "zcode.cjs" {
			return true
		}
	}
	return false
}

func (*ZCode) IsProcess(argv []string) bool { return IsZCode(argv) }

// Local: without URL or token, it only talks to the service.
func watchCommand(binary, sess string, sid int64) string {
	return joinPath([]string{binary, "attendre", "--session", sess, "--odea-session", fmt.Sprint(sid)})
}

// Written to its file too: the prompt and end-of-turn shims re-read it.
func watchLine(binary, sess string, sid int64, mailbox bool) string {
	if !mailbox {
		return "DEGRADED wake-up: ZCODE_MESSAGE_ENABLED is not set in ZCode's " +
			"environment — the mailbox is ignored; read your threads yourself " +
			"(fix the ~/.local/bin/zcode launcher)."
	}
	cmd := watchCommand(binary, sess, sid)
	f := ZCodeWatchFile(sess)
	if os.MkdirAll(filepath.Dir(f), 0o700) == nil {
		_ = os.WriteFile(f, []byte(cmd+"\n"), 0o644)
	}
	return "Idle watch — DO THIS NOW, once: start in the background " +
		"(Bash tool, run_in_background: true) the command\n" +
		"  " + cmd + "\n" +
		"During a turn, Odea messages arrive on their own (mailbox). " +
		"While idle, this watch delivers them by exiting: restart it " +
		"first the same way, then read them and reply in the thread. While it " +
		"is running, Odea shows you as \"listening\"; otherwise \"unreachable\"."
}

func refusalText(code int, rf *api.Refusal) string {
	if rf == nil {
		return fmt.Sprintf("HTTP %d:", code)
	}
	return strings.TrimSpace(rf.ErrorName + ": " + strings.TrimSpace(rf.Why()) + " " + strings.TrimSpace(rf.WhatToDo()))
}

// The hook shim has already filtered (subagent, ODEA_OFF, unsubscribe, repository
// off the list).
func (z *ZCode) StartWelcome(a contract.WelcomeContext, sig contract.Signal, peerPID int, aPID bool, liveWatch bool) contract.RenderedWelcome {
	quietTime := func(l string) contract.RenderedWelcome {
		return contract.RenderedWelcome{Code: 0, Served: false, Output: "Odea — " + l + " The session continues without Odea."}
	}
	repo := machine.EffectiveRepository(sig.Cwd, sig.Repository, a.RootOf)
	sess, source := sig.Key, sig.Source
	if lc := z.launchedByKey(sess); lc != nil {
		z.lmu.Lock()
		if sig.Role == "" {
			// A held conversation lives in its repository's shared engine, whose environment has no
			// ODEA_ROLE (an engine serves several conversations): its role is that of its spawn.
			sig.Role = strings.Join(strings.Fields(lc.Role), " ")
		}
		sig.Action = lc.Action
		z.lmu.Unlock()
	}
	r, err := a.Declare(sig, repo)
	if err != nil {
		var rf *api.Refusal
		if errors.As(err, &rf) {
			return quietTime(fmt.Sprintf("declaration refused by %s (%s).", a.AgoraAddress(), refusalText(rf.Code, rf)))
		}
		return quietTime(fmt.Sprintf("unreachable (%s: %s).", a.AgoraAddress(), err))
	}
	dec := decodeDeclareSession(r)
	if !dec.ok {
		return quietTime(fmt.Sprintf("unexpected response from %s on declaration.", a.AgoraAddress()))
	}
	sid, code, role, name, ident := dec.sid, dec.code, dec.role, dec.name, dec.ident
	// Three parts (before, sheet, after), so BoundWelcome replaces the sheet alone when the
	// whole exceeds ZCode's ceiling. The identity line precedes only what is not a sheet.
	before := unsetRoles(a, dec.ignored, sid)
	var sheet string
	received := false
	switch source {
	case "startup":
		r, err := a.Do("GET", a.WelcomeSheetPath(sid, source), nil, 10*time.Second, sid)
		var rf *api.Refusal
		switch {
		case err == nil:
			sheet = decodeWelcomeText(r)
			received = sheet != ""
		case errors.As(err, &rf):
			sheet = fmt.Sprintf("welcome sheet refused (%s): GET /api/v3/sessions/%d/welcome.", refusalText(rf.Code, rf), sid)
		default:
			sheet = fmt.Sprintf("welcome sheet refused (%s): GET /api/v3/sessions/%d/welcome.", refusalText(0, nil), sid)
		}
	case PromptSource:
		sheet = "Conversation resumed — its Odea deliverer (the connector) " +
			"was no longer holding it, it is handed back to it; welcome sheet: " +
			fmt.Sprintf("GET /api/v3/sessions/%d/welcome.", sid)
	default:
		sheet = fmt.Sprintf("Resumed (%s) — welcome sheet omitted (served at startup "+
			"only): GET /api/v3/sessions/%d/welcome.", source, sid)
	}
	identity := a.IdentityLine(ident, sid, code, role)
	if !received {
		before = append([]string{identity}, before...)
	}
	var lines []string
	mailbox := sig.Inbox
	served := false
	deliverer := a.DelivererOf()
	switch {
	case name == "":
		lines = append(lines, a.WakeupLines(sig, sid, false, "identity name not returned by Odea")...)
	case deliverer == nil:
		lines = append(lines, a.WakeupLines(sig, sid, false, "delivery disabled on this machine")...)
	default:
		// The footer of pushed messages names the odea command, not a token header.
		s, err := a.ValidateSignal(contract.Signal{Tool: "zcode", SessionID: sid, WithSessionID: true, Key: sess,
			PID: sig.PID, WithPID: sig.WithPID, Name: name, Repository: repo, Cwd: sig.Cwd, Inbox: mailbox, WithInbox: true,
			Access: "commande"})
		if err == nil {
			_, err = deliverer.ServeSignal(s, peerPID, aPID, false)
		}
		var rl *local.DeliveryRefusal
		switch {
		case err == nil:
			served = true
			lines = append(lines, a.WakeupLines(sig, sid, true, "")...)
		case errors.As(err, &rl):
			a.Record(fmt.Sprintf("session %d not delivered: %s (%s)", sid, rl.Code, rl.Why))
			lines = append(lines, a.WakeupLines(sig, sid, false, "connector refused ("+rl.Code+")")...)
		default:
			lines = append(lines, a.WakeupLines(sig, sid, false, "connector refused")...)
		}
	}
	var watchLineText string
	if served && z.WokenByConnector(sess) {
		// Restarted by the connector itself (zcode --resume): no watch, since a watch cost one
		// request per turn. The watch command file is removed: no shim reads it.
		_ = os.Remove(ZCodeWatchFile(sess))
		watchLineText = "No watch to start: the machine's connector resumes this " +
			"conversation (zcode --resume) when a message arrives."
	} else {
		watchLineText = watchLine(a.BinaryPath(), sess, sid, mailbox)
		if liveWatch {
			watchLineText = "Idle watch: already running."
		}
	}
	lines = append(lines, watchLineText)
	output, short := a.BoundWelcome("zcode", source, sid, identity, before, sheet, lines)
	return contract.RenderedWelcome{Code: 0, Output: output, SessionID: sid, WithSessionID: true, Served: served, Short: short}
}

type decodedZCodeDeclare struct {
	sid     int64
	ok      bool
	code    string
	role    string
	name    string
	ident   contract.WelcomeIdentity
	ignored []apiv3.SessionIgnoredField
}

type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*f = ""
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		*f = flexString(s)
		return nil
	}
	*f = flexString(b)
	return nil
}

type fallbackDeclare struct {
	SessionID int64      `json:"session_id"`
	Code      flexString `json:"code"`
	Role      flexString `json:"role"`
	Identity  struct {
		Machine   flexString `json:"machine"`
		Repo      flexString `json:"repo"`
		AgentType flexString `json:"agent_type"`
		Handle    flexString `json:"handle"`
		Name      flexString `json:"name"`
	} `json:"identity"`
	Ignored []struct {
		Field     flexString `json:"field"`
		Announced flexString `json:"announced"`
		HeldBy    *struct {
			SessionID int64      `json:"session_id"`
			Role      flexString `json:"role"`
		} `json:"held_by"`
	} `json:"ignored"`
}

func decodedFromDeclareResp(resp apiv3.DeclareSessionResponse) decodedZCodeDeclare {
	var ignored []apiv3.SessionIgnoredField
	if resp.Ignored != nil {
		ignored = *resp.Ignored
	}
	return decodedZCodeDeclare{
		sid:  resp.SessionID,
		ok:   resp.SessionID > 0,
		code: resp.Code,
		role: resp.Role,
		name: resp.Identity.Name,
		ident: contract.WelcomeIdentity{
			Machine:   resp.Identity.Machine,
			Repo:      resp.Identity.Repo,
			AgentType: resp.Identity.AgentType,
			Handle:    resp.Identity.Handle,
			Name:      resp.Identity.Name,
		},
		ignored: ignored,
	}
}

func decodeDeclareSession(b []byte) decodedZCodeDeclare {
	if len(b) == 0 {
		return decodedZCodeDeclare{}
	}
	var resp apiv3.DeclareSessionResponse
	if json.Unmarshal(b, &resp) == nil && resp.SessionID > 0 {
		return decodedFromDeclareResp(resp)
	}
	var fb fallbackDeclare
	if json.Unmarshal(b, &fb) != nil || fb.SessionID <= 0 {
		return decodedZCodeDeclare{}
	}
	ignored := make([]apiv3.SessionIgnoredField, 0, len(fb.Ignored))
	for _, ig := range fb.Ignored {
		item := apiv3.SessionIgnoredField{
			Field:     string(ig.Field),
			Announced: string(ig.Announced),
		}
		if ig.HeldBy != nil {
			item.HeldBy = &apiv3.RoleHolderSummary{
				SessionID: ig.HeldBy.SessionID,
				Role:      string(ig.HeldBy.Role),
			}
		}
		ignored = append(ignored, item)
	}
	return decodedZCodeDeclare{
		sid:  fb.SessionID,
		ok:   true,
		code: string(fb.Code),
		role: string(fb.Role),
		name: string(fb.Identity.Name),
		ident: contract.WelcomeIdentity{
			Machine:   string(fb.Identity.Machine),
			Repo:      string(fb.Identity.Repo),
			AgentType: string(fb.Identity.AgentType),
			Handle:    string(fb.Identity.Handle),
			Name:      string(fb.Identity.Name),
		},
		ignored: ignored,
	}
}

func decodeWelcomeText(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	var resp apiv3.SessionWelcomeResponse
	if json.Unmarshal(b, &resp) == nil {
		return strings.TrimRight(resp.Text, "\n")
	}
	var fb struct {
		Text flexString `json:"text"`
	}
	if json.Unmarshal(b, &fb) == nil {
		return strings.TrimRight(string(fb.Text), "\n")
	}
	return ""
}

// A role the server did not set (the ignored block) is said in the log and the welcome
// sheet: an open predecessor may keep it, leaving the session with no role.
func formatUnsetRoleLine(a contract.WelcomeContext, sid int64, notice, holderRole string, holderSID int64, hasHolder bool) string {
	if notice == "" {
		notice = "empty"
	}
	who := "another open session"
	if hasHolder {
		who = fmt.Sprintf("session %d \"%s\"", holderSID, holderRole)
		a.Record(fmt.Sprintf("session %d: role %q not set at declaration "+
			"(already held by session %d %q)", sid, notice, holderSID, holderRole))
	} else {
		a.Record(fmt.Sprintf("session %d: role %q not set at declaration (already taken)", sid, notice))
	}
	return "Role \"" + notice + "\" not set on declaration: already held by " + who +
		". It transfers on handoff of that session; otherwise pick another once it " +
		fmt.Sprintf("becomes free: PATCH /api/v3/sessions/%d with {\"role\": \"…\"}.", sid)
}

func unsetRoles(a contract.WelcomeContext, ignored []apiv3.SessionIgnoredField, sid int64) []string {
	var lines []string
	for _, ig := range ignored {
		if ig.Field != "role" {
			continue
		}
		var holderSID int64
		var holderRole string
		hasHolder := ig.HeldBy != nil && ig.HeldBy.SessionID > 0
		if hasHolder {
			holderSID = ig.HeldBy.SessionID
			holderRole = ig.HeldBy.Role
		}
		lines = append(lines, formatUnsetRoleLine(a, sid, ig.Announced, holderRole, holderSID, hasHolder))
	}
	return lines
}
