package gemini

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	acpRunawayNoToolBytes = 64 << 10
	acpRunawayTailBytes   = 512
)

type acpPromptWait struct {
	ch          chan acpPromptResponse
	sessionID   string
	onInput     func()
	seenEntry   bool
	text        strings.Builder
	streamBytes int
	tail        string
	sawDone     bool
	cancelSent  bool
}

// acpClient: the real implementation of acpEngine over a reader/writer pair
// (direct pipes of a child process, or the Unix socket of a detached relay).
type acpClient struct {
	stdin   io.WriteCloser
	muW     sync.Mutex
	mu      sync.Mutex
	seq     atomic.Int64
	calls   map[int64]chan acpRPCResponse
	prompts map[int64]*acpPromptWait

	ctxUsed      int64
	ctxAt        string
	lastProgress time.Time
	clock        func() time.Time

	onUsage   func(int64)
	errMu     sync.Mutex
	errBounds []byte
	errFile   string

	detached  bool
	enginePID int
	shut      func()
	done      chan struct{}
	closed    bool
}

type acpRPCResponse struct {
	res json.RawMessage
	err error
}

type acpRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type acpRPCNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type acpPromptPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type acpPromptParams struct {
	SessionID string          `json:"sessionId"`
	Prompt    []acpPromptPart `json:"prompt"`
}

type acpRPCErrorReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   acpRPCError     `json:"error"`
}

type acpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *acpRPCError) Error() string {
	return fmt.Sprintf("acp (%d) : %s", e.Code, e.Message)
}

// newACPClientFromStream: builds a acpClient over any stream (used in
// production on pipes/socket, and in unit tests on io.Pipe). If `startReading`
// is false, the caller can register a re-adopted prompt (`WatchAdoptedPrompt`)
// before calling `launchReading(lecteur)` so as to miss nothing of the buffer the
// relay replays.
func newACPClientFromStream(reader *bufio.Reader, stdin io.WriteCloser, cfg acpConfig, detached bool,
	errFile string, shut func(), startReading bool) *acpClient {
	c := &acpClient{
		stdin:    stdin,
		calls:    map[int64]chan acpRPCResponse{},
		prompts:  map[int64]*acpPromptWait{},
		onUsage:  cfg.OnUsage,
		clock:    cfg.Clock,
		errFile:  errFile,
		detached: detached,
		shut:     shut,
		done:     make(chan struct{}),
	}
	c.seq.Store(100)
	if startReading {
		c.launchReading(reader, nil)
	}
	return c
}

func (c *acpClient) launchReading(reader *bufio.Reader, afterRead func()) {
	go func() {
		c.readLoop(reader)
		if afterRead != nil {
			afterRead()
		}
		close(c.done)
		c.closeAllPending(errors.New("acp connection closed"))
	}()
}

func (c *acpClient) nextID() int64 {
	id := nextPromptID()
	advanceSeq(&c.seq, id)
	return id
}

func (c *acpClient) writeJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.muW.Lock()
	defer c.muW.Unlock()
	_, err = c.stdin.Write(b)
	return err
}

func (c *acpClient) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if !c.Alive() {
		return nil, errors.New("acp server stopped")
	}
	id := c.nextID()
	ch := make(chan acpRPCResponse, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("acp server closed")
	}
	c.calls[id] = ch
	c.mu.Unlock()

	if params == nil {
		params = struct{}{}
	}
	if err := c.writeJSON(acpRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}); err != nil {
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
		return nil, err
	}

	select {
	case r := <-ch:
		return r.res, r.err
	case <-c.done:
		return nil, c.enrichError(errors.New("acp server exited during " + method))
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s : %w", method, ctx.Err())
	}
}

func (c *acpClient) Notify(method string, params any) error {
	if !c.Alive() {
		return errors.New("acp server stopped")
	}
	if params == nil {
		params = struct{}{}
	}
	return c.writeJSON(acpRPCNotification{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	})
}

func (c *acpClient) Prompt(id int64, sessionID, text string, onInput func()) (<-chan acpPromptResponse, error) {
	if !c.Alive() {
		return nil, errors.New("acp server stopped")
	}
	if id <= 0 {
		id = c.nextID()
	} else {
		advancePromptID(id)
		advanceSeq(&c.seq, id)
	}
	ch := make(chan acpPromptResponse, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("acp server closed")
	}
	c.prompts[id] = &acpPromptWait{ch: ch, sessionID: sessionID, onInput: onInput}
	c.mu.Unlock()

	req := acpRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  "session/prompt",
		Params: acpPromptParams{
			SessionID: sessionID,
			Prompt:    []acpPromptPart{{Type: "text", Text: text}},
		},
	}
	if err := c.writeJSON(req); err != nil {
		c.mu.Lock()
		delete(c.prompts, id)
		c.mu.Unlock()
		return nil, err
	}
	return ch, nil
}

