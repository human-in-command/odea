package zcode

// Holding a conversation through the sentinel.
//
// A "held" conversation lives in an ENGINE (app-server) that the machine keeps open:
// its turns go through session/send, their ends arrive by event — no more throwaway
// process per message. The engine is shared per workspace; sessions are resumed there
// (resume) after a restart of the machine.
//
// THE ZCode mode (a deliberate decision: no more setting, holding everywhere).
//
// A FAILURE IS VISIBLE (a deliberate decision: no former mode kept "just in case"):
// the slightest break in the chain (engine dead, account push refused, turn failed)
// puts the messages back into the box, is logged — and for a spawn without a
// conversation, reported on the action — then retries THE HOLDING after the pause.
// Never a switch to another mode.
//
// THE AUTO RESUME: on a RESUMABLE failure — provider stream cut (the engine's
// "retryable"), engine gone in the middle of a turn — neither the conversation is
// closed nor its engine cut: when the pause expires (backoff 15 s → 1 min → 5 min),
// the wake-up restarts the engine (session/resume: the same conversation) and replays
// the undelivered messages — the promise of the log is kept. BOUNDED: beyond
// maxResumeAttempts resumes, or on a failure that does not want one (auth,
// configuration), the conversation is abandoned to the operator — its reason given to
// the deliverer through the polling, which detaches the session with it: the thread
// sees it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/machine"
	"odea/connector/internal/zcodevault"
)

// EngineHold: what the holding asks of an engine (the client satisfies it; tests
// build a fake).
type EngineHold interface {
	Call(ctx context.Context, method string, params any) (json.RawMessage, error)
	Events() <-chan Event
	LastError() string
	Close()
	Alive() bool
}

type sessionIDParams struct {
	SessionID string `json:"sessionId"`
}

type sessionModeParams struct {
	SessionID string `json:"sessionId"`
	Mode      string `json:"mode"`
}

type sessionWorkspace struct {
	WorkspaceKey  string `json:"workspaceKey"`
	WorkspacePath string `json:"workspacePath"`
}

type sessionCreateParams struct {
	Workspace sessionWorkspace `json:"workspace"`
	Mode      string           `json:"mode"`
}

type sessionCreateResult struct {
	Session struct {
		SessionID string `json:"sessionId"`
	} `json:"session"`
	Settings engineSettings `json:"settings"`
}

type sessionSubscribeParams struct {
	SessionID    string `json:"sessionId"`
	DeliveryKind string `json:"deliveryKind"`
}

type sessionSetModelParams struct {
	SessionID                  string                `json:"sessionId"`
	Model                      modelSelectionPayload `json:"model"`
	PersistAsWorkspaceLastUsed bool                  `json:"persistAsWorkspaceLastUsed"`
}

type sessionSetThoughtLevelParams struct {
	SessionID                  string `json:"sessionId"`
	ThoughtLevel               string `json:"thoughtLevel"`
	PersistAsWorkspaceLastUsed bool   `json:"persistAsWorkspaceLastUsed"`
}

// engineMaker: start an engine (injected for tests).
type engineMaker func(SentinelConfig) (EngineHold, error)

type heldEngine struct {
	m        EngineHold
	mu       sync.Mutex
	ends     map[string]chan string // session → end-of-turn channel ("ok", or "echec <payload>")
	detached bool                   // held by a relay outside the service group
}

// resolve: the end of a session's turn, delivered to its watcher — or nobody waits
// for it (the entry goes anyway: no more zombie).
func (mt *heldEngine) resolve(session, verdict string) {
	mt.mu.Lock()
	ch := mt.ends[session]
	delete(mt.ends, session)
	mt.mu.Unlock()
	if ch != nil {
		ch <- verdict
	}
}

// The holding lives on the ZCode tool.
type holding struct {
	mu       sync.Mutex
	byFolder map[string]*heldEngine
	build    engineMaker
	// offService: run a command outside the service group (a systemd scope; injected for
	// tests, nil: never a detached relay).
	offService func(cmd []string, unit string) []string
	// activeScopes: the active systemd scopes of a prefix (to report orphans at resume;
	// nil: never, as in tests).
	activeScopes func(prefix string) []machine.ActiveScope
	// scopes: the gestures on the scopes recorded on the conversations.
	scopes machine.Scopes
}

