package claude

// The hook shim of the PermissionRequest hook. The connector never decides: the
// hook shim only writes a decision if the service returns the human's for THIS
// input; otherwise nothing (the terminal dialog stays). Never "always allow".

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/connector/internal/contract"
	"odea/connector/internal/hooks"
)

type trialPermissionService struct {
	trialService
	resp     func(d contract.PermissionRequest) *contract.ShimReply
	requests []contract.PermissionRequest
	timeout  time.Duration
}

func (s *trialPermissionService) RequestPermission(d contract.PermissionRequest, timeout time.Duration) *contract.ShimReply {
	s.requests = append(s.requests, d)
	s.timeout = timeout
	if s.resp == nil {
		return nil
	}
	return s.resp(d)
}

var trialNow = time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)

func hookInput() claudeHookInput {
	return claudeHookInput{
		Present:   true,
		SessionID: "cle-1",
		ToolName:  "Bash",
		ToolInput: mustJSON(struct {
			Command     string `json:"command"`
			Description string `json:"description"`
		}{Command: "rm -rf /tmp/x", Description: "Lister <inoffensif>"}),
	}
}

func hookInputJSON() []byte {
	return mustJSON(struct {
		SessionID             string   `json:"session_id"`
		HookEventName         string   `json:"hook_event_name"`
		ToolName              string   `json:"tool_name"`
		ToolInput             any      `json:"tool_input"`
		PermissionSuggestions []string `json:"permission_suggestions"`
	}{
		SessionID:     "cle-1",
		HookEventName: "PermissionRequest",
		ToolName:      "Bash",
		ToolInput: struct {
			Command     string `json:"command"`
			Description string `json:"description"`
		}{Command: "rm -rf /tmp/x", Description: "Lister <inoffensif>"},
		PermissionSuggestions: []string{`{"type":"setMode","mode":"acceptEdits"}`},
	})
}

func TestRequestFromHook(t *testing.T) {
	d, err := RequestFromHook(hookInput(), trialNow, "abcdefghijklmnopqrstuv")
	if err != nil {
		t.Fatal(err)
	}
	if d.Key != "cle-1" || d.ToolName != "Bash" || d.Tool != Tool || d.RequestID != "abcdefghijklmnopqrstuv" {
		t.Errorf("%+v", d)
	}
	// The whole input (description included: nothing hidden), without HTML escaping.
	if d.Input != `{"command":"rm -rf /tmp/x","description":"Lister <inoffensif>"}` {
		t.Errorf("entrée %q", d.Input)
	}
	s := sha256.Sum256([]byte(d.Input))
	if d.InputSHA256 != hex.EncodeToString(s[:]) || d.InputTruncated {
		t.Errorf("empreinte %s, coupée %v", d.InputSHA256, d.InputTruncated)
	}
	if strings.Contains(d.Input, "setMode") {
		t.Error("les permission_suggestions ne passent pas")
	}
	if d.Since != "2026-11-12T14:00:00.000000Z" || d.ExpiresAt != "2026-11-12T14:55:00.000000Z" {
		t.Errorf("%s → %s", d.Since, d.ExpiresAt)
	}
	if strings.Join(d.Options, ",") != "allow,deny" {
		t.Errorf("options %v", d.Options)
	}
	if _, err := RequestFromHook(claudeHookInput{Present: true, SessionID: "c"}, trialNow, "x"); err == nil {
		t.Error("sans tool_name : refusée")
	}
}