func (c *acpClient) WatchAdoptedPrompt(id int64, onInput func()) <-chan acpPromptResponse {
	advancePromptID(id)
	advanceSeq(&c.seq, id)
	ch := make(chan acpPromptResponse, 1)
	c.mu.Lock()
	c.prompts[id] = &acpPromptWait{ch: ch, onInput: onInput}
	c.mu.Unlock()
	return ch
}

func (c *acpClient) readLoop(r *bufio.Reader) {
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			c.handleLine(line)
		}
		if err != nil {
			return
		}
	}
}

func (c *acpClient) handleLine(raw []byte) {
	s := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(s, "{") {
		return
	}
	var msg struct {
		ID     *json.RawMessage `json:"id"`
		Method string           `json:"method"`
		Params json.RawMessage  `json:"params"`
		Result json.RawMessage  `json:"result"`
		Error  *acpRPCError     `json:"error"`
	}
	if json.Unmarshal([]byte(s), &msg) != nil {
		return
	}
	// Server-to-client callback (method != "" and id != nil): answer -32601 cleanly
	// so as never to block the ACP server.
	if msg.Method != "" && msg.ID != nil {
		_ = c.writeJSON(acpRPCErrorReply{
			JSONRPC: "2.0",
			ID:      *msg.ID,
			Error:   acpRPCError{Code: -32601, Message: "Method not found"},
		})
		return
	}
	// `session/update` notification.
	if msg.Method == "session/update" {
		c.handleUpdate(msg.Params)
		return
	}
	if msg.ID == nil {
		return
	}
	var id int64
	if json.Unmarshal(*msg.ID, &id) != nil {
		return
	}
	c.mu.Lock()
	callCh := c.calls[id]
	if callCh != nil {
		delete(c.calls, id)
	}
	promptWaiting := c.prompts[id]
	if promptWaiting != nil {
		delete(c.prompts, id)
	}
	c.mu.Unlock()

	if callCh != nil {
		if msg.Error != nil {
			callCh <- acpRPCResponse{err: msg.Error}
			return
		}
		res := msg.Result
		if len(res) == 0 || string(res) == "null" {
			res = json.RawMessage("{}")
		}
		callCh <- acpRPCResponse{res: res}
		return
	}
	if promptWaiting != nil {
		if msg.Error != nil {
			promptWaiting.ch <- acpPromptResponse{Err: msg.Error}
			return
		}
		if promptWaiting.onInput != nil && !promptWaiting.seenEntry {
			promptWaiting.seenEntry = true
			promptWaiting.onInput()
		}
		var rp struct {
			StopReason string          `json:"stopReason"`
			Usage      *acpPromptUsage `json:"usage"`
		}
		_ = json.Unmarshal(msg.Result, &rp)
		promptWaiting.ch <- acpPromptResponse{
			StopReason: rp.StopReason,
			Text:       strings.TrimSpace(promptWaiting.text.String()),
			Usage:      rp.Usage,
		}
	}
}

