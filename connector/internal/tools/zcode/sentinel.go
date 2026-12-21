package zcode

// The ZCode Protocol client over stdio (v2 after an expert review).
//
// The machine's sentinel talks to the engine (`zcode app-server --stdio --surface
// desktop`) in JSON-RPC, one line per object. This module is the reusable core:
// start the process (environment FILTERED through LaunchEnv, own process group
// through Setsid, error kept in bounded memory), call, receive the events, answer
// the callbacks:
//
//   - `session/requestRuntimePreferences`: the fixed answer of the test bench;
//   - `interaction/requestProviderRuntimeHeaders`: the vault key, RE-READ on each
//     callback — rotation is free; without a key, `headersApplied:false` and the
//     caller decides on the fallback;
//   - everything else: -32601.
//
// REAL form of the events (checked on the real engine, test bench log — v1 read an
// `event` key that does not exist):
//
// 	{"method":"session/event","params":{"type":"turn.completed",
// 	 "payload":{…},"sessionId":…,"turnId":…}}
//
// `type` and `payload` are FLAT in `params`. Events are NEVER lost (unbounded queue
// — a lost end of turn would leave the session "in a turn" forever).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Headers: where the execution key comes from (former form). Injected for tests; in
// production, reads the vault (never logged by the caller).
type Headers func() (string, error)

// ProviderAuth: the complete execution authentication of an
// `interaction/requestProviderRuntimeHeaders` callback — the callback params as
// input, the engine's `requestAuth` as output (strict form: apiKey, apiKeyId,
// accountScope), or an error: it answers headersApplied:false with its
// message, in a few words.
type ProviderAuth func(params authRequestParams) (authResponse, error)

// SentinelConfig: what is needed to start an engine.
type SentinelConfig struct {
	Binary      string
	Folder      string
	Builtin     string       // ZCODE_BUILTIN_PROVIDER_CONFIG_FILE
	Personal    string       // ZCODE_PERSONAL_PROVIDER_CONFIG_FILE
	Headers     Headers      // former form: a key, requestAuth.apiKey
	Auth        ProviderAuth // OAuth and plan key, with params
	Journal     func(string)
	CallTimeout time.Duration // 60 s by default
	// ErrorsFile: relay mode — the engine's standard error is read there from the
	// tail (the relay writes it there), instead of the pipe.
	ErrorsFile string
}

