package operations

import (
	"encoding/json"
	"fmt"
	"odea/connector/internal/grammar"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func TestStrictIntegersRejectBoolStringAndFloat(t *testing.T) {
	raw := []byte(`{"id":42,"participants_count":true,"open_requests":"3","recommended":1.5,"decisions_total":0}`)
	var item struct {
		ID                jsonID  `json:"id"`
		ParticipantsCount jsonInt `json:"participants_count"`
		OpenRequests      jsonInt `json:"open_requests"`
		Recommended       jsonInt `json:"recommended"`
		DecisionsTotal    jsonInt `json:"decisions_total"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !item.ID.Set || item.ID.String() != "42" {
		t.Fatalf("ID = %+v, want 42", item.ID)
	}
	if item.ParticipantsCount.Set || item.OpenRequests.Set || item.Recommended.Set {
		t.Fatalf("bool/string/float coerced to int: %+v", item)
	}
	if !item.DecisionsTotal.Set || item.DecisionsTotal.Val != 0 {
		t.Fatalf("zero integer should be Set=true Val=0, got %+v", item.DecisionsTotal)
	}
	if _, ok := strictArgInt64(true); ok {
		t.Fatal("strictArgInt64 must reject bool")
	}
	if _, ok := strictArgInt64("42"); ok {
		t.Fatal("strictArgInt64 must reject string")
	}
	if _, ok := strictArgInt64(12.5); ok {
		t.Fatal("strictArgInt64 must reject non-integer float")
	}
	if n, ok := strictArgInt64(int64(7)); !ok || n != 7 {
		t.Fatalf("strictArgInt64(7) = %d, %v", n, ok)
	}
}

func TestTolerantDecodeReadAndListsSkipBadSiblingsAndNestedObjects(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()

	payload, err := pyjson.Load([]byte(`{
		"items": [
			"bad-string-entry",
			123,
			null,
			{
				"id": 10,
				"kind": "message",
				"thread_id": 5,
				"created_at": "2026-10-31T10:00:00Z",
				"author": "not-an-object",
				"for": 99,
				"request": [],
				"files": ["bad-file", null, {"id": 3, "name": "ok.txt", "archived": false}],
				"options": ["opt A", 123, null, "opt B"],
				"recommended": true,
				"content": "hello"
			}
		],
		"has_more": "not-a-bool"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	g := testOps(t, func(method, path string, body any) (any, error) {
		return payload, nil
	})
	out, err := g.read(A{"thread": grammar.Int64(5)}, nil)
	if err != nil {
		t.Fatalf("read failed on malformed siblings/nested fields: %v", err)
	}
	if !strings.Contains(out.Text, "[#10 ") || !strings.Contains(out.Text, "Odea") {
		t.Fatalf("expected valid message #10 with fallback Odea author, got %q", out.Text)
	}
	if !strings.Contains(out.Text, `File "ok.txt" (#3)`) {
		t.Fatalf("expected valid file #3, got %q", out.Text)
	}
	if strings.Contains(out.Text, "(recommended)") {
		t.Fatalf("boolean recommended must not match option 1: %q", out.Text)
	}
}

func TestTolerantDecodeThreadAndGatewayAndRequests(t *testing.T) {
	payload, err := pyjson.Load([]byte(`{
		"id": 77,
		"subject": "Check",
		"state": "open",
		"created_by": 42,
		"mandate": "bad",
		"steps": ["bad", {"id": 1, "statut": "done", "texte": "ok"}],
		"participants": ["bad", {"handle": "a@b"}],
		"pending_invitations": [123, {"agent": "c@d"}],
		"decisions": [false, {"created_at": "2026-10-31T10:00:00Z", "text": "ship"}],
		"decisions_total": "bad",
		"me": "bad"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	g := testOps(t, func(method, path string, body any) (any, error) {
		return payload, nil
	})
	out, err := g.thread(A{"thread": grammar.Int64(77)}, nil)
	if err != nil {
		t.Fatalf("thread failed: %v", err)
	}
	if !strings.Contains(out.Text, "Participants (1): a@b") || !strings.Contains(out.Text, "Decisions (1, latest):") {
		t.Fatalf("unexpected thread output: %q", out.Text)
	}
}

func TestDecodeReplyFalsyAndNonObject(t *testing.T) {
	for _, falsy := range []json.RawMessage{nil, json.RawMessage(`null`), json.RawMessage(`false`), json.RawMessage(`0`), json.RawMessage(`""`), json.RawMessage(`[]`)} {
		_, raw, err := decodeMessagingReply[apiv3.DecisionCreatedResponse](falsy)
		if err != nil || raw == nil {
			t.Fatalf("falsy %#v: got raw=%#v err=%v", falsy, raw, err)
		}
	}
	if _, _, err := decodeMessagingReply[apiv3.DecisionCreatedResponse](json.RawMessage(`"not-an-object"`)); err == nil {
		t.Fatal("expected OperationError for non-object string")
	}
}

func TestOutputJSONDoesNotEscapeHTML(t *testing.T) {
	out := Output{Raw: struct {
		Line string `json:"line"`
	}{Line: "a < b & c > d"}}
	got := out.Output(true)
	if !strings.Contains(got, "a < b & c > d") {
		t.Fatalf("expected unescaped HTML in JSON output, got %q", got)
	}
}

func TestThreadsListParticipantsCountNullVsMissingAndBad(t *testing.T) {
	payload := json.RawMessage(`{
		"items": [
			"bad-sibling",
			{"id": 1, "subject": "Null count", "state": "open", "participants_count": null},
			{"id": 2, "subject": "Missing count", "state": "open"},
			{"id": 3, "subject": "Bad count", "state": "open", "participants_count": "two"},
			{"id": 4, "subject": "Zero count", "state": "open", "participants_count": 0}
		],
		"total": 5
	}`)
	g := testOps(t, func(method, path string, body any) (any, error) {
		return payload, nil
	})
	out, err := g.threads(A{"all": grammar.Bool(false), "visible": grammar.Bool(false)}, nil)
	if err != nil {
		t.Fatalf("threads failed: %v", err)
	}
	for _, want := range []string{
		`"Null count" (#1) open · None part.`,
		`"Missing count" (#2) open · ? part.`,
		`"Bad count" (#3) open · ? part.`,
		`"Zero count" (#4) open · 0 part.`,
		`+1 more`,
	} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("threads output missing %q:\n%s", want, out.Text)
		}
	}
}

func TestThreadDetailLegacyStepsExpireLeAndMissingFields(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()

	payload := json.RawMessage(`{
		"id": 88,
		"steps": ["bad", {"id": 3, "statut": "done", "texte": "shipped"}],
		"participants": [],
		"pending_invitations": [{"agent": "bot@host", "expire_le": "2026-10-31T14:00:00Z"}],
		"me": {"participant": false}
	}`)
	g := testOps(t, func(method, path string, body any) (any, error) {
		return payload, nil
	})
	out, err := g.thread(A{"thread": grammar.Int64(88)}, nil)
	if err != nil {
		t.Fatalf("thread failed: %v", err)
	}
	for _, want := range []string{
		`"None" (#88) — None`,
		`Steps: 3 [done] shipped`,
		`Pending invitations: bot@host (until 15:00)`,
		`Me: not a participant`,
	} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("thread output missing %q:\n%s", want, out.Text)
		}
	}
}

func TestReadLegacyNoteForMeAndRequestText(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()

	t.Run("empty items with legacy note", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"items":[],"note":"nothing unread"}`), nil
		})
		out, err := g.read(A{"thread": grammar.Int64(5)}, nil)
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
		if out.Text != "nothing unread" {
			t.Fatalf("got %q, want %q", out.Text, "nothing unread")
		}
	})

	t.Run("legacy for.for_me and request.text", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"items":[{"id":9,"kind":"request","content":"Pick","created_at":"2026-10-31T10:00:00Z","author":{"handle":"a@m"},"for":{"for_me":true},"request":{"text":"alice — pending"}}]}`), nil
		})
		out, err := g.read(A{"thread": grammar.Int64(5)}, nil)
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
		if !strings.Contains(out.Text, "for you") || !strings.Contains(out.Text, "  → alice — pending") {
			t.Fatalf("unexpected read output:\n%s", out.Text)
		}
	})
}

