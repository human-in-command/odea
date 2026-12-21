package connector

// The long "permission" command of the local socket. A tool's hook shim
// (Claude Code: the PermissionRequest hook) passes there the permission the
// tool is waiting for; the service declares it to Odea (`PUT
// /api/v3/connector/permissions`), waits for the human's answer (`GET …/answer`, in
// slices of 25 s) until the deadline, and returns it to the hook shim. It
// never decides: without an answer from the human, it returns a response
// without `decision`.
//
// Closings: the hook shim gone before the answer (killed by Claude Code
// because the terminal answered) → `DELETE … reason=answered_elsewhere`; the
// deadline → `reason=expired`. Turned off on the Odea side (403
// `permission_answers_disabled`): the hook shim hands back control at once,
// and the service does not ask again before a minute.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// Settings of the wait.
const (
	PermissionDecided    = 25 * time.Second // Odea's long wait, at most
	cutPermissionTTL     = time.Minute      // turned off: we do not ask again before
	permissionRetry      = 2 * time.Second  // silent Odea: we retry until the deadline
	permissionPUTTimeout = 15 * time.Second
	// PermissionSignal: the name of the long command.
	PermissionSignal = "permission"
)

// PermissionSignalPayload holds the signal fields passed by a hook shim for a permission wait.
type PermissionSignalPayload struct {
	RequestID      json.RawMessage `json:"request_id"`
	Tool           json.RawMessage `json:"tool"`
	ToolName       json.RawMessage `json:"tool_name"`
	Input          json.RawMessage `json:"input"`
	InputTruncated json.RawMessage `json:"input_truncated"`
	InputSHA256    json.RawMessage `json:"input_sha256"`
	Options        json.RawMessage `json:"options"`
	Since          json.RawMessage `json:"since"`
	ExpiresOn      json.RawMessage `json:"expires_on"`
}

// PermissionRequest is the typed request payload received from local.Server.LongSlots.
type PermissionRequest struct {
	Signal *PermissionSignalPayload `json:"signal"`
}

// PermissionAnswerFields holds the answer fields forwarded to the hook shim.
type PermissionAnswerFields struct {
	Decision    any
	Reason      any
	InputSHA256 any
	State       any
}

// PermissionReply is the typed response returned to the local socket hook shim.
type PermissionReply struct {
	Protocol    int    `json:"v"`
	Code        int    `json:"code"`
	Output      string `json:"output"`
	Notes       []any  `json:"notes"`
	Decision    any    `json:"decision,omitempty"`
	Reason      any    `json:"reason,omitempty"`
	InputSHA256 any    `json:"input_sha256,omitempty"`
	State       any    `json:"state,omitempty"`
}

type permissionPutBody struct {
	SessionID      int64           `json:"session_id"`
	RequestID      string          `json:"request_id"`
	Type           string          `json:"type"`
	Tool           json.RawMessage `json:"tool"`
	Input          json.RawMessage `json:"input"`
	InputTruncated bool            `json:"input_truncated"`
	InputSHA256    json.RawMessage `json:"input_sha256"`
	Options        json.RawMessage `json:"options"`
	Since          json.RawMessage `json:"since"`
	ExpiresOn      json.RawMessage `json:"expires_on"`
}

// Permissions: the state of the long "permission" command.
type Permissions struct {
	// Call: a call to Odea with the machine's token.
	Call func(method, path string, body any, timeout time.Duration) (any, error)
	// CallRaw: like Call, also returning the raw HTTP response bytes.
	CallRaw func(method, path string, body any, timeout time.Duration) ([]byte, any, error)
	// Identifier: the Odea session (number, agent type) of process `pid`
	// (ancestry is authoritative, as for any `odea` command).
	Identifier func(pid int, aPID bool) (int64, string, error)
	Journal    func(string)
	Clock      func() time.Time
	Protocol   int

	mu        sync.Mutex
	truncated time.Time // until when Odea said the answer is turned off
}

func (p *Permissions) now() time.Time {
	if p.Clock != nil {
		return p.Clock()
	}
	return time.Now()
}

func (p *Permissions) journal(l string) {
	if p.Journal != nil {
		p.Journal(l)
	}
}

