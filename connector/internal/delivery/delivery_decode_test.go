package delivery

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
)

type memoryRoundTripper func(*http.Request) (*http.Response, error)

func (f memoryRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func withMemoryDeliveryCallRaw(t *testing.T, handler func(*http.Request) (int, string)) CallRaw {
	t.Helper()
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", memoryRoundTripper(func(r *http.Request) (*http.Response, error) {
		status, body := handler(r)
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}))
	cl := api.New("memory://odea.invalid", "tok")
	cl.Ordered = true
	return func(method, path string, body any, timeout time.Duration, session int64) ([]byte, any, error) {
		cl.Timeout = timeout
		sess := ""
		if session != 0 {
			sess = "61"
		}
		return cl.DoRaw(method, path, body, sess)
	}
}

func assertWaitPagesParity(t *testing.T, label string, got, want []decodedWaitPage) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s page count = %d, want %d", label, len(got), len(want))
	}
	for i := range want {
		if got[i].sessionID != want[i].sessionID {
			t.Fatalf("%s page[%d].sessionID = %d, want %d", label, i, got[i].sessionID, want[i].sessionID)
		}
		if len(got[i].items) != len(want[i].items) {
			t.Fatalf("%s page[%d].items len = %d, want %d", label, i, len(got[i].items), len(want[i].items))
		}
		for j := range want[i].items {
			g, w := got[i].items[j], want[i].items[j]
			if (g.err != nil) != (w.err != nil) {
				t.Fatalf("%s page[%d].item[%d].err = %v, want %v", label, i, j, g.err, w.err)
			}
			if g.err != nil {
				continue
			}
			if !reflect.DeepEqual(g.msg, w.msg) {
				t.Fatalf("%s page[%d].item[%d] fields mismatch:\n got: %#v\nwant: %#v", label, i, j, g.msg, w.msg)
			}
			for _, access := range []string{"commande", "api"} {
				if gf, wf := Format(g.msg, true, true, access), Format(w.msg, true, true, access); gf != wf {
					t.Fatalf("%s page[%d].item[%d] Format(%s) mismatch:\n got: %q\nwant: %q", label, i, j, access, gf, wf)
				}
			}
		}
	}
}

