package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var requestFollowupNow = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func requestFollowupBase() RequestFollowupCase {
	return RequestFollowupCase{
		Request: RequestFollowupRequest{
			MessageID: 10, ThreadID: 3, Requester: "requester", Excerpt: "review the draft",
			Status: RequestFollowupStatusReceived, StatusAt: requestFollowupNow.Add(-3 * time.Hour),
			PostedAt: requestFollowupNow.Add(-4 * time.Hour), ThreadOpen: true,
		},
		Holder: RequestFollowupSession{
			Address: "holder", State: RequestFollowupSessionStateAtRest,
			RestSince: requestFollowupNow.Add(-2 * time.Hour),
		},
		Now:        requestFollowupNow,
		ReleasedAt: requestFollowupNow.Add(-24 * time.Hour),
	}
}

func requestFollowupWant(t *testing.T, followup RequestFollowupCase, reason RequestFollowupReason, recipient string) {
	t.Helper()
	got := EvaluateRequestFollowup(followup)
	if got.Reason != reason || got.Recipient != recipient {
		t.Fatalf("got {%s %q}, want {%s %q}", got.Reason, got.Recipient, reason, recipient)
	}
}

func TestRequestFollowupHolderAtRestTwoHoursIsReminded(t *testing.T) {
	t.Parallel()
	requestFollowupWant(t, requestFollowupBase(), RequestFollowupReasonHolderAtRest, "holder")
}

func TestRequestFollowupReceivedAndTakenBothRemindHolder(t *testing.T) {
	t.Parallel()
	for _, status := range []RequestFollowupStatus{RequestFollowupStatusReceived, RequestFollowupStatusInProgress} {
		followup := requestFollowupBase()
		followup.Request.Status = status
		requestFollowupWant(t, followup, RequestFollowupReasonHolderAtRest, "holder")
	}
}

func TestRequestFollowupAnnouncedDurationPassedRemindsHolder(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Request.StatusAt = requestFollowupNow.Add(-2 * time.Hour)
	followup.Request.AnnouncedFor = time.Hour
	followup.Holder.RestSince = requestFollowupNow.Add(-10 * time.Minute)
	requestFollowupWant(t, followup, RequestFollowupReasonHolderOverdue, "holder")
}

func TestRequestFollowupAnnouncedDurationNotPassedWaitsForRest(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Request.AnnouncedFor = 4 * time.Hour
	followup.Holder.RestSince = requestFollowupNow.Add(-30 * time.Minute)
	requestFollowupWant(t, followup, RequestFollowupReasonRestTooRecent, "")
}

func TestRequestFollowupRestUnderTwoHoursIsNotReminded(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Holder.RestSince = requestFollowupNow.Add(-2*time.Hour + time.Minute)
	requestFollowupWant(t, followup, RequestFollowupReasonRestTooRecent, "")
}

func TestRequestFollowupUnknownRestSinceIsNotReminded(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Holder.RestSince = time.Time{}
	requestFollowupWant(t, followup, RequestFollowupReasonRestTooRecent, "")
}

func TestRequestFollowupEndedWithoutSuccessorRemindsRequester(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Holder.State = RequestFollowupSessionStateEnded
	requestFollowupWant(t, followup, RequestFollowupReasonRequesterOrphaned, "requester")
	followup.Successor = &RequestFollowupSession{Address: "gone", State: RequestFollowupSessionStateEnded}
	requestFollowupWant(t, followup, RequestFollowupReasonRequesterOrphaned, "requester")
}

func TestRequestFollowupEndedWithSuccessorRemindsSuccessorAfterRest(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Holder.State = RequestFollowupSessionStateEnded
	followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateAtRest,
		RestSince: requestFollowupNow.Add(-2 * time.Hour)}
	requestFollowupWant(t, followup, RequestFollowupReasonSuccessorTakeover, "successor")
}

