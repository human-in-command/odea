package ui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func historyRow() uiports.UIForYouHistoryRow {
	var row uiports.UIForYouHistoryRow
	row.MessageID, row.ThreadID = 7, 3
	row.Content = "Which name?"
	row.Options = []byte(`[{"label":"A"},{"label":"B"}]`)
	row.CreatedAt = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	return row
}

func TestForYouHistoryItemRendersEachState(t *testing.T) {
	now := time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)
	at := now.Add(-time.Minute)
	const stamp = `"2026-01-02T03:59:00Z"`
	second := 1
	answered := func(r *uiports.UIForYouHistoryRow) {
		r.AnswerOptions, r.AnsweredAt, r.AnsweredByName = []int{1}, &at, "Sam"
	}
	sent := func(r *uiports.UIForYouHistoryRow) {
		answered(r)
		r.AutoStatus, r.AutoOption, r.AutoSentAt = string(apiv3.AutoAnswerStatusSent), &second, &at
	}
	corrected := func(message string) func(*uiports.UIForYouHistoryRow) {
		return func(r *uiports.UIForYouHistoryRow) {
			sent(r)
			r.AutoStatus, r.AutoCorrectedAt = string(apiv3.AutoAnswerStatusCorrected), &at
			r.CorrectionMessage = message
		}
	}
	answerKeys := map[string]string{"waiting": "false", "answer_options": "[1]", "answered_at": stamp}
	autoBase := `"option":1,"sent_at":` + stamp
	cases := map[string]struct {
		set  func(*uiports.UIForYouHistoryRow)
		want map[string]string
	}{
		"waiting": {func(r *uiports.UIForYouHistoryRow) { r.Waiting = true }, map[string]string{"waiting": "true"}},
		"held": {func(r *uiports.UIForYouHistoryRow) {
			r.Waiting, r.AutoStatus = true, string(apiv3.AutoAnswerStatusHeld)
		}, map[string]string{"waiting": "true", "auto": `{"status":"held"}`}},
		"answered": {answered, merged(answerKeys, "answered_by_name", `"Sam"`)},
		"answered with a text": {func(r *uiports.UIForYouHistoryRow) {
			r.AnswerText, r.AnsweredAt = "Neither", &at
		}, map[string]string{"waiting": "false", "answer_text": `"Neither"`, "answered_at": stamp}},
		"sent": {sent, merged(answerKeys, "auto", `{`+autoBase+`,"status":"sent"}`)},
		"corrected": {corrected(domain.AutoAnswerCorrectionText(7, "B", "A")), merged(answerKeys, "auto",
			`{"corrected_at":`+stamp+`,"correction":"A",`+autoBase+`,"status":"corrected"}`)},
		"corrected, message gone": {corrected(""), merged(answerKeys, "auto",
			`{"corrected_at":`+stamp+`,`+autoBase+`,"status":"corrected"}`)},
		"withdrawn": {func(r *uiports.UIForYouHistoryRow) { r.WithdrawnAt = &at }, map[string]string{"waiting": "false", "withdrawn_at": stamp}},
	}
	outcome := []string{"waiting", "answer_options", "answer_text", "answered_at", "answered_by_name", "withdrawn_at", "auto"}
	for name, tc := range cases {
		row := historyRow()
		tc.set(&row)
		raw, err := json.Marshal(ForYouHistoryItemOf(row, now))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(got["request_id"]) != "7" || string(got["content"]) != `"Which name?"` {
			t.Errorf("%s: the question is missing: %s", name, raw)
		}
		for _, key := range outcome {
			if string(got[key]) != tc.want[key] {
				t.Errorf("%s: %s = %s, want %s", name, key, got[key], tc.want[key])
			}
		}
		// A question that no longer waits is not late.
		if !row.Waiting && string(got["late"]) != "null" {
			t.Errorf("%s: late = %s, want null", name, got["late"])
		}
	}
}

func merged(base map[string]string, key, value string) map[string]string {
	out := map[string]string{key: value}
	for k, v := range base {
		out[k] = v
	}
	return out
}