// Event: a `session/event` notification of the engine.
type Event struct {
	Type      string
	SessionID string
	Payload   json.RawMessage
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcEnvelope struct {
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

type rpcRequest struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params"`
}

type rpcResultMsg struct {
	ID     string `json:"id"`
	Result any    `json:"result"`
}

type rpcErrorMsg struct {
	ID    string   `json:"id"`
	Error rpcError `json:"error"`
}

// Client: the conversation with an engine — through pipes (Start) or through the
// detached relay that holds them for it (Plug).
type Client struct {
	cfg   SentinelConfig
	proc  *exec.Cmd
	stdin io.WriteCloser
	mu    sync.Mutex
	muW   sync.Mutex
	calls map[string]chan rpcEnvelope

	// unbounded event queue: nothing is thrown away (from an expert review — a lost end
	// of turn leaves the session "in a turn" forever).
	evMu     sync.Mutex
	evFile   []Event
	evReveil chan struct{}

	errMu     sync.Mutex
	errBounds []byte // the last ~16 KB of the engine's standard error

	pid int // kept at start: with Setsid, the pgid IS the pid

	// relay: true when the engine is reached through the socket of a detached relay;
	// killing cuts the relay (and its engine with it), errFile replaces the error
	// pipe.
	relay   bool
	kill    func()
	errFile string

	done   chan struct{}
	closed bool
}

const errSize = 16 * 1024

// PID: the engine process (to recognize the shell of its sessions by ancestry).
func (c *Client) PID() int { return c.pid }

// Detached: does this engine live through a relay outside the service group? A turn
// in flight survives a restart of the connector there — the update does not wait for
// it (it re-adopts it).
func (c *Client) Detached() bool { return c.relay }

// killGroup: SIGKILL to the whole group (engine + MCP + node_repl), idempotent.
// With Setsid the pgid IS the pid, kept at start: after Wait the process no longer
// exists (Getpgid would fail), the group may still have children (from an expert
// review).
func (c *Client) killGroup() {
	if c.pid == 0 {
		return
	}
	killGroupOf(c.pid)
	if c.proc.Process != nil {
		_ = c.proc.Process.Kill()
	}
}

// keepError: the engine's standard error, bounded in memory — that is where the
// 429 of the exhausted plan lives (it has to be read).
func (c *Client) keepError(r io.ReadCloser) {
	b := make([]byte, 4096)
	for {
		n, err := r.Read(b)
		if n > 0 {
			c.errMu.Lock()
			c.errBounds = append(c.errBounds, b[:n]...)
			if len(c.errBounds) > errSize {
				c.errBounds = c.errBounds[len(c.errBounds)-errSize:]
			}
			c.errMu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

// LastError: the end of the engine's standard error (bounded). In relay mode,
// it lives in a file the relay keeps bounded — only the tail is read.
func (c *Client) LastError() string {
	if c.errFile != "" {
		return queueFile(c.errFile, errSize)
	}
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return string(c.errBounds)
}

// read: the reading loop — responses, server requests, notifications.
func (c *Client) read(r *bufio.Reader) {
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			c.handle(line)
		}
		if err != nil {
			return
		}
	}
}

type sessionEventParams struct {
	SessionID string          `json:"sessionId"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	Event     json.RawMessage `json:"event"`
}

func (c *Client) handle(line []byte) {
	var d rpcEnvelope
	if json.Unmarshal(line, &d) != nil {
		return // rendering smudge: ignore
	}
	if len(d.Result) > 0 || len(d.Error) > 0 {
		c.resolve(d)
		return
	}
	if d.Method == "" {
		if d.ID != "" {
			c.resolve(d)
		}
		return
	}
	if d.ID != "" { // a request FROM the server
		c.reply(d.ID, d.Method, d.Params)
		return
	}
	if d.Method == "session/event" {
		var p sessionEventParams
		if json.Unmarshal(d.Params, &p) != nil {
			return
		}
		ev := Event{SessionID: p.SessionID}
		// Real form: type and payload FLAT in params. The "event" fallback covers a future
		// variant without breaking the driver.
		if p.Type != "" {
			ev.Type = p.Type
			ev.Payload = p.Payload
		} else if len(p.Event) > 0 && string(p.Event) != "null" {
			var nested struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(p.Event, &nested) != nil || nested.Type == "" {
				return
			}
			ev.Type = nested.Type
			ev.Payload = p.Event
		} else {
			return
		}
		c.evMu.Lock()
		c.evFile = append(c.evFile, ev)
		c.evMu.Unlock()
		select {
		case c.evReveil <- struct{}{}:
		default:
		}
	}
}

// Events: the event stream — the internal queue is unbounded, this channel
// catches up with everything without throwing any away.
func (c *Client) Events() <-chan Event {
	output := make(chan Event, 64)
	go func() {
		seen := 0
		for {
			c.evMu.Lock()
			if seen >= len(c.evFile) {
				c.evMu.Unlock()
				select {
				case <-c.evReveil:
					continue
				case <-c.done:
					c.evMu.Lock()
					remaining := append([]Event(nil), c.evFile[seen:]...)
					c.evMu.Unlock()
					for _, ev := range remaining {
						select {
						case output <- ev:
						case <-time.After(5 * time.Second):
						}
					}
					close(output)
					return
				}
			}
			ev := c.evFile[seen]
			seen++
			c.evMu.Unlock()
			select {
			case output <- ev:
			case <-c.done:
				return
			}
		}
	}()
	return output
}

// resolve: deliver a response to the waiting caller.
func (c *Client) resolve(d rpcEnvelope) {
	if d.ID == "" {
		return
	}
	c.mu.Lock()
	ch := c.calls[d.ID]
	delete(c.calls, d.ID)
	c.mu.Unlock()
	if ch != nil {
		ch <- d
	}
}

type runtimePreferencesResult struct {
	NativeSearchEnhancementsEnabled      bool   `json:"nativeSearchEnhancementsEnabled"`
	MemoryEnabled                        bool   `json:"memoryEnabled"`
	AskUserQuestionAutoResolutionEnabled bool   `json:"askUserQuestionAutoResolutionEnabled"`
	ModelContextBudgetStrategy           string `json:"modelContextBudgetStrategy"`
}

type providerHeadersResult struct {
	HeadersApplied bool          `json:"headersApplied"`
	ErrorMessage   string        `json:"errorMessage,omitempty"`
	RequestAuth    *authResponse `json:"requestAuth,omitempty"`
}

// reply: the engine's callbacks — preferences, execution headers, the rest.
func (c *Client) reply(id, method string, rawParams json.RawMessage) {
	switch method {
	case "session/requestRuntimePreferences":
		_ = c.write(rpcResultMsg{ID: id, Result: runtimePreferencesResult{
			NativeSearchEnhancementsEnabled:      false,
			MemoryEnabled:                        false,
			AskUserQuestionAutoResolutionEnabled: true,
			ModelContextBudgetStrategy:           "preflight-v1",
		}})
	case "interaction/requestProviderRuntimeHeaders":
		var params authRequestParams
		if len(rawParams) > 0 {
			_ = json.Unmarshal(rawParams, &params)
		}
		if c.cfg.Auth != nil {
			// the OAuth form (exchanged project token) or the plan key — re-read on EACH
			// callback, rotation stays free.
			auth, err := c.cfg.Auth(params)
			if err != nil || auth.APIKey == "" {
				_ = c.write(rpcResultMsg{ID: id, Result: providerHeadersResult{
					HeadersApplied: false,
					ErrorMessage:   "sentinel: authentication unavailable (" + errString(err) + ")",
				}})
				return
			}
			_ = c.write(rpcResultMsg{ID: id, Result: providerHeadersResult{
				HeadersApplied: true,
				RequestAuth:    &auth,
			}})
			return
		}
		if c.cfg.Headers == nil {
			_ = c.write(rpcResultMsg{ID: id, Result: providerHeadersResult{
				HeadersApplied: false,
				ErrorMessage:   "sentinel: key reader not wired",
			}})
			return
		}
		key, err := c.cfg.Headers() // re-read on EACH callback: free rotation
		if err != nil || key == "" {
			_ = c.write(rpcResultMsg{ID: id, Result: providerHeadersResult{
				HeadersApplied: false,
				ErrorMessage:   "sentinel: key unavailable (" + errString(err) + ")",
			}})
			return
		}
		_ = c.write(rpcResultMsg{ID: id, Result: providerHeadersResult{
			HeadersApplied: true,
			RequestAuth:    &authResponse{APIKey: key},
		}})
	default:
		_ = c.write(rpcErrorMsg{ID: id, Error: rpcError{
			Code: -32601, Message: "sentinel: not implemented"}})
	}
}

// Call: a request to the engine, response expected.
func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("sentinel: client closed")
	}
	var id string
	for i := 0; ; i++ {
		id = fmt.Sprintf("s%d-%d", time.Now().UnixNano(), i)
		if c.calls[id] == nil {
			break
		}
	}
	ch := make(chan rpcEnvelope, 1)
	c.calls[id] = ch
	c.mu.Unlock()
	if params == nil {
		params = struct{}{}
	}
	body := rpcRequest{ID: id, Method: method, Params: params}
	if err := c.write(body); err != nil {
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
		return nil, err
	}
	timeout := c.cfg.CallTimeout
	if dl, ok := ctx.Deadline(); ok {
		if rest := time.Until(dl); rest < timeout {
			timeout = rest
		}
	}
	select {
	case resp := <-ch:
		if errRaw := bytes.TrimSpace(resp.Error); len(errRaw) > 0 && string(errRaw) != "null" {
			var errObj struct {
				Message json.RawMessage `json:"message"`
			}
			if json.Unmarshal(errRaw, &errObj) == nil && len(errObj.Message) > 0 {
				var msg string
				if json.Unmarshal(errObj.Message, &msg) == nil {
					return nil, fmt.Errorf("sentinel: %s → %s", method, msg)
				}
				return nil, fmt.Errorf("sentinel: %s → %s", method, string(errObj.Message))
			}
			return nil, fmt.Errorf("sentinel: %s → %s", method, string(errRaw))
		}
		return resp.Result, nil
	case <-time.After(timeout):
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("sentinel: %s timed out after %s", method, timeout)
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	case <-c.done:
		return nil, fmt.Errorf("sentinel: engine exited during %s", method)
	}
}

// Alive: does the engine still answer?
func (c *Client) Alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// Close: stop of the WHOLE GROUP (the engine and its tools), SIGTERM then SIGKILL
// — never an orphan (from an expert review). In relay mode, closing the connection
// is not enough (the relay would keep the engine for a return): the cut goes to the
// relay, which takes its engine with it.
func (c *Client) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	_ = c.stdin.Close()
	if c.relay {
		if c.kill != nil {
			c.kill()
		}
		select {
		case <-c.done:
		case <-time.After(10 * time.Second): // cut refused: the dead socket will close the reads
		}
		return
	}
	// A child that inherits the pipes prevents the reads from ending (hence Wait, hence
	// fini): the group is killed BEFORE waiting, not only after.
	select {
	case <-c.done: // outputs drained, Wait done, group killed
		return
	case <-time.After(3 * time.Second):
		c.killGroup()
		<-c.done
	}
}

// queueFile: the end of the file, at most max bytes; absent: "".
func queueFile(path string, max int) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	off := int64(0)
	if max > 0 && st.Size() > int64(max) {
		off = st.Size() - int64(max)
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil && len(b) == 0 {
		return ""
	}
	return string(b)
}

func (c *Client) write(obj any) error {
	b, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	c.muW.Lock()
	defer c.muW.Unlock()
	_, err = c.stdin.Write(append(b, '\n'))
	return err
}

func errString(err error) string {
	if err == nil {
		return "no key"
	}
	return err.Error()
}
