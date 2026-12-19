package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestSrvAnyBatch3WireParity(t *testing.T) {
	t.Run("guestAccessResponse and guestMessageResponse null fields", func(t *testing.T) {
		got, err := json.Marshal(guestMessageResponse{
			Access: &guestAccessResponse{
				By: "alice", ExpiresOn: json.RawMessage(`"2026-12-20T00:00:00Z"`), In: nil, Step: "active", UpTo: nil,
			},
			At: "2026-12-19T10:00:00Z", Author: "Alice", AuthorHandle: "alice@agora",
			Content: "hi", ID: 1, Kind: "guest", Type: "guest",
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"access":{"by":"alice","expires_on":"2026-12-20T00:00:00Z","in":null,"step":"active","up_to":null},"answer_to":null,"at":"2026-12-19T10:00:00Z","attachment":null,"author":"Alice","author_handle":"alice@agora","content":"hi","document":null,"id":1,"kind":"guest","type":"guest"}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("forYouQuestionOf raw options and refs_resolve", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		q := forYouQuestionOf(ports.UIPendingRequest{
			AuthorHandle: "a@m1", Content: "Pick", CreatedAt: ts, MessageID: 5,
			Options: []byte(`["opt1",{"label":"[[thread:9]]"}]`), ThreadID: 2, ThreadSubject: "Sub",
		}, ts)
		got, err := json.Marshal(q.Options)
		if err != nil {
			t.Fatal(err)
		}
		want := `["opt1",{"label":"[[thread:9]]"}]`
		if string(got) != want {
			t.Fatalf("options = %s, want %s", got, want)
		}
		texts := forYouQuestionRefTexts([]forYouQuestionJSON{q})
		if len(texts) != 3 || texts[1] != "opt1" || texts[2] != "[[thread:9]]" {
			t.Fatalf("unexpected ref texts: %#v", texts)
		}
	})

	t.Run("excerptOf raw event_data", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		ex := excerptOf(excerptRow{
			author: "a@m1", aType: "claude", aRepo: "odea", exc: "done",
			createdAt: ts, evtRaw: []byte(`{"k":"v"}`),
		}, 1, nil)
		got, err := json.Marshal(ex.EventData)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `{"k":"v"}` {
			t.Fatalf("event_data = %s, want {\"k\":\"v\"}", got)
		}
	})

	t.Run("machineSessionItemJSON and uiQuotaHistoryPoint", func(t *testing.T) {
		caps := map[string]capabilityEntryJSON{
			"c1": {State: "no", Reason: json.RawMessage(`"offline"`), ReasonCode: ptrOf(string(domain.NoticeNoActiveConnector))},
		}
		rewritten := rewriteCapabilityReasonNotDeclared(caps)
		if rewritten["c1"].ReasonCode == nil || *rewritten["c1"].ReasonCode != string(domain.NoticeNotDeclared) {
			t.Fatalf("unexpected rewritten reason_code: %+v", rewritten["c1"])
		}

		gotPt, err := json.Marshal(uiQuotaHistoryPoint{
			AccountID: 1, ToolAccountID: 1, Scope: "all", Window: "5h",
			Utilization: nil, ResetsAt: nil, MeasuredAt: "2026-12-19T10:00:00Z",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantPt := `{"account_id":1,"tool_account_id":1,"scope":"all","window":"5h","utilization":null,"resets_at":null,"measured_at":"2026-12-19T10:00:00Z"}`
		if string(gotPt) != wantPt {
			t.Fatalf("got %s, want %s", gotPt, wantPt)
		}
	})
}