func TestRequestFollowupHandoverWaitsForSuccessorRest(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Holder.State = RequestFollowupSessionStateEnded
	followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateAtRest,
		RestSince: requestFollowupNow.Add(-2*time.Hour + time.Minute)}
	requestFollowupWant(t, followup, RequestFollowupReasonRestTooRecent, "")
	followup.Successor.RestSince = time.Time{}
	requestFollowupWant(t, followup, RequestFollowupReasonRestTooRecent, "")
}

func TestRequestFollowupHandoverRemindsSuccessorWhenAnnouncedDurationPassed(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Request.StatusAt = requestFollowupNow.Add(-2 * time.Hour)
	followup.Request.AnnouncedFor = time.Hour
	followup.Holder.State = RequestFollowupSessionStateEnded
	followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateAtRest,
		RestSince: requestFollowupNow.Add(-10 * time.Minute)}
	requestFollowupWant(t, followup, RequestFollowupReasonSuccessorTakeover, "successor")
}

func TestRequestFollowupUnknownStatusTimeDoesNotExpireDuration(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Request.StatusAt = time.Time{}
	followup.Request.AnnouncedFor = time.Hour
	followup.Holder.RestSince = requestFollowupNow.Add(-10 * time.Minute)
	requestFollowupWant(t, followup, RequestFollowupReasonRestTooRecent, "")
}

func TestRequestFollowupUnknownReleaseDateDoesNotSkipRequest(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.ReleasedAt = time.Time{}
	followup.Request.PostedAt = requestFollowupNow.Add(-48 * time.Hour)
	requestFollowupWant(t, followup, RequestFollowupReasonHolderAtRest, "holder")
}

func TestRequestFollowupNeverRemindsWithoutRecipient(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.Holder.Address = "  "
	requestFollowupWant(t, followup, RequestFollowupReasonNoRecipient, "")
	followup.Holder.State = RequestFollowupSessionStateEnded
	followup.Request.Requester = ""
	requestFollowupWant(t, followup, RequestFollowupReasonNoRecipient, "")
}

func TestRequestFollowupSessionStatesBlockReminder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*RequestFollowupCase)
		reason RequestFollowupReason
	}{
		{"holder working", func(followup *RequestFollowupCase) { followup.Holder.State = RequestFollowupSessionStateWorking },
			RequestFollowupReasonSessionWorking},
		{"holder asleep", func(followup *RequestFollowupCase) { followup.Holder.State = RequestFollowupSessionStateAsleep },
			RequestFollowupReasonSessionAsleep},
		{"holder waits for answered card", func(followup *RequestFollowupCase) { followup.Holder.HumanCardAnswered = true },
			RequestFollowupReasonSessionCardAnswered},
		{"successor working", func(followup *RequestFollowupCase) {
			followup.Holder.State = RequestFollowupSessionStateEnded
			followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateWorking}
		}, RequestFollowupReasonSessionWorking},
		{"successor asleep", func(followup *RequestFollowupCase) {
			followup.Holder.State = RequestFollowupSessionStateEnded
			followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateAsleep}
		}, RequestFollowupReasonSessionAsleep},
		{"successor waits for answered card", func(followup *RequestFollowupCase) {
			followup.Holder.State = RequestFollowupSessionStateEnded
			followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateAtRest, HumanCardAnswered: true}
		}, RequestFollowupReasonSessionCardAnswered},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			followup := requestFollowupBase()
			followup.Holder.RestSince = requestFollowupNow.Add(-5 * time.Hour)
			tc.mutate(&followup)
			requestFollowupWant(t, followup, tc.reason, "")
		})
	}
}

