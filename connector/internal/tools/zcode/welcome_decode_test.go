package zcode

import (
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

type zcodeDecodeCtx struct {
	trialWelcomeContext
	declareResp any
	sheetResp   any
	records     *[]string
}

func (a zcodeDecodeCtx) Declare(contract.Signal, string) (any, error) {
	return a.declareResp, nil
}
func (a zcodeDecodeCtx) Do(string, string, any, time.Duration, int64) (any, error) {
	return a.sheetResp, nil
}
func (a zcodeDecodeCtx) Record(m string) {
	if a.records != nil {
		*a.records = append(*a.records, m)
	}
}

func TestZCodeWelcomeDecodeToleranceAndIgnoredRoles(t *testing.T) {
	z := zcodeDesktop(t)
	sig := contract.Signal{Tool: "zcode", Key: "sess_decode", PID: 4242, WithPID: true, Cwd: "/d/depot", Source: "startup"}

	t.Run("typed_ignored_role_and_welcome_sheet", func(t *testing.T) {
		decl, err := pyjson.Load([]byte(`{
			"session_id": 90,
			"code": "zc90",
			"outcome": "created",
			"role": "",
			"identity": {"name": "d-zcode", "handle": "d-zcode@m"},
			"ignored": [{
				"field": "role",
				"announced": "worker",
				"applied": "",
				"held_by": {"code": "ab12", "role": "worker", "session_id": 41},
				"why": "already taken"
			}],
			"extra": true
		}`))
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := pyjson.Load([]byte(`{"session_id":90,"text":"ZCode Sheet\n","access":"command"}`))
		if err != nil {
			t.Fatal(err)
		}
		var records []string
		ctx := zcodeDecodeCtx{
			trialWelcomeContext: trialWelcomeContext{root: "/d/depot", deliverer: &trialDelivererWelcome{}},
			declareResp:         decl,
			sheetResp:           sheet,
			records:             &records,
		}
		res := z.StartWelcome(ctx, sig, 999, true, false)
		if !res.WithSessionID || res.SessionID != 90 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if !strings.Contains(res.Output, `Role "worker" not set on declaration: already held by session 41 "worker"`) {
			t.Fatalf("missing ignored role notice in output: %s", res.Output)
		}
		if !strings.Contains(res.Output, "ZCode Sheet") {
			t.Fatalf("missing sheet text in output: %s", res.Output)
		}
		if len(records) == 0 || !strings.Contains(records[0], "session 41") {
			t.Fatalf("expected recorded ignored role log, got %v", records)
		}
	})

	t.Run("wrong_types_fall_back_to_pyjson", func(t *testing.T) {
		decl, err := pyjson.Load([]byte(`{
			"session_id": 91,
			"code": 123,
			"identity": {"name": "d-zcode"},
			"ignored": [{"field": "role", "announced": 77, "held_by": {"session_id": 12, "role": "dev"}}]
		}`))
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := pyjson.Load([]byte(`{"text": 456}`))
		if err != nil {
			t.Fatal(err)
		}
		ctx := zcodeDecodeCtx{
			trialWelcomeContext: trialWelcomeContext{root: "/d/depot", deliverer: &trialDelivererWelcome{}},
			declareResp:         decl,
			sheetResp:           sheet,
		}
		res := z.StartWelcome(ctx, sig, 999, true, false)
		if !res.WithSessionID || res.SessionID != 91 {
			t.Fatalf("unexpected fallback result: %+v", res)
		}
		if !strings.Contains(res.Output, `Role "77" not set on declaration`) || !strings.Contains(res.Output, "456") {
			t.Fatalf("missing fallback role or sheet in output: %s", res.Output)
		}
	})
}

func TestZCodeDecodeMissingFields(t *testing.T) {
	for _, raw := range []string{`{"session_id":80}`, `{"session_id":80,"identity":null}`} {
		decl, err := pyjson.Load([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		ident := decodeDeclareSession(decl).ident
		if ident.Has("name") || ident.Has("handle") || ident.Has("machine") {
			t.Fatalf("raw %s: identity rebuilt: %s", raw, pyjson.Dumps(ident, -1))
		}
	}
	for _, raw := range []any{nil, pyjson.New()} {
		dec := decodeDeclareSession(raw)
		if dec.code != "" || dec.role != "" || dec.name != "" {
			t.Fatalf("missing fields read as %q", []string{dec.code, dec.role, dec.name})
		}
		if got := decodeWelcomeText(raw); got != "" {
			t.Fatalf("missing welcome sheet read as %q", got)
		}
	}
}