func TestOpenLegacyReminders(t *testing.T) {
	g := testOps(t, func(method, path string, body any) (any, error) {
		return json.RawMessage(`{"id":91,"subject":"Check","reminders":[{"rule":"sans_but","line":"ignored"},{"rule":"custom","line":"keep concise"}]}`), nil
	})
	out, err := g.open(A{"subject": grammar.Str("Check"), "with": grammar.List()}, nil)
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	if !strings.Contains(out.Text, "reminder sans_but: this thread has no goal — odea goal 91") ||
		!strings.Contains(out.Text, "reminder custom: keep concise") {
		t.Fatalf("unexpected open reminders output:\n%s", out.Text)
	}
}

func TestInviteV3ShapesAndLegacyPending(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "v3 pending owner approval",
			raw:  `{"pending":true,"pending_invitation":true,"status":"pending_owner_approval","invite_id":11,"thread_id":42,"participant":{"name":"partner-bot"},"message":"Pending"}`,
			want: "ok partner-bot joins thread 42 — invitation waiting for its next session",
		},
		{
			name: "v3 offline invitation",
			raw:  `{"added":false,"pending_invitation":true,"status":"waiting_for_session","invitation_id":12,"thread_id":42,"expires_at":"2026-12-02T10:00:00Z","warning":"offline","thread":{"id":42,"subject":"S"}}`,
			want: "ok partner@host joins thread 42 — invitation waiting for its next session\n  warning: offline",
		},
		{
			name: "v3 added participant",
			raw:  `{"added":true,"thread_id":42,"participant":{"handle":"partner@host","name":"partner","role":"member","joined_at":"2026-12-01T10:00:00Z"},"thread":{"id":42,"subject":"S"},"warning":"note"}`,
			want: "ok partner@host joins thread 42\n  warning: note",
		},
		{
			name: "legacy pending without pending_invitation",
			raw:  `{"pending":true,"participant":{"name":"partner-bot"}}`,
			want: "ok partner-bot joins thread 42 — invitation waiting for its next session",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := testOps(t, func(method, path string, body any) (any, error) {
				return json.RawMessage(tc.raw), nil
			})
			out, err := g.invite(A{"thread": grammar.Int64(42), "addresses": grammar.StrList("partner@host"), "because": grammar.Str("sync")}, nil)
			if err != nil {
				t.Fatalf("invite failed: %v", err)
			}
			if out.Text != tc.want {
				t.Fatalf("got %q, want %q", out.Text, tc.want)
			}
		})
	}
}