func TestDecodeConnectorWaitTolerance(t *testing.T) {
	boolPtr := func(b bool) *bool { return &b }
	cases := []struct {
		name      string
		raw       string
		wantRej   []decodedWaitRejection
		wantPages []decodedWaitPage
	}{
		{
			name: "canonical_breadcrumb_message_and_rejected_with_extra_fields",
			raw: `{
				"extra_top": true,
				"sessions": [{
					"session_id": 61,
					"extra_page": 1,
					"items": [
						{
							"kind": "breadcrumb",
							"cursor": "0.11",
							"extra_item": "x",
							"breadcrumb": {
								"id": 11,
								"kind": "life_sign",
								"line": "alive",
								"created_at": "2026-12-20T12:00:00Z",
								"thread": {"id": 5, "subject": "Topic", "extra_th": 2},
								"from": {"handle": "bob@m", "name": "Bob"}
							}
						},
						{
							"kind": "breadcrumb",
							"cursor": "0.12",
							"breadcrumb": {
								"id": 12,
								"kind": "invitation",
								"line": "joined",
								"created_at": "2026-12-20T12:00:00Z",
								"thread": {"id": 5, "subject": "Topic"},
								"from": {"handle": null, "external": true, "name": "Guest"},
								"external": true
							}
						},
						{
							"kind": "message",
							"cursor": "15.12",
							"message": {
								"id": 15,
								"kind": "request",
								"content": "please check",
								"created_at": "2026-12-20T12:01:00Z",
								"thread": {"id": 5, "subject": "Topic"},
								"author": {"name": "Bob", "agent_type": "codex", "handle": "bob@m", "session_code": "ab12", "session_role": "dev"},
								"files": [{"id": 7, "name": "note.txt", "content_type": "text/plain", "size_bytes": 12, "archived": false}],
								"request": {"for_me": true},
								"reply_to": 10,
								"answered_request": true
							}
						},
						{
							"kind": "message",
							"cursor": "16.12",
							"message": {
								"id": 16,
								"kind": "system",
								"content": "closed",
								"created_at": "2026-12-20T12:02:00Z",
								"thread": {"id": 5, "subject": "Topic"},
								"author": null
							}
						}
					]
				}],
				"rejected": [
					{"session_id": 62, "code": "future_rej", "cause": "Future cause.", "successor": 99, "extra": 1},
					{"session_id": 63, "code": "invalid_cursor", "cause": "Bad cursor."}
				],
				"actions": [],
				"woken": true,
				"to_reread": false,
				"server_time": "2026-12-20T12:02:01Z"
			}`,
			wantRej: []decodedWaitRejection{
				{sessionID: 62, code: "future_rej", cause: "Future cause."},
				{sessionID: 63, code: "invalid_cursor", cause: "Bad cursor."},
			},
			wantPages: []decodedWaitPage{{
				sessionID: 61,
				items: []normalizedItem{
					{msg: Message{Kind: "ariane", Cursor: "0.11", ID: "ariane-11", Thread: "5", Subject: "Topic", Author: "bob@m", Content: "alive", CreatedAt: "2026-12-20T12:00:00Z", BreadcrumbKind: "life sign"}},
					{msg: Message{Kind: "ariane", Cursor: "0.12", ID: "ariane-12", Thread: "5", Subject: "Topic", Author: "Guest", Content: "joined", CreatedAt: "2026-12-20T12:00:00Z", BreadcrumbKind: "invitation"}},
					{msg: Message{Kind: "message", Cursor: "15.12", ID: "15", Thread: "5", Subject: "Topic", Author: "bob@m", Code: "ab12", Role: "dev", Content: "please check", CreatedAt: "2026-12-20T12:01:00Z", Request: &MessageRequest{Present: true, ForMe: true}, Files: []MessageFile{{ID: "7", Name: "note.txt"}}, AuthorType: "codex", ReplyTo: 10, AnsweredRequest: true}},
					{msg: Message{Kind: "message", Cursor: "16.12", ID: "16", Thread: "5", Subject: "Topic", Author: "Odea", Content: "closed", CreatedAt: "2026-12-20T12:02:00Z", System: true}},
				},
			}},
		},
		{
			name:    "file_only_message_empty_content",
			raw:     `{"sessions":[{"session_id":61,"items":[{"kind":"message","cursor":"17.0","message":{"id":17,"kind":"message","content":"","created_at":"t","thread":{"id":5,"subject":"S"},"author":{"handle":"bob@m"},"files":[{"id":8,"name":"a.txt","content_type":"text/plain","size_bytes":1,"archived":false}]}}]}],"rejected":[]}`,
			wantRej: []decodedWaitRejection{},
			wantPages: []decodedWaitPage{{
				sessionID: 61,
				items: []normalizedItem{
					{msg: Message{Kind: "message", Cursor: "17.0", ID: "17", Thread: "5", Subject: "S", Author: "bob@m", Content: "", CreatedAt: "t", Files: []MessageFile{{ID: "8", Name: "a.txt"}}}},
				},
			}},
		},
		{
			name: "legacy_for_announcement_and_external_object",
			raw: `{
				"sessions": [{
					"session_id": 61,
					"items": [{
						"kind": "message",
							"cursor": "18.0",
							"message": {
								"id": 18,
								"kind": "request",
								"content": "who takes this?",
								"created_at": "t",
								"thread": {"id": 5, "subject": "S"},
								"author": {"handle": "alice@m"},
								"for": {"handle": "bob@m", "for_me": false},
								"external": {"name": "Alice", "team": "Core"},
								"request": {"for_me": false, "targets": ["bob@m"], "announcement": {"team": {"name": "Core"}, "state": "open", "line": "to take"}}
							}
						}
					]
				}],
				"rejected": []
			}`,
			wantRej: []decodedWaitRejection{},
			wantPages: []decodedWaitPage{{
				sessionID: 61,
				items: []normalizedItem{
					{msg: Message{
						Kind:      "message",
						Cursor:    "18.0",
						ID:        "18",
						Thread:    "5",
						Subject:   "S",
						Author:    "alice@m",
						Content:   "who takes this?",
						CreatedAt: "t",
						For:       &MessagePurpose{ForMe: boolPtr(false), Handle: "bob@m"},
						External:  &MessageExternal{Name: "Alice", Team: "Core"},
						Request:   &MessageRequest{Present: true, Targets: []string{"bob@m"}, Announcement: &MessageAnnouncement{TeamName: "Core", State: "open", Line: "to take"}},
					}},
				},
			}},
		},
		{
			name: "absent_null_zero_and_wrong_types",
			raw: `{
				"sessions": [
					{"session_id": 61, "items": [
						{"kind": "message", "cursor": "19.0", "message": {"id": 19, "kind": "message", "created_at": "t", "thread": {"id": 5, "subject": "S"}, "author": {"handle": "a@m"}}},
						{"kind": "message", "cursor": "20.0", "message": {"id": 20, "kind": "message", "content": null, "created_at": "t", "thread": {"id": 5, "subject": "S"}, "author": {}}},
						{"kind": "message", "cursor": "21.0", "message": {"id": 21, "kind": "message", "content": "ok", "created_at": "t", "thread": {"id": 5, "subject": "S"}, "author": {"extra": 1}}},
						"noise"
					]},
					{"session_id": 0, "items": null}
				],
				"rejected": [
					{"session_id": 64, "code": null, "cause": null},
					{"session_id": "bad", "code": "unknown", "cause": "x"}
				]
			}`,
			wantRej: []decodedWaitRejection{
				{sessionID: 64, code: "None", cause: "None"},
				{sessionID: 0, code: "unknown", cause: "x"},
			},
			wantPages: []decodedWaitPage{
				{
					sessionID: 61,
					items: []normalizedItem{
						{err: &ErrUnreadable{What: "content"}},
						{msg: Message{Kind: "message", Cursor: "20.0", ID: "20", Thread: "5", Subject: "S", Author: "Odea", Content: "None", CreatedAt: "t", System: true}},
						{msg: Message{Kind: "message", Cursor: "21.0", ID: "21", Thread: "5", Subject: "S", Author: "Odea", Content: "ok", CreatedAt: "t"}},
						{err: &ErrUnreadable{What: "an object is expected"}},
					},
				},
				{sessionID: 0, items: []normalizedItem{}},
			},
		},
		{
			name:      "null_and_wrong_top_level_shapes",
			raw:       `{"sessions":null,"rejected":null}`,
			wantRej:   []decodedWaitRejection{},
			wantPages: []decodedWaitPage{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := decodeTestAny(t, tc.raw)
			newRej, newPages := decodeConnectorWait([]byte(tc.raw), parsed)
			if !reflect.DeepEqual(newRej, tc.wantRej) {
				t.Fatalf("rejections with parsed mismatch:\n got: %#v\nwant: %#v", newRej, tc.wantRej)
			}
			assertWaitPagesParity(t, "pages with parsed", newPages, tc.wantPages)

			rawOnlyRej, rawOnlyPages := decodeConnectorWait([]byte(tc.raw), nil)
			if !reflect.DeepEqual(rawOnlyRej, tc.wantRej) {
				t.Fatalf("rejections raw-only mismatch:\n got: %#v\nwant: %#v", rawOnlyRej, tc.wantRej)
			}
			assertWaitPagesParity(t, "pages raw-only", rawOnlyPages, tc.wantPages)

			parsedOnlyRej, parsedOnlyPages := decodeConnectorWait(nil, parsed)
			if !reflect.DeepEqual(parsedOnlyRej, tc.wantRej) {
				t.Fatalf("rejections parsed-only mismatch:\n got: %#v\nwant: %#v", parsedOnlyRej, tc.wantRej)
			}
			assertWaitPagesParity(t, "pages parsed-only", parsedOnlyPages, tc.wantPages)
		})
	}
}

