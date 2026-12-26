package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const acpCloseTimeout = 2 * time.Second

type acpSessionIDParams struct {
	SessionID string `json:"sessionId"`
}

func cancelACPSession(m acpEngine, sessionID string) {
	if m != nil && m.Alive() && sessionID != "" {
		_ = m.Notify("session/cancel", acpSessionIDParams{SessionID: sessionID})
	}
}

func closeACPSession(m acpEngine, sessionID string) {
	if m == nil || !m.Alive() || sessionID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), acpCloseTimeout)
	defer cancel()
	_, _ = m.Call(ctx, "session/close", acpSessionIDParams{SessionID: sessionID})
}

// -- ACP orchestration of a conversation --------------------------------------------------

func isUnknownACPSession(err error) bool {
	var er *acpRPCError
	if !errors.As(err, &er) {
		return false
	}
	m := strings.ToLower(er.Message)
	return strings.Contains(m, "failed to read session") || strings.Contains(m, "not found") || strings.Contains(m, "unknown session")
}

func (a *Agent) acpLock(key string) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acpLocks == nil {
		a.acpLocks = map[string]*sync.Mutex{}
	}
	m := a.acpLocks[key]
	if m == nil {
		m = &sync.Mutex{}
		a.acpLocks[key] = m
	}
	return m
}

// ensureACPEngine: returns the warm ACP server of `c` (and its active
// `sessionId`), or starts it, initializes it (`initialize` + `session/new` or
// `session/resume`, carrying the resolved project MCP servers) and sets the
// conversation's model on it (`session/set_model`). When `initialMCP` is nil
// (engine restart / resume), global MCP policy and `<folder>/.mcp.json` are
// re-checked and resolved fresh before starting `agy acp`.
// Held under the ACP lock of the key: never two concurrent starts for the same
// session.
type acpSetModelParams struct {
	SessionID string `json:"sessionId"`
	ModelID   string `json:"modelId"`
}

type acpInitializeParams struct {
	ProtocolVersion    int      `json:"protocolVersion"`
	ClientCapabilities struct{} `json:"clientCapabilities"`
}

type acpSessionResumeParams struct {
	SessionID  string            `json:"sessionId"`
	Cwd        string            `json:"cwd"`
	MCPServers []json.RawMessage `json:"mcpServers"`
}

type acpSessionNewParams struct {
	Cwd        string            `json:"cwd"`
	MCPServers []json.RawMessage `json:"mcpServers"`
}

type acpSessionResult struct {
	SessionID string `json:"sessionId"`
}

func (a *Agent) ensureACPEngine(c *conversation, bin, folder, role string, args []string, extraEnv map[string]string, initialMCP []json.RawMessage) (acpEngine, string, error) {
	mu := a.acpLock(c.Key)
	mu.Lock()
	defer mu.Unlock()

	a.mu.Lock()
	if c.Terminated {
		a.mu.Unlock()
		return nil, "", errors.New("conversation ended")
	}
	existing := c.acp
	conv := c.Conversation
	model := c.Model
	rel := c.ACPRelay
	a.mu.Unlock()

	if existing != nil && existing.Alive() && conv != "" {
		return a.reuseACPEngine(c, existing, conv, model, rel)
	}
	if existing != nil {
		existing.Close()
		a.forgetACPEngine(c, existing)
	}

	mcpServers, err := a.acpMCPServers(folder, initialMCP)
	if err != nil {
		return nil, "", err
	}

	m, newRel, err := a.startACPEngine(c, bin, folder, role, args, extraEnv)
	if err != nil {
		return nil, "", err
	}
	defer a.untrackRelayFiles(newRel)
	a.noteRelayScope(c, newRel)

	sessionID, err := a.openACPSession(c, m, conv, folder, mcpServers, model)
	if err != nil {
		m.Close()
		return nil, "", err
	}

	if err := a.registerACPEngine(c, m, newRel, sessionID, model); err != nil {
		closeACPSession(m, sessionID)
		m.Close()
		return nil, "", err
	}
	return m, sessionID, nil
}

// reuseACPEngine: the warm server is kept; only the model is moved when the relay
// placed another one.
func (a *Agent) reuseACPEngine(c *conversation, existing acpEngine, conv, model string, rel *persistedACPRelay) (acpEngine, string, error) {
	if rel == nil || rel.PlacedModel == model || model == "" {
		return existing, conv, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), acpCallTimeout)
	_, err := existing.Call(ctx, "session/set_model", acpSetModelParams{SessionID: conv, ModelID: model})
	cancel()
	if err != nil {
		closeACPSession(existing, conv)
		existing.Close()
		a.forgetACPEngine(c, existing)
		return nil, "", err
	}
	a.mu.Lock()
	if c.ACPRelay != nil {
		c.ACPRelay.PlacedModel = model
	}
	a.mu.Unlock()
	a.persist()
	return existing, conv, nil
}