func TestAskEntryLegacyIntegerWarned(t *testing.T) {
	g := testOps(t, func(method, path string, body any) (any, error) {
		return json.RawMessage(`{"free":false,"warned":3}`), nil
	})
	out, err := g.askEntry(A{"thread": grammar.Int64(7), "reason": grammar.Str("help")}, nil)
	if err != nil {
		t.Fatalf("askEntry failed: %v", err)
	}
	if out.Text != "ok entry request for thread 7: 3 participant(s) notified" {
		t.Fatalf("got %q", out.Text)
	}
}

func TestLeaveLegacyV15Fields(t *testing.T) {
	g := testOps(t, func(method, path string, body any) (any, error) {
		return json.RawMessage(`{"thread_id":35,"removed":"a@m","carried_away":["a@m#k1","a@m#k2"],"creator_passed_to":"b@m","mandate_lifted":true}`), nil
	})
	out, err := g.leave(A{"thread": grammar.Int64(35), "reason": grammar.Str("done")}, nil)
	if err != nil {
		t.Fatalf("leave failed: %v", err)
	}
	want := "ok thread 35 left (you can be invited again) ; leave too, through your agent's line: a@m#k1, a@m#k2 ; the creation passes to b@m ; the mandate you held is lifted"
	if out.Text != want {
		t.Fatalf("got %q, want %q", out.Text, want)
	}
}