func TestDecodeConnectorAcksTolerance(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []decodedAckEntry
	}{
		{
			name: "canonical_taken_and_unknown_code",
			raw:  `{"extra":1,"acks":[{"session_id":61,"taken":true,"cursor":"15.12","extra":2},{"session_id":62,"taken":false,"code":"future_code","cause":"Future cause."},{"session_id":63,"taken":false,"code":"invalid_cursor","cause":"Bad."}]}`,
			want: []decodedAckEntry{
				{sessionID: 61, idLabel: "61", taken: true, code: "None", cause: "None"},
				{sessionID: 62, idLabel: "62", taken: false, code: "future_code", cause: "Future cause."},
				{sessionID: 63, idLabel: "63", taken: false, code: "invalid_cursor", cause: "Bad."},
			},
		},
		{
			name: "absent_null_and_truthy_variants",
			raw:  `{"acks":[{"session_id":1},{"session_id":2,"taken":null,"code":null,"cause":null},{"session_id":3,"taken":0,"code":"c3","cause":"r3"},{"session_id":4,"taken":1},{"session_id":5,"taken":"yes"}]}`,
			want: []decodedAckEntry{
				{sessionID: 1, idLabel: "1", taken: false, code: "None", cause: "None"},
				{sessionID: 2, idLabel: "2", taken: false, code: "None", cause: "None"},
				{sessionID: 3, idLabel: "3", taken: false, code: "c3", cause: "r3"},
				{sessionID: 4, idLabel: "4", taken: true, code: "None", cause: "None"},
				{sessionID: 5, idLabel: "5", taken: true, code: "None", cause: "None"},
			},
		},
		{
			name: "zero_and_non_integer_session_ids",
			raw:  `{"acks":["noise",{"session_id":0,"taken":false,"code":"unknown","cause":"missing"},{"session_id":"abc","taken":true}]}`,
			want: []decodedAckEntry{
				{sessionID: 0, idLabel: "None", taken: false, code: "None", cause: "None"},
				{sessionID: 0, idLabel: "0", taken: false, code: "unknown", cause: "missing"},
				{sessionID: 0, idLabel: "abc", taken: true, code: "None", cause: "None"},
			},
		},
		{
			name: "null_acks",
			raw:  `{"acks":null}`,
			want: []decodedAckEntry{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := decodeTestAny(t, tc.raw)
			if got := decodeConnectorAcks([]byte(tc.raw), parsed); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("acks mismatch:\n got: %#v\nwant: %#v", got, tc.want)
			}
			if got := decodeConnectorAcks(nil, parsed); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("acks parsed-only mismatch:\n got: %#v\nwant: %#v", got, tc.want)
			}
		})
	}
}

