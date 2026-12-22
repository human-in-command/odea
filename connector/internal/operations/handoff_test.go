package operations

// Handing off — `agora relais <session>` asks for it, `agora passation`
// (text on standard input) deposits the handoff note. The output repeats the
// server's sentence (`ligne`), which says the Paris time.

import (
	"odea/connector/internal/v3fake"
	"testing"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func response(t *testing.T, s string) *pyjson.Object {
	t.Helper()
	v, err := pyjson.Load([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return pyjson.Obj(v)
}

func TestHandoffLine(t *testing.T) {
	r := response(t, `{"handoff": {"id": 5, "state": "handoff_note"}, "line": "a#devops écrit sa passation (avant 14:15)"}`)
	raw := v3fake.Reply(t, "POST /api/v3/sessions/61/handoffs", r)
	var resp apiv3.HandoffRequestResponse
	_ = decodeRuntimeJSON(rawBytesOf(raw), &resp)
	got := HandoffLine(&resp)
	want := "ok handoff #5 · a#devops écrit sa passation (avant 14:15)"
	if got != want {
		t.Fatalf("%q, attendu %q", got, want)
	}
}

func TestHandoffNoteLineLaunched(t *testing.T) {
	r := response(t, `{"handoff": {"id": 5, "state": "launch"}, "line": "relève lancée (action 71)"}`)
	got := HandoffNoteLine(note(r))
	want := "ok handoff note deposited (relay #5) · relève lancée (action 71)"
	if got != want {
		t.Fatalf("%q, attendu %q", got, want)
	}
}

func TestHandoffNoteLineAbandoned(t *testing.T) {
	r := response(t, `{"handoff": {"id": 5, "state": "abandoned", "reason": "aucun poste vivant"}, "line": "x"}`)
	got := HandoffNoteLine(note(r))
	want := "handoff note kept, but relay #5 abandoned: aucun poste vivant — you stay in place, go on with your work"
	if got != want {
		t.Fatalf("%q, attendu %q", got, want)
	}
}

// note: a handoff deposit response as the server sends it.
func note(r *pyjson.Object) *apiv3.HandoffDepositResponse {
	raw := v3fake.Reply(nil, "POST /api/v3/sessions/61/handoff-note", r)
	var resp apiv3.HandoffDepositResponse
	_ = decodeRuntimeJSON(rawBytesOf(raw), &resp)
	return &resp
}
