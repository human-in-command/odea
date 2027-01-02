package codex

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type codexTrialWelcomeContext struct {
	declareResp any
	sheetResp   any
}

func (codexTrialWelcomeContext) RootOf(string) string { return "/repo" }
func (a codexTrialWelcomeContext) Declare(contract.Signal, string) (json.RawMessage, error) {
	return rawAnswer(a.declareResp)
}
func (a codexTrialWelcomeContext) Do(string, string, any, time.Duration, int64) (json.RawMessage, error) {
	return rawAnswer(a.sheetResp)
}
func (codexTrialWelcomeContext) WelcomeSheetPath(sid int64, source string) string {
	return "/api/v3/sessions/80/welcome"
}
func (codexTrialWelcomeContext) IdentityLine(ident contract.WelcomeIdentity, sid int64, code, role string) string {
	return "identity " + ident.Name
}
func (codexTrialWelcomeContext) Record(string) {}
func (codexTrialWelcomeContext) ValidateSignal(sig contract.Signal) (contract.Signal, error) {
	return sig, nil
}
func (codexTrialWelcomeContext) BoundWelcome(_, _ string, _ int64, _ string, before []string, sheet string, after []string) (string, bool) {
	return strings.Join(append(append(append([]string{}, before...), sheet), after...), "\n"), false
}
func (codexTrialWelcomeContext) AgoraAddress() string                   { return "https://odea.test" }
func (codexTrialWelcomeContext) BinaryPath() string                     { return "/x/odea" }
func (codexTrialWelcomeContext) DelivererOf() contract.DelivererWelcome { return nil }
func (codexTrialWelcomeContext) WakeupLines(contract.Signal, int64, bool, string) []string {
	return []string{"wake"}
}

func TestCodexStartWelcomeDecodeTolerance(t *testing.T) {
	prevReadyWait := readyWait
	readyWait = 0
	t.Cleanup(func() { readyWait = prevReadyWait })
	c := trialCodex(t, nil)
	sig := contract.Signal{Tool: Tool, Key: "k-codex", PID: 100, WithPID: true, Cwd: "/repo", Source: "startup"}

	t.Run("canonical_with_extra_and_unknown_enums", func(t *testing.T) {
		decl := json.RawMessage(`{"session_id":80,"code":"cd12","outcome":"future_outcome","role":"dev","identity":{"name":"d-codex","handle":"d@m"},"extra":1}`)
		sheet := json.RawMessage(`{"session_id":80,"text":"Welcome Codex\n","access":"command","extra":true}`)
		res := c.StartWelcome(codexTrialWelcomeContext{declareResp: decl, sheetResp: sheet}, sig, 0, false, false)
		if !res.WithSessionID || res.SessionID != 80 || !strings.Contains(res.Output, "Welcome Codex") {
			t.Fatalf("unexpected welcome result: %+v", res)
		}
	})

	t.Run("bool_and_zero_session_id_rejected", func(t *testing.T) {
		for _, raw := range []string{`{"session_id":true}`, `{"session_id":0}`} {
			decl := json.RawMessage(raw)
			res := c.StartWelcome(codexTrialWelcomeContext{declareResp: decl}, sig, 0, false, false)
			if res.WithSessionID || !strings.Contains(res.Output, "unexpected response") {
				t.Fatalf("raw %s: expected unexpected response, got %+v", raw, res)
			}
		}
	})

	t.Run("wrong_types_fall_back_to_tolerant_decode", func(t *testing.T) {
		decl := json.RawMessage(`{"session_id":81,"code":123,"role":456,"identity":{"name":789}}`)
		sheet := json.RawMessage(`{"text":999}`)
		res := c.StartWelcome(codexTrialWelcomeContext{declareResp: decl, sheetResp: sheet}, sig, 0, false, false)
		if !res.WithSessionID || res.SessionID != 81 || !strings.Contains(res.Output, "999") {
			t.Fatalf("unexpected fallback result: %+v", res)
		}
	})
}

func TestCodexDecodeMissingFields(t *testing.T) {
	for _, raw := range []string{`{"session_id":80}`, `{"session_id":80,"identity":null}`} {
		decl := json.RawMessage(raw)
		_, _, _, _, ident := decodeDeclareSession(decl)
		if ident.Name != "" || ident.Handle != "" || ident.Machine != "" {
			t.Fatalf("raw %s: identity rebuilt: %+v", raw, ident)
		}
	}
	for _, raw := range []json.RawMessage{nil, json.RawMessage(`{}`)} {
		_, _, code, role, ident := decodeDeclareSession(raw)
		if code != "" || role != "" || ident.Name != "" {
			t.Fatalf("missing fields read as %q", []string{code, role, ident.Name})
		}
		if got := decodeWelcomeText(raw); got != "" {
			t.Fatalf("missing welcome sheet read as %q", got)
		}
	}
}

func rawAnswer(answer any) (json.RawMessage, error) {
	if answer == nil {
		return nil, nil
	}
	return json.Marshal(answer)
}