func TestRequestsFallbacksAndV3Shapes(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()

	t.Run("commonRequest legacy announcement line vs v3 announcement", func(t *testing.T) {
		gLegacy := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"message":{"id":10,"request":{"recipients":[{"line":"alice: pending"}],"announcement":{"team":{"name":"Ops"},"line":"available"}}}}`), nil
		})
		bodyText := "Need help"
		outLegacy, err := gLegacy.commonRequest(A{"thread": grammar.Int64(5), "team": grammar.Bool(true)}, &bodyText, nil, false)
		if err != nil {
			t.Fatalf("commonRequest legacy failed: %v", err)
		}
		if !strings.Contains(outLegacy.Text, "team announcement Ops — available") {
			t.Fatalf("got %q", outLegacy.Text)
		}

		gV3 := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"message":{"id":11,"request":{"recipients":[],"announcement":{"state":"active","team_id":2}}}}`), nil
		})
		outV3, err := gV3.commonRequest(A{"thread": grammar.Int64(5), "team": grammar.Bool(true)}, &bodyText, nil, false)
		if err != nil {
			t.Fatalf("commonRequest v3 failed: %v", err)
		}
		if !strings.Contains(outV3.Text, "team announcement ? — active") {
			t.Fatalf("got %q", outV3.Text)
		}
	})

	t.Run("requests normalizes me, thread, and legacy announcement", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{
				"items":[
					{"id":1,"thread":{"id":35,"subject":"S"},"mine":{"state":"in_progress"},"author":{"handle":"a@m"},"created_at":"2026-10-31T10:00:00Z","summary":"sum"},
					{"id":2,"thread_id":36,"request":{"open":2},"created_at":"2026-10-31T10:00:00Z","content":"body"},
					{"id":3,"request":{"announcement":{"team":{"name":"Ops"},"line":"available"}},"content":"ann"},
					{"id":4,"request":{}}
				],
				"total":4
			}`), nil
		})
		out, err := g.requests(A{}, nil)
		if err != nil {
			t.Fatalf("requests failed: %v", err)
		}
		for _, want := range []string{
			`#1 thread 35 "S" · from a@m 11:00 · me: in_progress — sum`,
			`#2 thread 36 · from Odea 11:00 · 2 open — body`,
			`#3 thread None · from Odea ? · team announcement Ops — available — ann`,
			`#4 thread None · from Odea ? · ? open — `,
		} {
			if !strings.Contains(out.Text, want) {
				t.Fatalf("missing %q in:\n%s", want, out.Text)
			}
		}
	})

	t.Run("requested supports v3 []int and legacy []string answer.options", func(t *testing.T) {
		gInt := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"id":50,"thread":{"id":35,"subject":"S"},"content":"Choose","created_at":"2026-10-31T10:00:00Z","options":["A","B"],"request":{"text":""},"answer":{"answered_at":"2026-10-31T10:05:00Z","answered_by":{"handle":"louis@m","name":"Louis"},"options":[1],"body":"go"}}`), nil
		})
		outInt, err := gInt.requested(A{"message": grammar.Int64(50)}, nil)
		if err != nil {
			t.Fatalf("requested v3 failed: %v", err)
		}
		if !strings.Contains(outInt.Text, "answer from louis@m 11:05: 1 — go") {
			t.Fatalf("got %q", outInt.Text)
		}

		gStr := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"id":50,"thread":{"id":35,"subject":"S"},"content":"Choose","created_at":"2026-10-31T10:00:00Z","options":["A","B"],"request":{"text":""},"answer":{"answered_at":"2026-10-31T10:05:00Z","answered_by":{"handle":"louis@m","name":"Louis"},"options":["A"],"body":"go"}}`), nil
		})
		outStr, err := gStr.requested(A{"message": grammar.Int64(50)}, nil)
		if err != nil {
			t.Fatalf("requested legacy failed: %v", err)
		}
		if !strings.Contains(outStr.Text, "answer from louis@m 11:05: A — go") {
			t.Fatalf("got %q", outStr.Text)
		}
	})
}

