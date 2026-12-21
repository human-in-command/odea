package connector

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

func withMemoryConnectorEndpoint(t *testing.T, wantMethod, wantPath, raw string, fn func(*Connector, *[]string)) {
	t.Helper()
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		if r.Method != wantMethod || r.URL.Path != wantPath {
			t.Fatalf("unexpected request %s %s, want %s %s", r.Method, r.URL.Path, wantMethod, wantPath)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(raw)),
		}, nil
	}))
	var journal []string
	c := &Connector{
		Journal:    func(s string) { journal = append(journal, s) },
		token:      "tok",
		URL:        "memory://odea.invalid",
		rules:      &contract.Rules{Sessions: true},
		activities: map[string]activitySend{},
	}
	fn(c, &journal)
}

func TestSessionFoldersTolerance(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "canonical_with_extra_fields",
			raw:  `{"machine":"sentinel","folders":["/repo/a","/repo/b"],"extra":1}`,
			want: []string{"/repo/a", "/repo/b"},
		},
		{
			name: "empty_folders",
			raw:  `{"machine":"sentinel","folders":[]}`,
			want: nil,
		},
		{
			name: "null_folders_and_machine",
			raw:  `{"machine":null,"folders":null}`,
			want: nil,
		},
		{
			name: "absent_folders",
			raw:  `{}`,
			want: nil,
		},
		{
			name: "mixed_entries_skip_non_strings",
			raw:  `{"machine":"sentinel","folders":["/repo/a",123,null,{"bad":true},"/repo/b"]}`,
			want: []string{"/repo/a", "/repo/b"},
		},
		{
			name: "wrong_types_on_machine_and_folders",
			raw:  `{"machine":42,"folders":"not-an-array"}`,
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatalf("pyjson.Load: %v", err)
			}
			oldGot := decodeSessionFolders(nil, parsed)
			if !reflect.DeepEqual(oldGot, tc.want) {
				t.Fatalf("old reader = %#v, want %#v", oldGot, tc.want)
			}
			if newGot := decodeSessionFolders([]byte(tc.raw), parsed); !reflect.DeepEqual(newGot, oldGot) {
				t.Fatalf("new reader = %#v, old = %#v", newGot, oldGot)
			}
			withMemoryConnectorEndpoint(t, http.MethodGet, "/api/v3/connector/folders", tc.raw, func(c *Connector, journal *[]string) {
				got, ok := c.sessionFolders()
				if !ok {
					t.Fatal("expected ok=true")
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("folders = %#v, want %#v", got, tc.want)
				}
				if len(*journal) != 0 {
					t.Fatalf("unexpected journal: %v", *journal)
				}
			})
		})
	}
}

func TestSendMetricsTolerance(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	cases := []struct {
		name        string
		ids         []*int64
		raw         string
		wantKept    []string
		wantJournal []string
	}{
		{
			name:     "taken_true_with_observed_compactions_empty_and_populated_and_extra",
			ids:      []*int64{int64Ptr(1), int64Ptr(2)},
			raw:      `{"extra_top":1,"sessions":[{"session_id":1,"taken":true,"auto_handoff_triggered":true,"observed_compactions":[],"extra":2},{"session_id":2,"taken":true,"observed_compactions":[1,3]}]}`,
			wantKept: []string{"1", "2"},
		},
		{
			name:     "taken_true_with_observed_compactions_absent_null_or_wrong_type",
			ids:      []*int64{int64Ptr(1), int64Ptr(2), int64Ptr(3)},
			raw:      `{"sessions":[{"session_id":1,"taken":true},{"session_id":2,"taken":true,"observed_compactions":null,"auto_handoff_triggered":null},{"session_id":3,"taken":true,"observed_compactions":"bad"}]}`,
			wantKept: []string{"1", "2", "3"},
		},
		{
			name:        "unknown_code_read_as_is_and_known_codes",
			ids:         []*int64{int64Ptr(1), int64Ptr(2)},
			raw:         `{"sessions":[{"session_id":1,"taken":false,"code":"future_code","reason":"Future cause."},{"session_id":2,"taken":false,"code":"foreign_machine","reason":"Foreign."}]}`,
			wantKept:    nil,
			wantJournal: []string{"session 1 refused: future_code (Future cause.)", "session 2 refused: foreign_machine (Foreign.)"},
		},
		{
			name:        "absent_and_null_code_and_reason",
			ids:         []*int64{int64Ptr(1), int64Ptr(2)},
			raw:         `{"sessions":[{"session_id":1,"taken":false},{"session_id":2,"taken":false,"code":null,"reason":null}]}`,
			wantKept:    nil,
			wantJournal: []string{"session 1 refused: None (None)", "session 2 refused: None (None)"},
		},
		{
			name:        "taken_absent_null_and_wrong_types_match_pyjson_truthiness",
			ids:         []*int64{int64Ptr(1), int64Ptr(2), int64Ptr(3), int64Ptr(4), int64Ptr(5)},
			raw:         `{"sessions":[{"session_id":1,"code":"c1","reason":"r1"},{"session_id":2,"taken":null,"code":"c2","reason":"r2"},{"session_id":3,"taken":0,"code":"c3","reason":"r3"},{"session_id":4,"taken":1},{"session_id":5,"taken":"yes"}]}`,
			wantKept:    []string{"4", "5"},
			wantJournal: []string{"session 1 refused: c1 (r1)", "session 2 refused: c2 (r2)", "session 3 refused: c3 (r3)"},
		},
		{
			name:        "zero_session_id_and_list_isolation",
			ids:         []*int64{int64Ptr(0), int64Ptr(10)},
			raw:         `{"sessions":["noise",123,{"taken":false},{"session_id":0,"taken":false,"code":"unknown","reason":"missing"},{"session_id":10,"taken":true,"observed_compactions":[]}]}`,
			wantKept:    []string{"10"},
			wantJournal: []string{"session 0 refused: unknown (missing)"},
		},
		{
			name:     "null_sessions_keeps_batch",
			ids:      []*int64{int64Ptr(7)},
			raw:      `{"sessions":null}`,
			wantKept: []string{"7"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatalf("pyjson.Load: %v", err)
			}
			oldRef := decodeMetricAckRefusals(nil, parsed)
			newRef := decodeMetricAckRefusals([]byte(tc.raw), parsed)
			if !reflect.DeepEqual(newRef, oldRef) {
				t.Fatalf("new refusals = %#v, old = %#v", newRef, oldRef)
			}
			withMemoryConnectorEndpoint(t, http.MethodPut, "/api/v3/connector/sessions/metrics", tc.raw, func(c *Connector, journal *[]string) {
				var batch []*Item
				sentOnes := map[string]sentOk{}
				for _, id := range tc.ids {
					it := &Item{SessionID: id, Tool: "claude-code", Metrics: &Metrics{}}
					batch = append(batch, it)
				}
				if err := c.sendMetrics(batch, sentOnes, now); err != nil {
					t.Fatalf("sendMetrics error: %v", err)
				}
				for _, k := range tc.wantKept {
					if _, ok := sentOnes[k]; !ok {
						t.Fatalf("expected session %s kept in sentOnes, got %v", k, sentOnes)
					}
				}
				if len(sentOnes) != len(tc.wantKept) {
					t.Fatalf("sentOnes len = %d, want %d (%v)", len(sentOnes), len(tc.wantKept), sentOnes)
				}
				if !reflect.DeepEqual(*journal, tc.wantJournal) {
					t.Fatalf("journal = %#v, want %#v", *journal, tc.wantJournal)
				}
			})
		})
	}
}