// startHold: (re)put a conversation into its engine. Returns the engine, or an
// error — the caller says it (holdFailure) and will retry.
func (z *ZCode) startHold(r *launchedConversation) (*heldEngine, string, error) {
	// a resume is audited like a launch: the same global MCP check.
	if r.Key != "" {
		if err := z.checkGlobalMCP(); err != nil {
			return nil, "mcp", err
		}
	}
	mt, err := z.engineOf(r.Folder)
	if err != nil {
		return nil, "moteur", err
	}
	z.noteEngineScope(r, mt)
	m := mt.m
	// the spawn mode (yolo by default) is set at creation AND at each resume. Without
	// it, ZCode creates the session in "build": each tool asks for an approval through
	// the interaction/requestPermission callback, which the sentinel cannot give
	// (-32601 -> "Permission request failed"). An adopted conversation without a known
	// mode (empty r.Mode) keeps its own.
	mode := r.Mode
	if r.Key != "" {
		if _, err := m.Call(context.Background(), "session/resume",
			sessionIDParams{SessionID: r.Key}); err != nil {
			return nil, "resume", err
		}
		if mode != "" {
			if _, err := m.Call(context.Background(), "session/setMode",
				sessionModeParams{SessionID: r.Key, Mode: mode}); err != nil {
				return nil, "mode", err
			}
		}
	} else {
		mode = ModeOf(mode)
		creation := sessionCreateParams{
			Workspace: sessionWorkspace{WorkspaceKey: r.Folder, WorkspacePath: r.Folder},
			Mode:      mode,
		}
		// the model requested at spawn, at creation ONLY — a resumed session keeps its own
		// (changing it during its life is another action). It no longer goes into
		// session/create — the engine requires a reasoning level there ("Reasoning level is
		// required", observed on a spawn) and loses the options —, but through
		// session/setModel right after, with its level (reasoning.go).
		rawResp, err := m.Call(context.Background(), "session/create", creation)
		if err != nil {
			return nil, "creation", err
		}
		var resp sessionCreateResult
		if json.Unmarshal(rawResp, &resp) != nil || resp.Session.SessionID == "" {
			return nil, "creation", errors.New("session without ID")
		}
		key := resp.Session.SessionID
		if err := z.setModel(m, key, resp.Settings, r.Model, r.Reasoning); err != nil {
			_, _ = m.Call(context.Background(), "session/close", sessionIDParams{SessionID: key})
			return nil, "model", err
		}
		z.lmu.Lock()
		r.Key = key
		z.lmu.Unlock()
	}
	if _, err := m.Call(context.Background(), "session/subscribe", sessionSubscribeParams{
		SessionID: r.Key, DeliveryKind: "desktop-continuous"}); err != nil {
		return nil, "abonnement", err
	}
	z.lmu.Lock()
	r.Hold = true
	z.persist()
	z.lmu.Unlock()
	z.journal("conversation %s held by sentinel (engine %s)", r.Key, r.Folder)
	return mt, "", nil
}

// setModel: the requested model and its reasoning level, on a session just created.
// Nothing requested: no call. `persistAsWorkspaceLastUsed` false: the choice of a
// spawn does not become that of the workspace.
func (z *ZCode) setModel(m EngineHold, key string, settings engineSettings, model, reasoning string) error {
	if model != "" {
		sel, fb, err := modelSelection(settings, model, reasoning)
		if err != nil {
			return err
		}
		if fb != nil {
			z.journal("conversation %s: reasoning level %q not offered by %s (allowed: %s) — falling back to %q (%s)",
				key, fb.Requested, model, strings.Join(fb.Allowed, ", "), fb.Chosen, fb.Reason)
		}
		_, err = m.Call(context.Background(), "session/setModel", sessionSetModelParams{
			SessionID: key, Model: sel, PersistAsWorkspaceLastUsed: false})
		return err
	}
	level, fb := levelOnly(settings, reasoning)
	if fb != nil {
		z.journal("conversation %s: reasoning level %q not offered by engine default model (allowed: %s) — falling back to %q (%s)",
			key, fb.Requested, strings.Join(fb.Allowed, ", "), fb.Chosen, fb.Reason)
	}
	if level != "" {
		return setLevel(m, key, level)
	}
	return nil
}

// setLevel: the reasoning level of an engine session, through
// session/setThoughtLevel — at creation (setModel) and on the fly (the level of a
// live session changes between two turns). The engine validates the level against
// the served model: its error goes up as is.
func setLevel(m EngineHold, key, level string) error {
	_, err := m.Call(context.Background(), "session/setThoughtLevel", sessionSetThoughtLevelParams{
		SessionID: key, ThoughtLevel: level, PersistAsWorkspaceLastUsed: false})
	return err
}

// engineOf: the engine of the workspace, started and pushed if it does not exist yet.
func (z *ZCode) engineOf(folder string) (*heldEngine, error) {
	z.holding.mu.Lock()
	defer z.holding.mu.Unlock()
	if z.holding.byFolder == nil {
		z.holding.byFolder = map[string]*heldEngine{}
	}
	if mt, ok := z.holding.byFolder[folder]; ok {
		if mt.m.Alive() {
			return mt, nil
		}
		// a dead engine serves nobody: it leaves the table (from a review — otherwise each
		// attempt goes through the corpse again).
		delete(z.holding.byFolder, folder)
	}
	fab := z.holding.build
	if fab == nil {
		fab = func(cfg SentinelConfig) (EngineHold, error) { return z.startEngine(cfg, folder) }
	}
	builtin, personal := computerBuiltin(), computerPersonal()
	// The completion of the OAuth vault — BEFORE the push, which judges "entitled" on
	// these entries. The providerId comes from the built-in (the catalog: the engine
	// only reads the keys named with IT). Idempotent: a restart with nothing to complete
	// rewrites nothing; only the NAMES go to the log.
	if writtenOnes, err := zcodevault.CompleteIdentity(defaultVault(), planProviderID(builtin)); err != nil {
		z.journal("ZCode vault: completion failed (%v)", err)
	} else if len(writtenOnes) > 0 {
		z.journal("ZCode vault: completed (%s) — backup next to vault", strings.Join(writtenOnes, ", "))
	}
	m, err := fab(SentinelConfig{
		Binary: z.Binary(), Folder: folder, Builtin: builtin, Personal: personal,
		Auth:    accountAuthentication, // plan key or OAuth, re-read on each callback
		Journal: func(s string) { z.journal("%s", s) }, CallTimeout: 45 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	// The account push, built — never replayed.
	p, err := BuildPush(builtin, defaultVault)
	if err == nil {
		_, err = m.Call(context.Background(), "provider/updateAccountConfig", p)
	}
	if err != nil {
		m.Close()
		return nil, fmt.Errorf("account push: %w", err)
	}
	mt := &heldEngine{m: m, ends: map[string]chan string{}}
	if d, ok := m.(interface{ Detached() bool }); ok {
		mt.detached = d.Detached()
	}
	z.holding.byFolder[folder] = mt
	go mt.follow()
	return mt, nil
}