func TestRequestInputCut(t *testing.T) {
	e := hookInput()
	// 20,000 bytes pass whole (the limit was 8 KiB).
	e.ToolInput = mustJSON(struct {
		Command string `json:"command"`
	}{Command: strings.Repeat("é", 10000)})
	if d, err := RequestFromHook(e, trialNow, "abcdefghijklmnopqrstuv"); err != nil || d.InputTruncated {
		t.Fatalf("20 000 octets : coupée %v, %v", d.InputTruncated, err)
	}
	e.ToolInput = mustJSON(struct {
		Command string `json:"command"`
	}{Command: strings.Repeat("é", 40000)}) // 80,000 bytes
	d, err := RequestFromHook(e, trialNow, "abcdefghijklmnopqrstuv")
	if err != nil {
		t.Fatal(err)
	}
	wholeOne, _ := textInput(e.ToolInput)
	s := sha256.Sum256([]byte(wholeOne))
	if !d.InputTruncated || len(d.Input) > PermissionInputMax || d.InputSHA256 != hex.EncodeToString(s[:]) {
		t.Errorf("coupée %v, %d octets", d.InputTruncated, len(d.Input))
	}
	if !utf8.ValidString(d.Input) {
		t.Error("un caractère coupé en deux")
	}
}

func TestPermissionOutput(t *testing.T) {
	c := &Claude{}
	d, _ := RequestFromHook(hookInput(), trialNow, "abcdefghijklmnopqrstuv")
	resp := func(decision, reason string) permissionServiceResponse {
		return permissionServiceResponse{InputSHA256: flexString(d.InputSHA256), Decision: flexString(decision), Reason: flexString(reason)}
	}
	if b := PermissionOutput(c, d, resp("allow", "")); string(b) !=
		`{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}`+"\n" {
		t.Errorf("autoriser : %s", b)
	}
	b := PermissionOutput(c, d, resp("deny", "pas ici"))
	if !strings.Contains(string(b), `"behavior":"deny"`) || !strings.Contains(string(b), "pas ici") {
		t.Errorf("refuser : %s", b)
	}
	// Never a permanent rule nor a mode change.
	for _, s := range []string{string(PermissionOutput(c, d, resp("allow", ""))), string(b)} {
		if strings.Contains(s, "updatedPermissions") || strings.Contains(s, "updatedInput") || strings.Contains(s, "setMode") {
			t.Errorf("sortie %s", s)
		}
	}
	// Nothing: silent service, no decision, unknown decision, another input.
	for name, r := range map[string]permissionServiceResponse{
		"muet":           {},
		"ouverte":        resp("", ""),
		"toujours":       resp("toujours", ""),
		"autre entrée":   {Decision: "allow", InputSHA256: flexString(strings.Repeat("0", 64))},
		"sans empreinte": {Decision: "allow"},
	} {
		if b := PermissionOutput(c, d, r); b != nil {
			t.Errorf("%s : %s", name, b)
		}
	}
	// Cut input: never "allow"; "deny" passes.
	dc := d
	dc.InputTruncated = true
	if b := PermissionOutput(c, dc, resp("allow", "")); b != nil {
		t.Errorf("coupée autorisée : %s", b)
	}
	if b := PermissionOutput(c, dc, resp("deny", "")); b == nil {
		t.Error("coupée : refuser doit passer")
	}
}