func (p *Permissions) rep(ans *PermissionAnswerFields) *PermissionReply {
	out := &PermissionReply{
		Protocol: p.Protocol,
		Code:     0,
		Output:   "",
		Notes:    []any{},
	}
	if ans != nil {
		out.Decision = ans.Decision
		out.Reason = ans.Reason
		out.InputSHA256 = ans.InputSHA256
		out.State = ans.State
	}
	return out
}

func refusalCode(err error) (int, string) {
	var rf *api.Refusal
	if errors.As(err, &rf) {
		return rf.Code, rf.ErrorName
	}
	return 0, ""
}

func (p *Permissions) callRaw(method, path string, body any, timeout time.Duration) ([]byte, any, error) {
	if p.CallRaw != nil {
		return p.CallRaw(method, path, body, timeout)
	}
	if p.Call != nil {
		v, err := p.Call(method, path, body, timeout)
		return nil, v, err
	}
	return nil, nil, fmt.Errorf("permissions call handler is nil")
}

func decodePutPermissionResponse(raw []byte) (apiv3.PutPermissionResponse, bool) {
	if len(raw) == 0 {
		return apiv3.PutPermissionResponse{}, false
	}
	var resp apiv3.PutPermissionResponse
	if json.Unmarshal(raw, &resp) != nil || resp.RequestID == "" {
		return apiv3.PutPermissionResponse{}, false
	}
	return resp, true
}

func decodePermissionAnswerResponse(raw []byte, rep any) (apiv3.PermissionRequestState, *PermissionAnswerFields) {
	payload := marshalRawFallback(raw, rep)
	if len(payload) == 0 {
		return "", nil
	}
	var resp apiv3.PermissionAnswerResponse
	if json.Unmarshal(payload, &resp) == nil && resp.State != "" {
		ans := &PermissionAnswerFields{State: string(resp.State)}
		if resp.Decision != nil {
			ans.Decision = string(*resp.Decision)
		}
		if resp.Reason != nil {
			ans.Reason = *resp.Reason
		}
		if resp.InputSHA256 != nil {
			ans.InputSHA256 = *resp.InputSHA256
		}
		return resp.State, ans
	}
	var rawAns struct {
		State       json.RawMessage `json:"state"`
		Decision    json.RawMessage `json:"decision"`
		Reason      json.RawMessage `json:"reason"`
		InputSHA256 json.RawMessage `json:"input_sha256"`
	}
	if json.Unmarshal(payload, &rawAns) != nil {
		return "", nil
	}
	ans := &PermissionAnswerFields{
		Decision:    rawAny(rawAns.Decision),
		Reason:      rawAny(rawAns.Reason),
		InputSHA256: rawAny(rawAns.InputSHA256),
	}
	var st apiv3.PermissionRequestState
	if s := rawStrOrEmpty(rawAns.State); s != "" {
		st = apiv3.PermissionRequestState(s)
		ans.State = s
	}
	return st, ans
}