func TestDecodeClaimAndPendingTolerance(t *testing.T) {
	claimCases := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "connector", raw: `{"ok":true,"session_id":61,"deliverer":"connector","claimed_at":"2026-12-20T12:00:00Z","extra":1}`, want: true},
		{name: "future_deliverer", raw: `{"ok":true,"session_id":61,"deliverer":"future_deliverer"}`, want: false},
		{name: "null_deliverer", raw: `{"deliverer":null}`, want: false},
		{name: "absent_deliverer", raw: `{}`, want: false},
		{name: "wrong_type_deliverer", raw: `{"deliverer":123}`, want: false},
	}
	for _, tc := range claimCases {
		t.Run("claim_"+tc.name, func(t *testing.T) {
			parsed := decodeTestAny(t, tc.raw)
			if got := decodeClaimDeliverer([]byte(tc.raw), parsed); got != tc.want {
				t.Fatalf("decodeClaimDeliverer = %v, want %v", got, tc.want)
			}
			if got := decodeClaimDeliverer(nil, parsed); got != tc.want {
				t.Fatalf("decodeClaimDeliverer(parsed) = %v, want %v", got, tc.want)
			}
		})
	}

	pendingCases := []struct {
		name   string
		raw    string
		wantID int64
		wantOK bool
	}{
		{name: "positive", raw: `{"line_id":42,"extra":1}`, wantID: 42, wantOK: true},
		{name: "zero", raw: `{"line_id":0}`, wantID: 0, wantOK: true},
		{name: "null", raw: `{"line_id":null}`, wantID: 0, wantOK: false},
		{name: "absent", raw: `{}`, wantID: 0, wantOK: false},
		{name: "string", raw: `{"line_id":"42"}`, wantID: 0, wantOK: false},
		{name: "bool", raw: `{"line_id":true}`, wantID: 0, wantOK: false},
		{name: "float", raw: `{"line_id":42.5}`, wantID: 0, wantOK: false},
	}
	for _, tc := range pendingCases {
		t.Run("pending_"+tc.name, func(t *testing.T) {
			parsed := decodeTestAny(t, tc.raw)
			if id, ok := decodePendingLineID([]byte(tc.raw), parsed); id != tc.wantID || ok != tc.wantOK {
				t.Fatalf("decodePendingLineID = (%d, %v), want (%d, %v)", id, ok, tc.wantID, tc.wantOK)
			}
			if id, ok := decodePendingLineID(nil, parsed); id != tc.wantID || ok != tc.wantOK {
				t.Fatalf("decodePendingLineID(parsed) = (%d, %v), want (%d, %v)", id, ok, tc.wantID, tc.wantOK)
			}
		})
	}
}