func TestForYouHistoryParams(t *testing.T) {
	parse := func(query string) (uiapp.ForYouHistoryPageInput, error) {
		return forYouHistoryParams(httptest.NewRequest(http.MethodGet, "/x?"+query, nil))
	}
	for query, want := range map[string]uiapp.ForYouHistoryPageInput{
		"":                   {Limit: forYouHistoryDefaultLimit},
		"after=42&limit=100": {After: 42, Limit: 100},
		"before=42":          {Before: 42, Limit: forYouHistoryDefaultLimit},
		"around=42&limit=1":  {Around: 42, Limit: 1},
	} {
		got, err := parse(query)
		if err != nil || got.After != want.After || got.Before != want.Before || got.Around != want.Around || got.Limit != want.Limit {
			t.Errorf("%q: %+v, %v", query, got, err)
		}
	}
	for _, query := range []string{"after=x", "before=-1", "around=", "limit=0", "limit=101", "limit=x"} {
		if _, err := parse(query); err == nil {
			t.Errorf("%s accepted", query)
		}
	}
	for _, query := range []string{"after=1&before=2", "after=1&around=2", "before=1&around=2"} {
		var refusal *domain.Refusal
		if _, err := parse(query); !errors.As(err, &refusal) || refusal.Status != http.StatusBadRequest {
			t.Errorf("%s: %v, want a 400 refusal", query, err)
		}
	}
}

func TestForYouHistorySpaceFilterRefusesAnUnreadableThread(t *testing.T) {
	read := httpx.ThreadContext{Spaces: domain.SpaceSet{Keys: []string{"work"}}}
	for name, contexts := range map[string]map[int64]httpx.ThreadContext{
		"unreadable": {1: read, 2: {Spaces: domain.SpaceSet{Unreadable: true}}},
		"not read":   {1: read},
	} {
		if _, err := threadsVisibleIn(contexts, []int64{1, 2}, "work"); !errors.Is(err, domain.ErrUnavailable) {
			t.Errorf("%s: err %v, want unavailable", name, err)
		}
	}
	got, err := threadsVisibleIn(map[int64]httpx.ThreadContext{1: read, 2: {Spaces: domain.SpaceSet{Keys: []string{"home"}}}}, []int64{1, 2}, "work")
	if err != nil || !got[1] || got[2] {
		t.Fatalf("got %v, %v, want only thread 1", got, err)
	}
}

func TestForYouHistoryTellsWhoClosedAQuestion(t *testing.T) {
	now := time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)
	at := now.Add(-time.Minute)
	const stamp = `"2026-01-02T03:59:00Z"`
	cases := map[string]struct {
		row  func(r *uiports.UIForYouHistoryRow)
		want map[string]string
	}{
		"closed by its reader": {func(r *uiports.UIForYouHistoryRow) {
			r.WithdrawnAt, r.WithdrawnBy = &at, string(apiv3.QuestionCloserReader)
		}, map[string]string{"withdrawn_at": stamp, "withdrawn_by": `"reader"`}},
		"withdrawn by its author": {func(r *uiports.UIForYouHistoryRow) {
			r.WithdrawnAt, r.WithdrawnBy = &at, string(apiv3.QuestionCloserAuthor)
		}, map[string]string{"withdrawn_at": stamp, "withdrawn_by": `"author"`}},
		"closed before the closer was recorded": {func(r *uiports.UIForYouHistoryRow) {
			r.WithdrawnAt = &at
		}, map[string]string{"withdrawn_at": stamp, "withdrawn_by": ""}},
		"thread closed": {func(r *uiports.UIForYouHistoryRow) {
			r.ThreadClosedAt = &at
		}, map[string]string{"thread_closed_at": stamp, "withdrawn_by": ""}},
	}
	for name, tc := range cases {
		row := historyRow()
		tc.row(&row)
		raw, err := json.Marshal(ForYouHistoryItemOf(row, now))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, key := range []string{"withdrawn_at", "withdrawn_by", "thread_closed_at"} {
			if string(got[key]) != tc.want[key] {
				t.Errorf("%s: %s = %s, want %s", name, key, got[key], tc.want[key])
			}
		}
	}
}

