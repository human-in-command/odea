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

	t.Run("canonicalRawJSON matches decode-then-reencode byte for byte", func(t *testing.T) {
		raw := []byte(`{ "label" : "a < b & c", "description" : { "z" : 1.0, "a" : "ok" }, "n" : 1.0 }`)
		var legacy any
		if err := json.Unmarshal(raw, &legacy); err != nil {
			t.Fatal(err)
		}
		wantBytes, err := json.Marshal(legacy)
		if err != nil {
			t.Fatal(err)
		}

		gotBytes, err := json.Marshal(canonicalRawJSON(raw))
		if err != nil {
			t.Fatal(err)
		}
		if string(gotBytes) != string(wantBytes) {
			t.Fatalf("canonicalRawJSON = %s, want %s", gotBytes, wantBytes)
		}

		gotInvalid, err := json.Marshal(canonicalRawJSON([]byte(`{bad`)))
		if err != nil {
			t.Fatal(err)
		}
		if string(gotInvalid) != "null" {
			t.Fatalf("invalid canonicalRawJSON = %s, want null", gotInvalid)
		}
	})

	t.Run("forYouQuestionOf canonical options and exact-key refs_resolve", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		q := forYouQuestionOf(ports.UIPendingRequest{
			AuthorHandle: "a@m1", Content: "Pick", CreatedAt: ts, MessageID: 5,
			Options: []byte(`["opt1",{"label":"[[thread:9]]","description":"d"},{"Label":"[[thread:99]]"}]`), ThreadID: 2, ThreadSubject: "Sub",
		}, ts)
		got, err := json.Marshal(q.Options)
		if err != nil {
			t.Fatal(err)
		}
		want := `["opt1",{"description":"d","label":"[[thread:9]]"},{"Label":"[[thread:99]]"}]`
		if string(got) != want {
			t.Fatalf("options = %s, want %s", got, want)
		}
		texts := forYouQuestionRefTexts([]forYouQuestionJSON{q})
		if len(texts) != 3 || texts[1] != "opt1" || texts[2] != "[[thread:9]]" {
			t.Fatalf("unexpected ref texts: %#v", texts)
		}
	})

	t.Run("excerptOf canonical event_data", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		ex := excerptOf(excerptRow{
			author: "a@m1", aType: "claude", aRepo: "odea", exc: "done",
			createdAt: ts, evtRaw: []byte(`{"z":1.0,"a":{"d":"<","c":"&"}}`),
		}, 1, nil)
		got, err := json.Marshal(ex.EventData)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"a":{"c":"\u0026","d":"\u003c"},"z":1}`
		if string(got) != want {
			t.Fatalf("event_data = %s, want %s", got, want)
		}
	})

	t.Run("rewriteCapabilityReasonNotDeclared byte-for-byte with old encoder", func(t *testing.T) {
		legacyRewrite := func(caps any) any {
			b, err := json.Marshal(caps)
			if err != nil {
				return caps
			}
			var m map[string]json.RawMessage
			if json.Unmarshal(b, &m) != nil || m == nil {
				return caps
			}
			changed := false
			for cid, rawEntry := range m {
				var e map[string]json.RawMessage
				if json.Unmarshal(rawEntry, &e) != nil || e == nil {
					continue
				}
				var code string
				if json.Unmarshal(e["reason_code"], &code) != nil || code != string(domain.NoticeNoActiveConnector) {
					continue
				}
				e["reason_code"] = json.RawMessage(`"` + string(domain.NoticeNotDeclared) + `"`)
				nb, err := json.Marshal(e)
				if err != nil {
					continue
				}
				m[cid] = nb
				changed = true
			}
			if !changed {
				return caps
			}
			out, err := json.Marshal(m)
			if err != nil {
				return caps
			}
			return json.RawMessage(out)
		}

		caps := map[string]capabilityEntryJSON{
			"rewritten": {State: domain.CapabilityAnswerNo, Kind: "unavailable", Reason: ptrOf("offline"), ReasonCode: ptrOf(string(domain.NoticeNoActiveConnector)), Level: domain.CapabilityLevelSession},
			"untouched": {State: domain.CapabilityAnswerYes, Kind: "available", Level: domain.CapabilityLevelMachine},
		}
		wantBytes, err := json.Marshal(legacyRewrite(caps))
		if err != nil {
			t.Fatal(err)
		}
		gotBytes, err := json.Marshal(rewriteCapabilityReasonNotDeclared(caps))
		if err != nil {
			t.Fatal(err)
		}
		if string(gotBytes) != string(wantBytes) {
			t.Fatalf("rewriteCapabilityReasonNotDeclared = %s, want %s", gotBytes, wantBytes)
		}

		wantNil, _ := json.Marshal(legacyRewrite(map[string]capabilityEntryJSON(nil)))
		gotNil, _ := json.Marshal(rewriteCapabilityReasonNotDeclared(nil))
		if string(gotNil) != string(wantNil) {
			t.Fatalf("nil rewrite = %s, want %s", gotNil, wantNil)
		}
	})

	t.Run("uiQuotaHistoryPoint", func(t *testing.T) {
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