func TestSendActivityTolerance(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	cases := []struct {
		name        string
		ids         []*int64
		raw         string
		wantJournal []string
	}{
		{
			name:        "canonical_mixed_taken_and_unknown_code_and_extra",
			ids:         []*int64{int64Ptr(1), int64Ptr(2), int64Ptr(3)},
			raw:         `{"extra":true,"sessions":[{"session_id":1,"taken":true,"rebased":true},{"session_id":2,"taken":false,"code":"session_ended","reason":"Ended."},{"session_id":3,"taken":false,"code":"future_code","reason":"Future."}]}`,
			wantJournal: []string{"activity for session 2 refused: session_ended (Ended.)", "activity for session 3 refused: future_code (Future.)"},
		},
		{
			name:        "absent_and_null_code_reason_and_taken",
			ids:         []*int64{int64Ptr(1), int64Ptr(2), int64Ptr(3), int64Ptr(4)},
			raw:         `{"sessions":[{"session_id":1},{"session_id":2,"taken":null,"code":null,"reason":null},{"session_id":3,"taken":0,"code":"c3","reason":"r3"},{"session_id":4,"taken":"yes"}]}`,
			wantJournal: []string{"activity for session 1 refused: None (None)", "activity for session 2 refused: None (None)", "activity for session 3 refused: c3 (r3)"},
		},
		{
			name:        "zero_session_id_and_list_isolation",
			ids:         []*int64{int64Ptr(0), int64Ptr(5)},
			raw:         `{"sessions":["noise",{"taken":false},{"session_id":0,"taken":false,"code":"foreign_machine","reason":"Foreign."},{"session_id":5,"taken":true}]}`,
			wantJournal: []string{"activity for session 0 refused: foreign_machine (Foreign.)"},
		},
		{
			name: "null_sessions",
			ids:  []*int64{int64Ptr(8)},
			raw:  `{"sessions":null}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatalf("pyjson.Load: %v", err)
			}
			oldRef := decodeActivityAckRefusals(nil, parsed)
			newRef := decodeActivityAckRefusals([]byte(tc.raw), parsed)
			if !reflect.DeepEqual(newRef, oldRef) {
				t.Fatalf("new refusals = %#v, old = %#v", newRef, oldRef)
			}
			withMemoryConnectorEndpoint(t, http.MethodPut, "/api/v3/connector/activity", tc.raw, func(c *Connector, journal *[]string) {
				var batch []*SessionActivity
				opened := map[string]bool{}
				for _, id := range tc.ids {
					opened[sessionIDKey(id)] = true
					batch = append(batch, &SessionActivity{SessionID: id, WithActivity: true, Activity: contract.Activity{State: "working"}})
				}
				if err := c.sendActivities(batch, opened, now); err != nil {
					t.Fatalf("sendActivities error: %v", err)
				}
				if len(c.activities) != len(tc.ids) {
					t.Fatalf("activities len = %d, want %d", len(c.activities), len(tc.ids))
				}
				if !reflect.DeepEqual(*journal, tc.wantJournal) {
					t.Fatalf("journal = %#v, want %#v", *journal, tc.wantJournal)
				}
			})
		})
	}
}
