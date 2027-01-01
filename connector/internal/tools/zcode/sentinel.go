package zcode

// Events: type and payload are FLAT in params, as the real engine sends them.
// Events are never lost: the queue is unbounded, else a lost end of turn leaves the
// session "in a turn" forever.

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

// Injected for tests; production reads the vault, and the caller never logs it.
type Headers func() (string, error)

// Returns the strict requestAuth (apiKey, apiKeyId, accountScope), or an error whose
// few words go to the engine as headersApplied:false.
type ProviderAuth func(params authRequestParams) (authResponse, error)

type SentinelConfig struct {
	Binary      string
	Folder      string
	Builtin     string
	Personal    string
	Headers     Headers
	Auth        ProviderAuth
	Journal     func(string)
	CallTimeout time.Duration
	// Relay mode: stderr is read from this file's tail (the relay writes it there),
	// instead of the pipe.
	ErrorsFile string
}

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

type Client struct {
	cfg   SentinelConfig
	proc  *exec.Cmd
	stdin io.WriteCloser
	mu    sync.Mutex
	muW   sync.Mutex
	calls map[string]chan rpcEnvelope

	evMu   sync.Mutex
	evFile []Event
	evWake chan struct{}

	errMu     sync.Mutex
	errBounds []byte

	pid int

	// Relay mode: killing the engine cuts the relay (and the engine with it); errFile
	// replaces the error pipe.
	relay   bool
	kill    func()
	errFile string

	done   chan struct{}
	closed bool
}

const errSize = 16 * 1024

// The engine process, to recognize the shells of its sessions by ancestry.
func (c *Client) PID() int { return c.pid }

// Detached: a turn in flight survives a connector restart there, so an update does not
// wait for it (the new connector re-adopts it).
func (c *Client) Detached() bool { return c.relay }

// SIGKILL to the whole group, idempotent. The pgid is kept at start: after Wait the
// process no longer exists (Getpgid fails) while the group may still have children.
func (c *Client) killGroup() {
	if c.pid == 0 {
		return
	}
	killGroupOf(c.pid)
	if c.proc.Process != nil {
		_ = c.proc.Process.Kill()
	}
}

// Bounded in memory: the 429 of an exhausted plan is read from here.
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

// In relay mode the tail is read from the relay's bounded file instead.
func (c *Client) LastError() string {
	if c.errFile != "" {
		return queueFile(c.errFile, errSize)
	}
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return string(c.errBounds)
}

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
		return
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
	if d.ID != "" {
		c.reply(d.ID, d.Method, d.Params)
		return
	}
	if d.Method == "session/event" {
		var p sessionEventParams
		if json.Unmarshal(d.Params, &p) != nil {
			return
		}
		ev := Event{SessionID: p.SessionID}
		// The nested "event" form is a fallback, so a future variant does not break the driver.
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
		case c.evWake <- struct{}{}:
		default:
		}
	}
}

func (c *Client) Events() <-chan Event {
	output := make(chan Event, 64)
	go func() {
		seen := 0
		for {
			c.evMu.Lock()
			if seen >= len(c.evFile) {
				c.evMu.Unlock()
				select {
				case <-c.evWake:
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
			// Re-read on each callback: the key may rotate at any time.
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
		key, err := c.cfg.Headers()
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

func (c *Client) Alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// Stops the WHOLE GROUP (engine and its tools), never an orphan. In relay mode the cut
// goes to the relay, which takes its engine with it: closing the connection is not enough.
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
		case <-time.After(10 * time.Second):
		}
		return
	}
	// A child that inherits the pipes prevents the reads from ending (hence Wait, hence
	// fini): the group is killed BEFORE waiting, not only after.
	select {
	case <-c.done:
		return
	case <-time.After(3 * time.Second):
		c.killGroup()
		<-c.done
	}
}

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