func TestConnectorDeliveryViaMemoryHTTP(t *testing.T) {
	var acked bool
	var pendingSent bool
	callRaw := withMemoryDeliveryCallRaw(t, func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/api/v3/connector/sessions/61/delivery":
			return http.StatusOK, `{"ok":true,"session_id":61,"deliverer":"connector","claimed_at":"2026-12-20T12:00:00Z"}`
		case "/api/v3/connector/wait":
			return http.StatusOK, `{"sessions":[{"session_id":61,"items":[{"kind":"message","cursor":"15.0","message":{"id":15,"kind":"request","content":"check this","created_at":"2026-12-20T12:00:00Z","thread":{"id":5,"subject":"Topic"},"author":{"name":"Bob","agent_type":"codex","handle":"bob@m"},"request":{"for_me":true},"files":[{"id":7,"name":"plan.txt","content_type":"text/plain","size_bytes":10,"archived":false}]}}]}],"rejected":[{"session_id":99,"code":"session_ended","cause":"Ended."}],"actions":[],"woken":true,"to_reread":false,"server_time":"2026-12-20T12:00:01Z"}`
		case "/api/v3/connector/acks":
			acked = true
			return http.StatusOK, `{"acks":[{"session_id":61,"taken":true,"cursor":"15.0"}]}`
		case "/api/v3/connector/sessions/61/pending":
			pendingSent = true
			return http.StatusOK, `{"line_id":77}`
		default:
			t.Fatalf("unexpected HTTP %s %s", r.Method, r.URL.Path)
			return http.StatusNotFound, `{}`
		}
	})

	var journal []string
	tool := &fakeTool{name: "claude-code"}
	mach := fakeMachine{parents: map[int]int{999: 4242}}
	l := NewDeliverer(nil, []contract.Tool{tool}, mach)
	l.CallRaw = callRaw
	l.Journal = func(s string) { journal = append(journal, s) }

	res, err := l.ServeSignal(contract.Signal{
		Tool:          "claude-code",
		SessionID:     61,
		WithSessionID: true,
		Key:           "k1",
		PID:           4242,
		WithPID:       true,
		Access:        "commande",
	}, 999, true, false)
	if err != nil {
		t.Fatalf("ServeSignal: %v", err)
	}
	if !strings.HasPrefix(res, "delivered ") {
		t.Fatalf("ServeSignal = %q", res)
	}

	if !l.OneTurn() {
		t.Fatal("OneTurn = false, want true")
	}
	if !acked {
		t.Fatal("expected ack call after OneTurn")
	}
	if len(tool.opened) != 1 || len(tool.opened[0].depositedList) != 1 {
		t.Fatalf("unexpected deliveries: %+v", tool.opened)
	}
	gotText := tool.opened[0].depositedList[0]
	if !strings.Contains(gotText, "odea status 15 in_progress|done") || !strings.Contains(gotText, `File "plan.txt" (#7)`) {
		t.Fatalf("unexpected formatted delivery text: %q", gotText)
	}
	if s := l.ServedOf(61); s == nil || s.After != "15.0" {
		t.Fatalf("expected served session 61 cursor 15.0, got %+v", s)
	}

	s := l.ServedOf(61)
	s.waiting = &turnWait{announced: map[string]int64{}, remaining: map[int64]int{}}
	s.noteDeposited("15", deposited{thread: "5", message: true})
	l.announce(s, "5", []int64{15}, time.Unix(1700000000, 0).UTC())
	if !pendingSent || s.waiting.announced["15"] != 77 {
		t.Fatalf("announce did not record pending line 77: pendingSent=%v announced=%v journal=%v", pendingSent, s.waiting.announced, journal)
	}
}