// acpMCPServers: the MCP servers handed to the session; resolved fresh when the
// caller gave none.
func (a *Agent) acpMCPServers(folder string, initialMCP []json.RawMessage) ([]json.RawMessage, error) {
	mcpServers := initialMCP
	if mcpServers == nil {
		if err := a.checkGlobalMCP(); err != nil {
			return nil, err
		}
		var err error
		mcpServers, err = a.prepareACPMCP(folder)
		if err != nil {
			return nil, fmt.Errorf("project MCP in %s: %w", folder, err)
		}
	}
	if mcpServers == nil {
		mcpServers = []json.RawMessage{}
	}
	return mcpServers, nil
}

// startACPEngine: starts `agy acp` (through the test hook when set) with the
// conversation's Odea identity.
func (a *Agent) startACPEngine(c *conversation, bin, folder, role string, args []string, extraEnv map[string]string) (acpEngine, *persistedACPRelay, error) {
	a.mu.Lock()
	idSnap := *c
	a.mu.Unlock()
	sup := a.identity(&idSnap)
	cfg := acpConfig{
		Key:    c.Key,
		Binary: bin,
		Args:   args,
		Folder: folder,
		Env:    a.environment(extraEnv, role, sup),
		OnUsage: func(used int64) {
			a.noteACPContext(c, used)
		},
		Clock: a.clock,
	}
	if a.buildACP != nil {
		m, err := a.buildACP(cfg)
		return m, nil, err
	}
	return a.startRealACP(cfg)
}

// callACP: one JSON-RPC call under the standard timeout.
func callACP(m acpEngine, method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), acpCallTimeout)
	defer cancel()
	return m.Call(ctx, method, params)
}

// openACPSession: initializes the server, then resumes the recorded session (or
// opens a new one) and sets the conversation's model. Returns the active sessionId.
func (a *Agent) openACPSession(c *conversation, m acpEngine, conv, folder string, mcpServers []json.RawMessage, model string) (string, error) {
	if _, err := callACP(m, "initialize", acpInitializeParams{ProtocolVersion: 1}); err != nil {
		return "", fmt.Errorf("initialize acp : %w", err)
	}

	var sessionID string
	var err error
	if conv != "" {
		sessionID, err = a.resumeACPSession(c, m, conv, folder, mcpServers)
	} else {
		sessionID, err = a.newACPSession(c, m, folder, mcpServers)
	}
	if err != nil {
		return "", err
	}

	if model != "" {
		if _, err := callACP(m, "session/set_model", acpSetModelParams{SessionID: sessionID, ModelID: model}); err != nil {
			closeACPSession(m, sessionID)
			return "", fmt.Errorf("session/set_model %s : %w", model, err)
		}
	}
	return sessionID, nil
}

func (a *Agent) resumeACPSession(c *conversation, m acpEngine, sessionID, folder string, mcpServers []json.RawMessage) (string, error) {
	rawR, errR := callACP(m, "session/resume", acpSessionResumeParams{
		SessionID: sessionID, Cwd: folder, MCPServers: mcpServers,
	})
	if errR == nil {
		var resp acpSessionResult
		_ = json.Unmarshal(rawR, &resp)
		if ConversationRe.MatchString(resp.SessionID) {
			if resp.SessionID != sessionID {
				a.linkAfterResume(c, sessionID, resp.SessionID)
			}
			sessionID = resp.SessionID
		}
		return sessionID, nil
	}
	if !isUnknownACPSession(errR) {
		return "", fmt.Errorf("session/resume %s : %w", sessionID, errR)
	}
	// As under agy -p: if agy's local database no longer knows the conversation,
	// open a new session and log it.
	rawN, errN := callACP(m, "session/new", acpSessionNewParams{Cwd: folder, MCPServers: mcpServers})
	if errN != nil {
		return "", fmt.Errorf("session/new after missing resume: %w", errN)
	}
	var repN acpSessionResult
	_ = json.Unmarshal(rawN, &repN)
	if !ConversationRe.MatchString(repN.SessionID) {
		return "", errors.New("acp session/new without readable sessionId")
	}
	a.linkAfterResume(c, sessionID, repN.SessionID)
	return repN.SessionID, nil
}

