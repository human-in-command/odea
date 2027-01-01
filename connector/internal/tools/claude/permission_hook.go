// The terminal dialog stays shown: the first answer counts (a terminal answer kills the hook with SIGTERM, measured).
// The hook writes a decision only if the service returns the human's for this exact input; otherwise it outputs nothing.
// Never "always allow": the output carries neither `updatedPermissions` nor `updatedInput`.
package claude

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"odea/connector/internal/contract"
)

const (
	// Under the hook's `timeout`, so the shim hands control back itself instead of being killed.
	PermissionDeadline = 55 * time.Minute
	// Written as the hook's `timeout` in Claude Code's settings: the deadline plus the margin.
	PermissionHookTimeout = 3600
	// Covers the service's withdrawal after the deadline.
	permissionMargin = 30 * time.Second
	// Must match the server's `ENTREE_MAX`: beyond it the input is sent cut and cannot be allowed from Odea.
	PermissionInputMax = 65536
)

const formatDate = "2006-01-02T15:04:05.000000Z"

var PermissionOptions = []string{"allow", "deny"}

var placedPermissionRe = regexp.MustCompile(`(?:odea|agora)(\.exe)?["']? (cale|shim) claude permission`)

type permissionDecision struct {
	Behavior string `json:"behavior"`
	Message  string `json:"message,omitempty"`
}

type permissionHookSpecificOutput struct {
	HookEventName string             `json:"hookEventName"`
	Decision      permissionDecision `json:"decision"`
}

type permissionHookOutput struct {
	HookSpecificOutput permissionHookSpecificOutput `json:"hookSpecificOutput"`
}

// Output of the `PermissionRequest` hook (official Claude Code API): `allow` for this time only, or `deny` with a reason the model reads.
func (*Claude) AnswerPermission(allow bool, pattern string) []byte {
	d := permissionDecision{Behavior: "allow"}
	if !allow {
		m := strings.TrimSpace(pattern)
		if m == "" {
			m = "denied by the human from Odea"
		} else {
			m = "denied by the human from Odea: " + m
		}
		d = permissionDecision{Behavior: "deny", Message: m}
	}
	s, err := compactJSON(permissionHookOutput{
		HookSpecificOutput: permissionHookSpecificOutput{
			HookEventName: "PermissionRequest",
			Decision:      d,
		},
	})
	if err != nil {
		return nil
	}
	return []byte(s + "\n")
}

func (c *Claude) AnswerPermissionCondition(*contract.LocalSession) string {
	if !placedHook(c.root, "PermissionRequest", placedPermissionRe) {
		return "Odea PermissionRequest hook missing from ~/.claude/settings.json (re-run odea install)"
	}
	return ""
}

func requestID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no source of randomness: nothing goes out (the hook shim recovers, exit 0)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func textInput(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// Claude Code's `permission_suggestions` are ignored.
// Beyond 64 KiB the input is cut (`InputTruncated`); the fingerprint stays that of the whole input.
func RequestFromHook(data claudeHookInput, now time.Time, id string) (contract.PermissionRequest, error) {
	key := strings.TrimSpace(string(data.SessionID))
	tool := strings.TrimSpace(string(data.ToolName))
	if key == "" || tool == "" {
		return contract.PermissionRequest{}, errors.New("input missing session_id or tool_name")
	}
	var rawInput any = struct{}{}
	if rawIsPresent(data.ToolInput) {
		if v, ok := decodeAnyWithNumbers(data.ToolInput); ok {
			rawInput = v
		} else {
			rawInput = data.ToolInput
		}
	}
	entry, err := textInput(rawInput)
	if err != nil {
		return contract.PermissionRequest{}, err
	}
	sum := sha256.Sum256([]byte(entry))
	d := contract.PermissionRequest{Tool: Tool, Key: key, RequestID: id, ToolName: tool,
		Input: entry, InputSHA256: hex.EncodeToString(sum[:]),
		Options: append([]string(nil), PermissionOptions...),
		Since:   now.UTC().Format(formatDate), ExpiresAt: now.Add(PermissionDeadline).UTC().Format(formatDate)}
	if len(entry) > PermissionInputMax {
		d.Input, d.InputTruncated = cutUTF8(entry, PermissionInputMax), true
	}
	return d, nil
}

type permissionServiceResponse struct {
	InputSHA256 flexString `json:"input_sha256"`
	Decision    flexString `json:"decision"`
	Reason      flexString `json:"reason"`
}

// A decision only holds for the requested input (equal fingerprint): never "allow" for a cut input.
func PermissionOutput(r contract.AnswersPermission, d contract.PermissionRequest, resp permissionServiceResponse) []byte {
	if string(resp.InputSHA256) != d.InputSHA256 {
		return nil
	}
	switch string(resp.Decision) {
	case "allow":
		if d.InputTruncated {
			return nil
		}
		return r.AnswerPermission(true, "")
	case "deny":
		return r.AnswerPermission(false, string(resp.Reason))
	}
	return nil
}

// shimPermission: the PermissionRequest hook. Always exit code 0, nothing on
// standard output without a human decision.
func (c *Claude) shimPermission(data claudeHookInput, env map[string]string, svc contract.ShimService, output io.Writer) int {
	if !data.Present || env["ODEA_OFF"] == "1" {
		return 0
	}
	key := strings.TrimSpace(string(data.SessionID))
	if key == "" || svc.Unsubscribed(key) || nonInteractiveLaunch(env, c.machine) {
		return 0
	}
	sp, ok := svc.(contract.PermissionService)
	if !ok {
		return 0
	}
	d, err := RequestFromHook(data, time.Now(), requestID())
	if err != nil {
		svc.Log("permission not relayed: " + err.Error())
		return 0
	}
	rawResp := sp.RequestPermission(d, PermissionDeadline+permissionMargin)
	var resp permissionServiceResponse
	if rawResp != nil {
		_ = rawResp.Decode(&resp)
	}
	if b := PermissionOutput(c, d, resp); b != nil {
		_, _ = output.Write(b)
	}
	return 0
}
