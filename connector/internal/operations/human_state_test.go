package operations

import (
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
	"testing"
	"time"
)

// The human's reading state, as agents read it at the end of a line of
// `odea documents` (and of review decks).

func withState(currentState, comment string, opened, filed *string) *pyjson.Object {
	human := "Emma"
	state := apiv3.DocumentHumanState{Human: &human, State: apiv3.HumanReadState(currentState), OpenedAt: opened, FiledAt: filed}
	if comment != "" {
		state.Comment = &comment
	}
	return v3fake.JSON(apiv3.DocumentDetailResponse{DocumentResponse: apiv3.DocumentResponse{ID: 495}, HumanState: state})
}

func TestHumanState(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()
	yesterday := "2026-10-30T13:12:00Z"
	morning := "2026-10-31T08:40:00Z"
	for _, c := range []struct {
		d        *pyjson.Object
		expected string
	}{
		{withState("new", "", nil, nil), " · new"},
		{withState("open", "", &morning, nil), " · opened at 09:40"},
		{withState("modified", "", &yesterday, nil), " · modified since visit"},
		{withState("filed", "read", &yesterday, &yesterday), " · read on 30/10 14:12"},
		{withState("filed", "unopened", nil, &yesterday), " · filed unopened on 30/10 14:12"},
		{withState("filed", "decided", &yesterday, &morning), " · decided at 09:40"},
		{withState("filed", "automatic", nil, nil), " · auto-filed, unopened"},
		{withState("filed", "automatic", &yesterday, nil), " · auto-filed (opened on 30/10 14:12)"},
		{pyjson.O("id", int64(1), "human_state", nil), ""},
		{pyjson.O("id", int64(1)), ""},
	} {
		raw := v3fake.Reply(t, "GET /api/v3/threads/88/documents/1", c.d)
		hs := decodeFieldFromRaw[*apiv3.DocumentHumanState](rawBytesOf(raw), "human_state")
		if got := humanStateMark(hs, Paris); got != c.expected {
			t.Errorf("%v : %q, attendu %q", c.d, got, c.expected)
		}
	}
}
