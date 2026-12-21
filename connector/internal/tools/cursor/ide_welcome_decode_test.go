package cursor

import (
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

type cursorTrialWelcomeContext struct {
	declareResp any
	sheetResp   any
}

func (cursorTrialWelcomeContext) RootOf(string) string { return "/repo" }
func (a cursorTrialWelcomeContext) Declare(contract.Signal, string) (any, error) {
	return a.declareResp, nil
}
func (a cursorTrialWelcomeContext) Do(string, string, any, time.Duration, int64) (any, error) {
	return a.sheetResp, nil
}
func (cursorTrialWelcomeContext) WelcomeSheetPath(sid int64, source string) string {
	return "/api/v3/sessions/80/welcome"
}
func (cursorTrialWelcomeContext) IdentityLine(ident *pyjson.Object, sid int64, code, role string) string {
	return "identity " + pyjson.Str(ident.Get("name"))
}
func (cursorTrialWelcomeContext) Record(string) {}
func (cursorTrialWelcomeContext) ValidateSignal(sig contract.Signal) (contract.Signal, error) {
	return sig, nil
}
func (cursorTrialWelcomeContext) BoundWelcome(_, _ string, _ int64, _ string, before []string, sheet string, after []string) (string, bool) {
	return strings.Join(append(append(append([]string{}, before...), sheet), after...), "\n"), false
}
func (cursorTrialWelcomeContext) AgoraAddress() string                   { return "https://odea.test" }
func (cursorTrialWelcomeContext) BinaryPath() string                     { return "/x/odea" }
func (cursorTrialWelcomeContext) DelivererOf() contract.DelivererWelcome { return nil }
func (cursorTrialWelcomeContext) WakeupLines(contract.Signal, int64, bool, string) []string {
	return []string{"wake"}
}

func TestCursorIDEStartWelcomeDecodeTolerance(t *testing.T) {
	ide, _ := newTrialIDE(t)
	sig := contract.Signal{Tool: IDETool, Key: ideConv, PID: 300, WithPID: true, Cwd: "/repo", Source: "startup"}

	t.Run("canonical_with_extra", func(t *testing.T) {
		decl, err := pyjson.Load([]byte(`{"session_id":70,"code":"cu70","outcome":"created","role":"dev","identity":{"name":"cur","handle":"cur@m"},"extra":1}`))
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := pyjson.Load([]byte(`{"session_id":70,"text":"Cursor Sheet\n","access":"command"}`))
		if err != nil {
			t.Fatal(err)
		}
		res := ide.StartWelcome(cursorTrialWelcomeContext{declareResp: decl, sheetResp: sheet}, sig, 0, false, false)
		if !res.WithSessionID || res.SessionID != 70 || !strings.Contains(res.Output, "Cursor Sheet") {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("wrong_types_fall_back_to_pyjson", func(t *testing.T) {
		decl, err := pyjson.Load([]byte(`{"session_id":71,"code":123,"identity":{"name":456}}`))
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := pyjson.Load([]byte(`{"text":789}`))
		if err != nil {
			t.Fatal(err)
		}
		res := ide.StartWelcome(cursorTrialWelcomeContext{declareResp: decl, sheetResp: sheet}, sig, 0, false, false)
		if !res.WithSessionID || res.SessionID != 71 || !strings.Contains(res.Output, "789") {
			t.Fatalf("unexpected fallback result: %+v", res)
		}
	})
}

func TestCursorDecodeMissingFields(t *testing.T) {
	for _, raw := range []string{`{"session_id":80}`, `{"session_id":80,"identity":null}`} {
		decl, err := pyjson.Load([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		_, _, _, _, _, ident := decodeCursorDeclareSession(decl)
		if ident.Has("name") || ident.Has("handle") || ident.Has("machine") {
			t.Fatalf("raw %s: identity rebuilt: %s", raw, pyjson.Dumps(ident, -1))
		}
	}
	for _, raw := range []any{nil, pyjson.New()} {
		_, _, code, role, name, _ := decodeCursorDeclareSession(raw)
		if code != "" || role != "" || name != "" {
			t.Fatalf("missing fields read as %q", []string{code, role, name})
		}
		if got := decodeCursorWelcomeText(raw); got != "" {
			t.Fatalf("missing welcome sheet read as %q", got)
		}
	}
}