func TestShimPermission(t *testing.T) {
	c := &Claude{machine: machineWithoutAncestry{}}
	allowed := func(d contract.PermissionRequest) *contract.ShimReply {
		return contract.NewShimReply(struct {
			Decision    string `json:"decision"`
			InputSHA256 string `json:"input_sha256"`
		}{Decision: "allow", InputSHA256: d.InputSHA256})
	}
	var output bytes.Buffer
	svc := &trialPermissionService{resp: allowed}
	if code := c.Run("permission", hookInputJSON(), nil, svc, &output, &bytes.Buffer{}); code != 0 {
		t.Fatalf("code %d", code)
	}
	if len(svc.requests) != 1 || !strings.Contains(output.String(), `"allow"`) {
		t.Fatalf("demandes %d, sortie %q", len(svc.requests), output.String())
	}
	if svc.timeout <= PermissionDeadline || svc.timeout >= time.Duration(PermissionHookTimeout)*time.Second {
		t.Errorf("délai %v : au-delà de l'échéance, en deçà du timeout du hook", svc.timeout)
	}
	// Nothing is relayed, nothing is written: ODEA_OFF, unsubscribed, no session,
	// service without the command, silent service.
	cases := map[string]struct {
		env  []string
		data []byte
		svc  contract.ShimService
	}{
		"ODEA_OFF":      {[]string{"ODEA_OFF=1"}, hookInputJSON(), &trialPermissionService{resp: allowed}},
		"désabonnée":    {nil, hookInputJSON(), &trialPermissionService{trialService: trialService{unsubscribe: true}, resp: allowed}},
		"sans session":  {nil, []byte(`{"tool_name":"Bash"}`), &trialPermissionService{resp: allowed}},
		"vieux service": {nil, hookInputJSON(), &trialService{}},
		"muet":          {nil, hookInputJSON(), &trialPermissionService{}},
	}
	for name, x := range cases {
		var s bytes.Buffer
		if code := c.Run("permission", x.data, x.env, x.svc, &s, &bytes.Buffer{}); code != 0 || s.Len() != 0 {
			t.Errorf("%s : code %d, sortie %q", name, code, s.String())
		}
	}
	// Run by Cursor (Claude's hooks for compatibility): nothing.
	svc = &trialPermissionService{resp: allowed}
	var s bytes.Buffer
	c.Run("permission", []byte(`{"session_id":"cle-1","tool_name":"Bash","cursor_version":"1.0"}`), nil, svc, &s, &bytes.Buffer{})
	if len(svc.requests) != 0 || s.Len() != 0 {
		t.Errorf("cursor : %d demandes", len(svc.requests))
	}
}

func mustJSON(v any) []byte {
	s, err := compactJSON(v)
	if err != nil {
		panic(err)
	}
	return []byte(s)
}

func TestPermissionHookPlaced(t *testing.T) {
	var seen *hooks.Hook
	for _, h := range ClaudeHooks("/home/x/.odea/bin/odea") {
		if h.Event == "PermissionRequest" {
			h := h
			seen = &h
		}
	}
	if seen == nil || !strings.HasSuffix(seen.Command, " shim claude permission") || seen.Timeout != PermissionHookTimeout ||
		seen.Matcher != "" {
		t.Fatalf("%+v", seen)
	}
	if time.Duration(PermissionHookTimeout)*time.Second <= PermissionDeadline+permissionMargin {
		t.Error("le timeout du hook doit dépasser l'échéance et sa marge : la cale rend la main elle-même")
	}
	// The capability's condition follows the settings file.
	d := t.TempDir()
	c := &Claude{root: d}
	if c.AnswerPermissionCondition(nil) == "" {
		t.Error("sans réglages : la capacité n'est pas présente")
	}
	if _, err := ClaudeFile(d).InstallHooks(ClaudeHooks("/home/x/.odea/bin/odea"), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if r := c.AnswerPermissionCondition(nil); r != "" {
		b, _ := os.ReadFile(filepath.Join(d, "settings.json"))
		t.Errorf("hook posé : %q\n%s", r, b)
	}
	b, _ := os.ReadFile(filepath.Join(d, "settings.json"))
	if !strings.Contains(string(b), `"timeout": 3600`) {
		t.Errorf("timeout absent :\n%s", b)
	}
	if _, ok := any(c).(contract.AnswersPermission); !ok {
		t.Error("Claude n'implémente pas contrat.RepondPermission")
	}
}

func TestRequestFromHookNormalizesEscapesAndKeyOrder(t *testing.T) {
	in := claudeHookInput{
		Present:   true,
		SessionID: "cle-1",
		ToolName:  "Bash",
		ToolInput: []byte(`{"z":"a\u00e9","a":1}`),
	}
	d, err := RequestFromHook(in, trialNow, "abcdefghijklmnopqrstuv")
	if err != nil {
		t.Fatal(err)
	}
	if d.Input != `{"a":1,"z":"aé"}` {
		t.Fatalf("normalized input = %q, want sorted keys and decoded escape", d.Input)
	}
}
