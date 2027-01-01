package zcode

// Holding: a conversation lives in an engine (app-server) that the machine keeps open; its turns go through session/send.
// A failure keeps the messages in the box and is retried on the holding, never switched to another mode.
// A resumable failure (stream cut, engine gone mid-turn) restarts the engine (session/resume), bounded; then the conversation is abandoned to the operator.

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

type engineMaker func(SentinelConfig) (EngineHold, error)

type heldEngine struct {
	m        EngineHold
	mu       sync.Mutex
	ends     map[string]chan string
	detached bool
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

type holding struct {
	mu       sync.Mutex
	byFolder map[string]*heldEngine
	build    engineMaker
	// offService: run a command outside the service group (a systemd scope; injected for
	// tests, nil: never a detached relay).
	offService func(cmd []string, unit string) []string
	scopes     machine.Scopes
}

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
	// The spawn mode (yolo) is set at creation AND at each resume: without it ZCode uses 'build', whose tool approvals
	// the sentinel cannot answer (-32601). An adopted conversation without a known mode keeps its own.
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
		// The requested model is set at creation ONLY, through session/setModel right after session/create with its level:
		// session/create requires a reasoning level ('Reasoning level is required') and loses the options. A resumed session keeps its own.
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
	r.refusal, r.refusals = "", 0
	z.persist()
	z.lmu.Unlock()
	z.journal("conversation %s held by sentinel (engine %s)", r.Key, r.Folder)
	return mt, "", nil
}

// A spawn's model choice does not become the workspace's last used model (`persistAsWorkspaceLastUsed` false).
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

// The engine validates the level against the served model: its error goes up as is.
func setLevel(m EngineHold, key, level string) error {
	_, err := m.Call(context.Background(), "session/setThoughtLevel", sessionSetThoughtLevelParams{
		SessionID: key, ThoughtLevel: level, PersistAsWorkspaceLastUsed: false})
	return err
}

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
		// A dead engine leaves the table: otherwise each attempt goes through the corpse again.
		delete(z.holding.byFolder, folder)
	}
	fab := z.holding.build
	if fab == nil {
		fab = func(cfg SentinelConfig) (EngineHold, error) { return z.startEngine(cfg, folder) }
	}
	builtin, personal := computerBuiltin(), computerPersonal()
	// The OAuth vault is completed BEFORE the push, which judges 'entitled' on these entries. The providerId comes from
	// the built-in: the engine only reads the keys named with it. Idempotent; only the names go to the log.
	if writtenOnes, err := zcodevault.CompleteIdentity(defaultVault(), planProviderID(builtin)); err != nil {
		z.journal("ZCode vault: completion failed (%v)", err)
	} else if len(writtenOnes) > 0 {
		z.journal("ZCode vault: completed (%s) — backup next to vault", strings.Join(writtenOnes, ", "))
	}
	m, err := fab(SentinelConfig{
		Binary: z.Binary(), Folder: folder, Builtin: builtin, Personal: personal,
		Auth:    accountAuthentication,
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