func TestRequestFollowupClosedOrAnsweredRequestIsNotReminded(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*RequestFollowupRequest)
		reason RequestFollowupReason
	}{
		{"thread closed", func(r *RequestFollowupRequest) { r.ThreadOpen = false }, RequestFollowupReasonThreadClosed},
		{"withdrawn", func(r *RequestFollowupRequest) { r.Withdrawn = true }, RequestFollowupReasonWithdrawn},
		{"reply posted", func(r *RequestFollowupRequest) { r.Replied = true }, RequestFollowupReasonAnswered},
		{"status done", func(r *RequestFollowupRequest) { r.Status = RequestFollowupStatusDone }, RequestFollowupReasonAnswered},
		{"not received", func(r *RequestFollowupRequest) { r.Status = RequestFollowupStatusPending }, RequestFollowupReasonNotReceived},
		{"posted before release", func(r *RequestFollowupRequest) {
			r.PostedAt = requestFollowupNow.Add(-48 * time.Hour)
		}, RequestFollowupReasonPostedBeforeRelease},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			followup := requestFollowupBase()
			tc.mutate(&followup.Request)
			requestFollowupWant(t, followup, tc.reason, "")
			followup.Holder.State = RequestFollowupSessionStateEnded
			requestFollowupWant(t, followup, tc.reason, "")
		})
	}
}

func TestRequestFollowupOneReminderPerRecipient(t *testing.T) {
	t.Parallel()
	followup := requestFollowupBase()
	followup.RemindedTo = []string{"holder"}
	requestFollowupWant(t, followup, RequestFollowupReasonAlreadyReminded, "")

	followup.Holder.State = RequestFollowupSessionStateEnded
	followup.Successor = &RequestFollowupSession{Address: "successor", State: RequestFollowupSessionStateAtRest,
		RestSince: requestFollowupNow.Add(-2 * time.Hour)}
	requestFollowupWant(t, followup, RequestFollowupReasonSuccessorTakeover, "successor")

	followup.RemindedTo = []string{"holder", "successor"}
	requestFollowupWant(t, followup, RequestFollowupReasonAlreadyReminded, "")

	followup.Successor = nil
	followup.RemindedTo = []string{"holder"}
	requestFollowupWant(t, followup, RequestFollowupReasonRequesterOrphaned, "requester")

	followup.RemindedTo = []string{"holder", "requester"}
	requestFollowupWant(t, followup, RequestFollowupReasonAlreadyReminded, "")
}

func TestRequestFollowupTextNamesRequestAndSettlingCommands(t *testing.T) {
	t.Parallel()
	req := requestFollowupBase().Request
	holderText := RequestFollowupText(req, RequestFollowupReasonHolderAtRest)
	for _, want := range []string{"request 10 in thread 3", "review the draft", "odea status 10 in_progress",
		"odea status 10 done", "odea write 3 --reply-to 10"} {
		if !strings.Contains(holderText, want) {
			t.Errorf("holder text %q lacks %q", holderText, want)
		}
	}
	if handoff := RequestFollowupText(req, RequestFollowupReasonSuccessorTakeover); !strings.Contains(handoff, "handed it over to you") {
		t.Errorf("successor text %q does not say the request was handed over", handoff)
	}
	orphan := RequestFollowupText(req, RequestFollowupReasonRequesterOrphaned)
	if !strings.Contains(orphan, "nobody holds your request") || !strings.Contains(orphan, "odea request 3 --to") {
		t.Errorf("requester text %q does not say nobody holds the request", orphan)
	}
	if strings.Contains(orphan, "odea write") {
		t.Errorf("requester text %q must not advise a holder command", orphan)
	}
}

func TestRequestFollowupClosedListsAreValid(t *testing.T) {
	t.Parallel()
	for _, s := range AllRequestFollowupStatuses() {
		if !s.Valid() {
			t.Errorf("status %q not valid", s)
		}
	}
	for _, s := range AllRequestFollowupSessionStates() {
		if !s.Valid() {
			t.Errorf("session state %q not valid", s)
		}
	}
	for _, r := range AllRequestFollowupReasons() {
		if !r.Valid() {
			t.Errorf("reason %q not valid", r)
		}
	}
	if RequestFollowupReason("bogus").Valid() || RequestFollowupStatus("").Valid() || RequestFollowupSessionState("asleep ").Valid() {
		t.Error("unknown value reported as valid")
	}
	if got := len(slices.Compact(slices.Sorted(slices.Values(AllRequestFollowupReasons())))); got != len(AllRequestFollowupReasons()) {
		t.Errorf("reason list has duplicates")
	}
}
