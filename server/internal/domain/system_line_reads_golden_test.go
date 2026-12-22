package domain

import (
	"encoding/json"
	"testing"

	"odea/server/internal/testgolden"
)

// Stored system lines, well formed or not: what each reader takes from them.
var goldenLines = []string{
	``, `null`, `{}`, `[1]`,
	`{"who": "dev@m#abcde", "agent_id": 4, "session_id": 5, "by": "lead@m#reviewer", "by_agent_id": 6, "by_session_id": 7}`,
	`{"qui": "lead@m#fghij", "by_agent_id": 6, "invite": "dev@m", "agent_id": 4.5, "session_id": 0}`,
	`{"actor": {"name": "lead@m#klmno", "kind": "agent"}, "by_agent_id": 6, "invitee": "dev@m#Dev", "agent_id": "4"}`,
	`{"actor": "x", "participant": "p@m#pqrst", "removed": "r@m#uvwxy", "retire": "s@m# ", "creator": "c@m#abcde", "creator_agent_id": 8, "creator_session_id": -1, "agent_id": 2}`,
	`{"who": 3, "Who": "other@m#abcde", "agent_id": 4, "name": "#x", "invited": "dev@m#zzzzz"}`,
	`{"sessions": ["dev@m#abcde", 4, {"who": "nested@m#abcde"}], "reason": "see dev@m#abcde", "nested": {"who": "deep@m#fghij", "title": "t@m#abcde", "actor": {"name": "a@m#klmno"}}}`,
	`{"par": "passerelle", "passerelle": 7}`,
	`{"by": "gateway", "gateway": 7.9, "stage": "expired"}`,
	`{"cause": "gateway", "gateway": {"gateway_id": 7}}`,
	`{"gateway": {"gateway_id": "7"}, "who": "Guest"}`,
	`{"gateway": {}, "name": "Guest"}`,
	`{"gateway_id": 8}`,
	`{"target_gateway_id": 7}`,
	`{"gateway_id": "7", "par": "passerelle", "qui": "Guest"}`,
	`{"gateway_id": null, "by": "gateway", "who": 3, "name": "Guest"}`,
	`{"by": "gateway", "who": "Other", "name": "Guest"}`,
	`{"invite": "dev@m"}`,
	`{"invitee": "dev@m", "pending": "accepted"}`,
	`{"invitee": "dev@m", "pending": "expired"}`,
	`{"invitee": "dev@m", "pending": 1}`,
	`{"invitee": "dev@m", "pending": null}`,
	`{"invite": "dev@m", "attente": "acceptee"}`,
	`{"invite": "dev@m", "attente": "posee"}`,
	`{"invite": "dev@m", "attente": 1}`,
	`{"invite": "dev@m", "state": "pending"}`,
	`{"invite": "dev@m", "state": 0}`,
	`{"invite": "dev@m", "state": null}`,
	`{"invite": "dev@m", "cause": "launch"}`,
	`{"invite": "dev@m", "cause": "requested"}`,
	`{"invite": "dev@m", "cause": "credit"}`,
	`{"invite": 1, "invitee": "dev@m"}`,
	`{"invite": "dev@m", "handoff_id": 3}`,
	`{"invite": "dev@m", "handoff": null, "successor": null}`,
	`{"invite": "dev@m", "successor": false}`,
	`{"par": "relais"}`, `{"by": "handoff"}`, `{"cause": "handoff"}`, `{"releve": "x"}`, `{"ancienne": "x"}`, `{"predecessor": "x"}`, `{"relais_id": 1}`, `{"handoff": {}}`,
}

func TestGuestLineReadsGolden(t *testing.T) {
	t.Parallel()
	gw := GatewayRecord{ID: 7, Name: "Guest"}
	var got []string
	for _, line := range goldenLines {
		var data map[string]any
		_ = json.Unmarshal([]byte(line), &data)
		for _, event := range []string{"invited", "joined", "removed", "closed"} {
			for _, others := range []map[string]struct{}{nil, {"Guest": {}}} {
				text, shown := GuestThreadLine(MessageKindSystem, event, "content", data, gw, others)
				if !shown {
					text = "-"
				}
				got = append(got, event+" "+line+" => "+text)
			}
		}
	}
	testgolden.Assert(t, "guest_lines", got)
}

func TestSystemLineNamesGolden(t *testing.T) {
	t.Parallel()
	type read struct {
		Line     string
		Speakers []EntryLineSpeaker
		Roles    map[string]string
		Refs     map[string]string
		Named    any
	}
	var got []read
	for _, line := range goldenLines {
		var data map[string]any
		_ = json.Unmarshal([]byte(line), &data)
		refs := map[string]string{}
		AddSessionRefs(refs, data)
		got = append(got, read{
			Line:     line,
			Speakers: EntryLineSpeakers([]byte(line)),
			Roles:    StoredLineRoles([]byte(line)),
			Refs:     refs,
			Named:    NameSessions(data, map[string]string{"dev@m#abcde": "Dev", "deep@m#fghij": "Deep", "lead@m#klmno": "Lead"}),
		})
	}
	testgolden.Assert(t, "system_line_names", got)
}