func (a *Agent) newACPSession(c *conversation, m acpEngine, folder string, mcpServers []json.RawMessage) (string, error) {
	rawN, errN := callACP(m, "session/new", acpSessionNewParams{Cwd: folder, MCPServers: mcpServers})
	if errN != nil {
		return "", fmt.Errorf("session/new acp : %w", errN)
	}
	var resp acpSessionResult
	_ = json.Unmarshal(rawN, &resp)
	if !ConversationRe.MatchString(resp.SessionID) {
		return "", errors.New("acp session/new without readable sessionId")
	}
	a.attach(c, resp.SessionID, "session/new acp")
	return resp.SessionID, nil
}

// registerACPEngine: records the started server (and its relay, with the turn in
// flight if any) on the conversation.
func (a *Agent) registerACPEngine(c *conversation, m acpEngine, newRel *persistedACPRelay, sessionID, model string) error {
	a.mu.Lock()
	if c.Terminated {
		a.mu.Unlock()
		return errors.New("conversation ended during acp startup")
	}
	c.acp = m
	c.evictedACP = nil
	if newRel != nil {
		newRel.ACPSession = sessionID
		newRel.PlacedModel = model
		if c.inACPTurn && c.promptIDACP > 0 {
			sa := c.acpStepBefore
			newRel.InFlightTurn = true
			newRel.First = c.awaitsFirst
			newRel.PromptID = c.promptIDACP
			newRel.StepBefore = &sa
			newRel.InFlightMessages = append([]string(nil), c.acpMessages...)
		}
		c.ACPRelay = newRel
	}
	a.mu.Unlock()
	a.persist()
	return nil
}

func (a *Agent) forgetACPEngine(c *conversation, m acpEngine) {
	a.mu.Lock()
	changed := c.acp == m
	if changed {
		c.acp = nil
		c.ACPRelay = nil
	}
	if c.evictedACP == m {
		c.evictedACP = nil
	}
	a.mu.Unlock()
	if changed {
		a.persist()
	}
}

func (a *Agent) isEvictedACPTurn(c *conversation, m acpEngine, promptID int64) bool {
	if c == nil || m == nil {
		return false
	}
	a.mu.Lock()
	same := c.acp == m || c.evictedACP == m
	notStalled := promptID == 0 || c.stalledPromptID != promptID
	a.mu.Unlock()
	return same && notStalled && a.liveACPRelay(c)
}

// liveACPRelay: true if and only if the conversation is held by a detached
// relay whose relay process AND `agy acp` engine are still alive (the case of an
// in-place restart where the new connector has just evicted our socket).
func (a *Agent) liveACPRelay(c *conversation) bool {
	if c == nil {
		return false
	}
	a.mu.Lock()
	rel := c.ACPRelay
	a.mu.Unlock()
	if rel == nil || rel.PID <= 0 || rel.EnginePID <= 0 {
		return false
	}
	return a.alive(rel.PID, rel.Start) && a.alive(rel.EnginePID, rel.EngineStart)
}

// forgetACPEngineIfDead: after an observed closing of the ACP stream
// (`!m.Alive()`), detaches `m` in memory, but only purges `c.ACPRelay` on disk
// if the relay or its engine is really dead (prevents a former connector evicted
// by an update from overwriting the new one's `gemini_agy.json`).
func (a *Agent) forgetACPEngineIfDead(c *conversation, m acpEngine) {
	if a.liveACPRelay(c) {
		a.mu.Lock()
		if c.acp == m {
			c.acp = nil
			c.evictedACP = m
		}
		a.mu.Unlock()
		return
	}
	a.forgetACPEngine(c, m)
}

func (a *Agent) closeACPEngineOf(c *conversation) bool {
	a.mu.Lock()
	m := c.acp
	rel := c.ACPRelay
	conv := c.Conversation
	inFlight := c.inACPTurn || (rel != nil && rel.InFlightTurn)
	c.acp = nil
	c.evictedACP = nil
	c.inACPTurn = false
	c.promptIDACP = 0
	c.acpStepBefore = -1
	c.turnStepBefore = -1
	c.acpMessages = nil
	c.ACPRelay = nil
	a.mu.Unlock()
	a.persist()
	if m != nil {
		if inFlight {
			cancelACPSession(m, conv)
		}
		closeACPSession(m, conv)
		m.Close()
		return inFlight || true
	}
	if rel != nil {
		wasAlive := a.alive(rel.PID, rel.Start) || a.alive(rel.EnginePID, rel.EngineStart)
		a.cutACPRelay(rel)
		return wasAlive
	}
	return false
}