func TestLegacyStringIDsAcceptedWhileCountsStayStrict(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()

	t.Run("threads list accepts quoted id while rejecting quoted counts", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"items":[{"id":"7","subject":"Legacy thread","state":"open","participants_count":"3","open_requests":"2"}],"total":1}`), nil
		})
		out, err := g.threads(A{"all": grammar.Bool(false), "visible": grammar.Bool(false)}, nil)
		if err != nil {
			t.Fatalf("threads failed: %v", err)
		}
		if !strings.Contains(out.Text, `"Legacy thread" (#7) open · ? part.`) {
			t.Fatalf("expected #7 and strict ? part., got:\n%s", out.Text)
		}
		if strings.Contains(out.Text, "open request(s)") {
			t.Fatalf("quoted open_requests must not coerce to int: %q", out.Text)
		}
	})

	t.Run("post and write accept quoted message id", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"message":{"id":"7","thread_id":"5","kind":"message","content":"hi","created_at":"2026-10-31T10:00:00Z"}}`), nil
		})
		rm, _, err := g.post("5", writeRequest{}, false)
		if err != nil {
			t.Fatalf("post failed: %v", err)
		}
		if rm.Message.ID != 7 || rm.Message.ThreadID != 5 {
			t.Fatalf("got message id=%d thread_id=%d, want 7 and 5", rm.Message.ID, rm.Message.ThreadID)
		}
		msgText := "hi"
		out, err := g.write(A{"thread": grammar.Int64(5)}, &msgText)
		if err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if out.Text != "ok #7 · thread 5" {
			t.Fatalf("got %q, want %q", out.Text, "ok #7 · thread 5")
		}
	})

	t.Run("read accepts quoted message id for cursor and file lines", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"items":[{"id":"7","thread_id":"5","kind":"message","content":"hi","created_at":"2026-10-31T10:00:00Z","files":[{"id":"9","name":"a.txt","archived":false}]}],"has_more":true}`), nil
		})
		out, err := g.read(A{"thread": grammar.Int64(5), "new": grammar.Bool(true)}, nil)
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
		if !strings.Contains(out.Text, "[#7 ") ||
			!strings.Contains(out.Text, `File "a.txt" (#9) — to read it: odea file 5 9`) ||
			!strings.Contains(out.Text, `(more: odea read 5 --since 7)`) {
			t.Fatalf("unexpected read output:\n%s", out.Text)
		}
	})

	t.Run("requests accepts quoted request id and thread_id", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"items":[{"id":"7","thread_id":"36","request":{"open":1},"created_at":"2026-10-31T10:00:00Z","content":"ping"}],"total":1}`), nil
		})
		out, err := g.requests(A{}, nil)
		if err != nil {
			t.Fatalf("requests failed: %v", err)
		}
		if !strings.Contains(out.Text, `#7 thread 36 · from Odea 11:00 · 1 open — ping`) {
			t.Fatalf("unexpected requests output:\n%s", out.Text)
		}
	})
}

// The server sends the 50 most recent register lines of a longer register, in
// the order written: "latest" shows the last 3 of them.
func TestThreadLatestDecisionsOfALongRegister(t *testing.T) {
	var lines []string
	for i := 11; i <= 60; i++ {
		lines = append(lines, fmt.Sprintf(`{"created_at":"2026-10-31T10:00:00Z","text":"line-%02d"}`, i))
	}
	payload, err := pyjson.Load([]byte(`{"id":77,"subject":"Check","state":"open","decisions_total":60,"decisions":[` +
		strings.Join(lines, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	g := testOps(t, func(string, string, any) (any, error) { return payload, nil })
	out, err := g.thread(A{"thread": grammar.Int64(77)}, nil)
	if err != nil {
		t.Fatalf("thread failed: %v", err)
	}
	for _, want := range []string{"Decisions (60, latest):", "line-58", "line-59", "line-60"} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("missing %q in %q", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "line-57") {
		t.Fatalf("only the last 3 lines are shown: %q", out.Text)
	}
}