// acpUpdate: the part of a `session/update` notification the connector reads.
type acpUpdate struct {
	SessionUpdate string `json:"sessionUpdate"`
	Used          *int64 `json:"used"`
	Content       *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// usageKnown: a `usage_update` carrying a positive context fill.
func (u *acpUpdate) usageKnown() bool {
	return u.SessionUpdate == "usage_update" && u.Used != nil && *u.Used > 0
}

// showsActivity: the kinds of update that prove an in-flight prompt is running.
func (u *acpUpdate) showsActivity() bool {
	switch u.SessionUpdate {
	case "usage_update", "agent_message_chunk", "agent_thought_chunk", "user_message_chunk", "tool_call", "tool_call_update":
		return true
	}
	return false
}

func (c *acpClient) now() time.Time {
	if c.clock != nil {
		return c.clock()
	}
	return time.Now()
}

func (c *acpClient) handleUpdate(raw json.RawMessage) {
	var p struct {
		SessionID string    `json:"sessionId"`
		Update    acpUpdate `json:"update"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	if p.Update.usageKnown() {
		used := *p.Update.Used
		at := c.now().UTC().Format("2006-01-02T15:04:05.000000Z")
		c.mu.Lock()
		c.ctxUsed, c.ctxAt = used, at
		c.mu.Unlock()
		if c.onUsage != nil {
			c.onUsage(used)
		}
	}
	if p.Update.showsActivity() {
		now := c.now()
		c.mu.Lock()
		c.lastProgress = now
		c.mu.Unlock()
		if callback := c.feedLatestPrompt(&p.Update); callback != nil {
			callback()
		}
		if cancelSID := c.detectRunaway(&p.Update, p.SessionID); cancelSID != "" {
			go func() { _ = c.Notify("session/cancel", acpSessionIDParams{SessionID: cancelSID}) }()
		}
	}
}

// feedLatestPrompt: hands the update to the current prompt (highest id) and returns
// the input callback to fire if this is its first sign of activity.
func (c *acpClient) feedLatestPrompt(u *acpUpdate) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	var maxID int64
	var att *acpPromptWait
	for id, cand := range c.prompts {
		if att == nil || id > maxID {
			maxID, att = id, cand
		}
	}
	if att == nil {
		return nil
	}
	if u.SessionUpdate == "agent_message_chunk" && u.Content != nil && u.Content.Text != "" &&
		att.text.Len() < acpSummaryText {
		rest := acpSummaryText - att.text.Len()
		txt := u.Content.Text
		if len(txt) > rest {
			txt = txt[:rest]
		}
		att.text.WriteString(txt)
	}
	// #2548 + #2650: usage_update never proves prompt entry; while steering an
	// open prompt (len > 1), require user_message_chunk. Probed on agy 1.6.4:
	// session/prompt emits no user_message_chunk or early JSON-RPC ack (only
	// turn-1 setup updates that also fire on error), so the truthful ACP floor
	// is the first non-usage_update model/tool update.
	if att.onInput != nil && !att.seenEntry && u.SessionUpdate != "usage_update" &&
		(len(c.prompts) == 1 || u.SessionUpdate == "user_message_chunk") {
		att.seenEntry = true
		return att.onInput
	}
	return nil
}

func (c *acpClient) detectRunaway(u *acpUpdate, notifSessionID string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var maxID int64
	var att *acpPromptWait
	for id, cand := range c.prompts {
		if att == nil || id > maxID {
			maxID, att = id, cand
		}
	}
	if att == nil || att.cancelSent {
		return ""
	}
	if u.SessionUpdate == "tool_call" || u.SessionUpdate == "tool_call_update" {
		att.streamBytes = 0
		att.sawDone = false
		att.tail = ""
		return ""
	}
	if (u.SessionUpdate != "agent_message_chunk" && u.SessionUpdate != "agent_thought_chunk") ||
		u.Content == nil || u.Content.Text == "" {
		return ""
	}
	att.streamBytes += len(u.Content.Text)
	att.tail += u.Content.Text
	if len(att.tail) > acpRunawayTailBytes {
		att.tail = att.tail[len(att.tail)-acpRunawayTailBytes:]
	}
	if strings.Contains(att.tail, "Done.") {
		att.sawDone = true
	}
	hallucinatedEOS := att.sawDone &&
		(strings.Contains(att.tail, "<USER_REQUEST>") || strings.Contains(att.tail, "<SYSTEM_MESSAGE>"))
	if !hallucinatedEOS && att.streamBytes < acpRunawayNoToolBytes {
		return ""
	}
	sid := att.sessionID
	if sid == "" {
		sid = notifSessionID
	}
	if sid == "" {
		return ""
	}
	att.cancelSent = true
	return sid
}

func (c *acpClient) closeAllPending(baseErr error) {
	err := c.enrichError(baseErr)
	c.mu.Lock()
	calls := c.calls
	prompts := c.prompts
	c.calls = map[int64]chan acpRPCResponse{}
	c.prompts = map[int64]*acpPromptWait{}
	c.mu.Unlock()
	for _, ch := range calls {
		ch <- acpRPCResponse{err: err}
	}
	for _, att := range prompts {
		att.ch <- acpPromptResponse{Err: err}
	}
}

func (c *acpClient) enrichError(err error) error {
	if d := c.LastError(); d != "" {
		return withErrors(err, d)
	}
	return err
}

func (c *acpClient) keepError(r io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			c.errMu.Lock()
			c.errBounds = append(c.errBounds, buf[:n]...)
			if len(c.errBounds) > errACPSize {
				c.errBounds = append([]byte(nil), c.errBounds[len(c.errBounds)-errACPSize:]...)
			}
			c.errMu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (c *acpClient) LastContext() (int64, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ctxUsed, c.ctxAt
}

func (c *acpClient) LastProgress() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastProgress
}

func (c *acpClient) LastError() string {
	if c.errFile != "" {
		return readQueue(c.errFile, errACPSize)
	}
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return string(c.errBounds)
}

func (c *acpClient) Alive() bool {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *acpClient) Detached() bool { return c.detached }

func (c *acpClient) EnginePID() int { return c.enginePID }

func (c *acpClient) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	fn := c.shut
	c.mu.Unlock()
	_ = c.stdin.Close()
	if fn != nil {
		fn()
	}
	c.closeAllPending(errors.New("acp connection closed"))
}