func TestQuestionCloserOfReadsTheRecordedAgent(t *testing.T) {
	if got := domain.QuestionCloserOf(5, 5, 9); got != apiv3.QuestionCloserReader {
		t.Errorf("closed by the reader: %q", got)
	}
	if got := domain.QuestionCloserOf(9, 5, 9); got != apiv3.QuestionCloserAuthor {
		t.Errorf("withdrawn by the author: %q", got)
	}
	if got := domain.QuestionCloserOf(0, 5, 9); got != "" {
		t.Errorf("nothing recorded: %q", got)
	}
	if got := domain.QuestionCloserOf(7, 5, 9); got != "" {
		t.Errorf("another agent: %q", got)
	}
}

func TestForYouHistoryEntryOfAndSpaceFiltering(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)
	tid := int64(42)
	sid := int64(77)
	mid := int64(5)
	rid := int64(9)
	repo := "odea"
	row := uiports.UIForYouHistoryEntryRow{
		Kind:              apiv3.ForYouHistoryKindDeck,
		ID:                11,
		Outcome:           apiv3.ForYouHistoryOutcomeAnswered,
		SubState:          "decide",
		Title:             "Review deck",
		Summary:           "Approve layout?",
		ActorHandle:       "claude@box",
		ActorRepo:         &repo,
		DecidedBy:         "Sam",
		DecidedByMe:       true,
		ThreadID:          &tid,
		ThreadSubject:     "UI",
		DeckBlocksTotal:   3,
		DeckBlocksDecided: 3,
		CreatedAt:         now.Add(-time.Hour),
		DecidedAt:         now,
	}
	got := ForYouHistoryEntryOf(row)
	if got.Kind != apiv3.ForYouHistoryKindDeck || got.Outcome != apiv3.ForYouHistoryOutcomeAnswered || got.ColorSlot == nil || !got.DecidedByMe {
		t.Fatalf("unexpected entry JSON: %+v", got)
	}
	if got.SpacedThreadID() != 42 {
		t.Fatalf("SpacedThreadID = %d, want 42", got.SpacedThreadID())
	}

	perm := ForYouHistoryEntryOf(uiports.UIForYouHistoryEntryRow{
		Kind: apiv3.ForYouHistoryKindPermission, ID: 2, Outcome: apiv3.ForYouHistoryOutcomeApproved,
		Title: "Bash", SessionID: &sid, MachineID: &mid, CreatedAt: now, DecidedAt: now,
		Spaces: []string{"personal"},
	})
	alert := ForYouHistoryEntryOf(uiports.UIForYouHistoryEntryRow{
		Kind: apiv3.ForYouHistoryKindProjectAlert, ID: 3, Outcome: apiv3.ForYouHistoryOutcomeKept,
		Title: "odea", RepositoryID: &rid, CreatedAt: now, DecidedAt: now,
		Spaces: []string{"work"},
	})
	enroll := ForYouHistoryEntryOf(uiports.UIForYouHistoryEntryRow{
		Kind: apiv3.ForYouHistoryKindEnrollment, ID: 4, Outcome: apiv3.ForYouHistoryOutcomeApproved,
		Title: "laptop", CreatedAt: now, DecidedAt: now,
	})
	consent := ForYouHistoryEntryOf(uiports.UIForYouHistoryEntryRow{
		Kind: apiv3.ForYouHistoryKindLaunchConsent, ID: 5, Outcome: apiv3.ForYouHistoryOutcomeApproved,
		Title: "claude-code", MachineID: &mid, CreatedAt: now, DecidedAt: now,
	})
	kept := filterHistoryEntriesBySpace([]ForYouHistoryEntryJSON{perm, alert, enroll, consent}, "work")
	if len(kept) != 3 || kept[0].Kind != apiv3.ForYouHistoryKindProjectAlert || kept[1].Kind != apiv3.ForYouHistoryKindEnrollment || kept[2].Kind != apiv3.ForYouHistoryKindLaunchConsent {
		t.Fatalf("filtered entries = %+v, want alert, enroll, consent", kept)
	}
}