func rawOrNull(raw json.RawMessage) json.RawMessage {
	if len(rawTrimmed(raw)) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

// Long: the long command, for local.Server.LongSlots.
func (p *Permissions) Long() local.LongCommand {
	return func(req map[string]any, pid int, aPID bool, c net.Conn) *pyjson.Object {
		raw, err := json.Marshal(req)
		if err != nil {
			return nil
		}
		var typed PermissionRequest
		if json.Unmarshal(raw, &typed) != nil {
			typed = PermissionRequest{}
		}
		reply := p.handle(typed, pid, aPID, c)
		if reply == nil {
			return nil
		}
		outBytes, err := json.Marshal(reply)
		if err != nil {
			return nil
		}
		obj, err := pyjson.Load(outBytes)
		if err != nil {
			return nil
		}
		return pyjson.Obj(obj)
	}
}

func (p *Permissions) handle(req PermissionRequest, pid int, aPID bool, c net.Conn) *PermissionReply {
	nothing := p.rep(nil)
	sig := req.Signal
	if sig == nil {
		return nothing
	}
	did := rawStrOrEmpty(sig.RequestID)
	deadline, err := time.Parse(time.RFC3339Nano, rawStrOrEmpty(sig.ExpiresOn))
	if did == "" || err != nil {
		return nothing
	}
	p.mu.Lock()
	truncated := p.now().Before(p.truncated)
	p.mu.Unlock()
	if truncated {
		return nothing
	}
	sid, tool, err := p.Identifier(pid, aPID)
	if err != nil || sid == 0 {
		p.journal(fmt.Sprintf("permission %s not relayed: session not identified (%v)", did, err))
		return nothing
	}
	if o := rawStrOrEmpty(sig.Tool); o != "" && tool != "" && o != tool {
		p.journal(fmt.Sprintf("permission %s not relayed: tool %s, session %d belongs to %s", did, o, sid, tool))
		return nothing
	}
	body := permissionPutBody{
		SessionID:      sid,
		RequestID:      did,
		Type:           "tool",
		Tool:           rawOrNull(sig.ToolName),
		Input:          rawOrNull(sig.Input),
		InputTruncated: rawTruthy(sig.InputTruncated),
		InputSHA256:    rawOrNull(sig.InputSHA256),
		Options:        rawOrNull(sig.Options),
		Since:          rawOrNull(sig.Since),
		ExpiresOn:      rawOrNull(sig.ExpiresOn),
	}
	if raw, _, err := p.callRaw("PUT", "/api/v3/connector/permissions", body, permissionPUTTimeout); err != nil {
		if code, e := refusalCode(err); code == 403 && e == "permission_answers_disabled" {
			p.mu.Lock()
			p.truncated = p.now().Add(cutPermissionTTL)
			p.mu.Unlock()
			return nothing
		}
		p.journal(fmt.Sprintf("permission %s for session %d not declared: %v", did, sid, err))
		return nothing
	} else {
		_, _ = decodePutPermissionResponse(raw)
	}
	p.journal(fmt.Sprintf("permission %s for session %d declared to Odea", did, sid))
	return p.waitForAnswer(did, deadline, c)
}

func (p *Permissions) interpretPermissionAnswer(did string, raw []byte, v any) (*PermissionReply, bool) {
	state, ans := decodePermissionAnswerResponse(raw, v)
	switch state {
	case apiv3.PermissionRequestStateOpen:
		return nil, false
	case apiv3.PermissionRequestStateAllowed, apiv3.PermissionRequestStateDenied:
		p.journal(fmt.Sprintf("permission %s: %s by human in Odea", did, state))
		return p.rep(ans), true
	default:
		var st any
		if ans != nil {
			st = ans.State
		}
		return p.rep(&PermissionAnswerFields{State: st}), true
	}
}

func (p *Permissions) waitForAnswer(did string, deadline time.Time, c net.Conn) *PermissionReply {
	nothing := p.rep(nil)
	partie := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, c); close(partie) }()
	path := "/api/v3/connector/permissions/" + url.PathEscape(did)
	remove := func(reason string) {
		if _, _, err := p.callRaw("DELETE", path+"?reason="+reason, nil, permissionPUTTimeout); err != nil {
			p.journal(fmt.Sprintf("permission %s: withdrawal (%s) not reported to Odea: %v", did, reason, err))
		}
	}
	type res struct {
		raw []byte
		v   any
		err error
	}
	for {
		rest := deadline.Sub(p.now())
		if rest <= 0 {
			remove("expired")
			p.journal(fmt.Sprintf("permission %s: timed out, returning control to terminal", did))
			return nothing
		}
		decided := min(PermissionDecided, rest)
		ch := make(chan res, 1)
		go func(t time.Duration) {
			raw, v, err := p.callRaw("GET", fmt.Sprintf("%s/answer?wait=%d", path, int(t.Seconds())), nil, t+10*time.Second)
			ch <- res{raw, v, err}
		}(decided)
		select {
		case <-partie:
			remove("answered_elsewhere")
			p.journal(fmt.Sprintf("permission %s: answered in terminal", did))
			return nil
		case r := <-ch:
			if r.err != nil {
				if code, _ := refusalCode(r.err); code == 404 || code == 403 {
					return nothing
				}
				select { // silent Odea: we retry, the hook shim is still waited for
				case <-partie:
					remove("answered_elsewhere")
					return nil
				case <-time.After(permissionRetry):
				}
				continue
			}
			if reply, done := p.interpretPermissionAnswer(did, r.raw, r.v); done {
				return reply
			}
		}
	}
}
