package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestThreadStepStatusValid(t *testing.T) {
	t.Parallel()
	for _, st := range AllThreadStepStatuses() {
		if !st.Valid() {
			t.Fatalf("status %q must be valid", st)
		}
	}
	if ThreadStepStatus("doing").Valid() || ThreadStepStatus("").Valid() {
		t.Fatal("unknown or empty step status must be invalid")
	}
}

func TestValidateThreadStepsWritable(t *testing.T) {
	t.Parallel()
	if ref := ValidateThreadStepsWritable(ThreadStateOpen); ref != nil {
		t.Fatalf("open thread should be writable, got %v", ref)
	}
	closedRef := ValidateThreadStepsWritable(ThreadStateClosed)
	if closedRef == nil || closedRef.HTTPStatus() != 409 || closedRef.Code != apiv3.CodeThreadClosed {
		t.Fatalf("closed thread refusal = %+v, want 409 thread_closed", closedRef)
	}
	archRef := ValidateThreadStepsWritable(ThreadStateArchived)
	if archRef == nil || archRef.HTTPStatus() != 409 || archRef.Code != apiv3.CodeThreadArchived {
		t.Fatalf("archived thread refusal = %+v, want 409 thread_archived", archRef)
	}
}

func TestValidateThreadStepsInputRules(t *testing.T) {
	t.Parallel()
	id1 := int64(1)
	idZero := int64(0)

	t.Run("missing version refused", func(t *testing.T) {
		t.Parallel()
		_, _, ref := ValidateThreadStepsInput("  ", nil)
		if ref == nil || ref.HTTPStatus() != 422 || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("got %+v, want 422 invalid_field", ref)
		}
	})

	t.Run("two in_progress steps refused", func(t *testing.T) {
		t.Parallel()
		_, _, ref := ValidateThreadStepsInput("0", []ThreadStepInput{
			{Body: "First active", Status: ThreadStepStatusInProgress},
			{Body: "Second active", Status: ThreadStepStatusInProgress},
		})
		if ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("got %+v, want 422", ref)
		}
	})

	t.Run("max 20 steps allowed and 21 refused", func(t *testing.T) {
		t.Parallel()
		twenty := make([]ThreadStepInput, apiv3.ThreadStepsMax)
		for i := range twenty {
			twenty[i] = ThreadStepInput{Body: "Step item", Status: ThreadStepStatusToDiscuss}
		}
		if _, got, ref := ValidateThreadStepsInput("0", twenty); ref != nil || len(got) != 20 {
			t.Fatalf("20 steps: len=%d ref=%+v", len(got), ref)
		}
		twentyOne := append(twenty, ThreadStepInput{Body: "Too many", Status: ThreadStepStatusToDiscuss})
		if _, _, ref := ValidateThreadStepsInput("0", twentyOne); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("21 steps: got %+v, want 422", ref)
		}
	})

	t.Run("body length bounds in runes and free text", func(t *testing.T) {
		t.Parallel()
		if _, _, ref := ValidateThreadStepsInput("0", []ThreadStepInput{{Body: "   "}}); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("empty body: got %+v, want 422", ref)
		}
		exact300 := strings.Repeat("é", apiv3.ThreadStepBodyMaxLen)
		if _, got, ref := ValidateThreadStepsInput("0", []ThreadStepInput{{Body: " " + exact300 + " "}}); ref != nil || got[0].Body != exact300 || got[0].Status != ThreadStepStatusToDiscuss {
			t.Fatalf("300 rune body: got=%+v ref=%+v", got, ref)
		}
		tooLong := strings.Repeat("é", apiv3.ThreadStepBodyMaxLen+1)
		if _, _, ref := ValidateThreadStepsInput("0", []ThreadStepInput{{Body: tooLong}}); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("301 rune body: got %+v, want 422", ref)
		}
		freeText := "Draft spec for #1808 / ship v1.4 — no ticket coupling"
		if _, got, ref := ValidateThreadStepsInput("0", []ThreadStepInput{{Body: freeText, Status: ThreadStepStatusDone}}); ref != nil || got[0].Body != freeText {
			t.Fatalf("free text body: got=%+v ref=%+v", got, ref)
		}
	})

	t.Run("invalid status and invalid or duplicate ids refused", func(t *testing.T) {
		t.Parallel()
		if _, _, ref := ValidateThreadStepsInput("0", []ThreadStepInput{{Body: "A", Status: "blocked"}}); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("invalid status: got %+v, want 422", ref)
		}
		if _, _, ref := ValidateThreadStepsInput("0", []ThreadStepInput{{ID: &idZero, Body: "A"}}); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("zero id: got %+v, want 422", ref)
		}
		if _, _, ref := ValidateThreadStepsInput("0", []ThreadStepInput{
			{ID: &id1, Body: "A"},
			{ID: &id1, Body: "B"},
		}); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("duplicate id: got %+v, want 422", ref)
		}
	})
}

func TestBuildThreadStepsViewGroupingAndStaleness(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	stamp := func(mins int) *time.Time {
		v := base.Add(time.Duration(mins) * time.Minute)
		return &v
	}

	t.Run("empty list", func(t *testing.T) {
		t.Parallel()
		view := BuildThreadStepsView(nil, true, base.Add(48*time.Hour))
		if view.Version != "0" || len(view.Items) != 0 || len(view.Visible) != 0 || view.HiddenDone != 0 || view.Stale || view.UpdatedAt != nil {
			t.Fatalf("unexpected empty view: %+v", view)
		}
	})

	t.Run("groups older done steps beyond 7 shown", func(t *testing.T) {
		t.Parallel()
		steps := []ThreadStep{
			{ID: 1, Body: "Done oldest", Status: ThreadStepStatusDone, StatusAt: stamp(1), UpdatedAt: *stamp(1)},
			{ID: 2, Body: "Done third", Status: ThreadStepStatusDone, StatusAt: stamp(3), UpdatedAt: *stamp(3)},
			{ID: 3, Body: "Done second", Status: ThreadStepStatusDone, StatusAt: stamp(2), UpdatedAt: *stamp(2)},
			{ID: 4, Body: "Done fourth", Status: ThreadStepStatusDone, StatusAt: stamp(4), UpdatedAt: *stamp(4)},
			{ID: 5, Body: "Active", Status: ThreadStepStatusInProgress, StatusAt: stamp(5), UpdatedAt: *stamp(5)},
			{ID: 6, Body: "Next 1", Status: ThreadStepStatusToDiscuss, UpdatedAt: *stamp(6)},
			{ID: 7, Body: "Next 2", Status: ThreadStepStatusToDiscuss, UpdatedAt: *stamp(7)},
			{ID: 8, Body: "Next 3", Status: ThreadStepStatusToDiscuss, UpdatedAt: *stamp(8)},
			{ID: 9, Body: "Next 4", Status: ThreadStepStatusToDiscuss, UpdatedAt: *stamp(9)},
		}
		view := BuildThreadStepsView(steps, true, stamp(9).Add(23*time.Hour))
		if view.HiddenDone != 2 || len(view.Visible) != 7 || len(view.Items) != 9 {
			t.Fatalf("hidden=%d visible=%d items=%d", view.HiddenDone, len(view.Visible), len(view.Items))
		}
		wantIDs := []int64{2, 4, 5, 6, 7, 8, 9}
		for i, want := range wantIDs {
			if view.Visible[i].ID != want {
				t.Fatalf("visible[%d].ID = %d, want %d", i, view.Visible[i].ID, want)
			}
		}
		if view.Stale {
			t.Fatal("must not be stale before 24 hours")
		}
	})

	t.Run("caps visible to 7 while keeping late in_progress step", func(t *testing.T) {
		t.Parallel()
		steps := make([]ThreadStep, 10)
		steps[0] = ThreadStep{ID: 1, Body: "Done 1", Status: ThreadStepStatusDone, StatusAt: stamp(1), UpdatedAt: *stamp(1)}
		for i := 1; i < 9; i++ {
			steps[i] = ThreadStep{ID: int64(i + 1), Body: "Planned", Status: ThreadStepStatusToDiscuss, UpdatedAt: *stamp(i + 1)}
		}
		steps[9] = ThreadStep{ID: 10, Body: "Late active", Status: ThreadStepStatusInProgress, StatusAt: stamp(10), UpdatedAt: *stamp(10)}

		view := BuildThreadStepsView(steps, false, stamp(10).Add(48*time.Hour))
		if view.HiddenDone != 1 || len(view.Visible) != 7 {
			t.Fatalf("hidden=%d visible=%d, want 1 and 7", view.HiddenDone, len(view.Visible))
		}
		if view.Visible[6].ID != 10 {
			t.Fatalf("late in_progress step must stay visible, got last ID %d", view.Visible[6].ID)
		}
		if view.Stale {
			t.Fatal("must not be stale when no session is working")
		}
	})

	t.Run("stale at exactly 24 hours while a session works", func(t *testing.T) {
		t.Parallel()
		steps := []ThreadStep{
			{ID: 1, Body: "Work", Status: ThreadStepStatusInProgress, StatusAt: &base, UpdatedAt: base},
		}
		if ThreadStepsStale(steps, true, base.Add(24*time.Hour-time.Second)) {
			t.Fatal("should not be stale 1 second before 24h")
		}
		if !ThreadStepsStale(steps, true, base.Add(24*time.Hour)) {
			t.Fatal("should be stale at 24h while a session works")
		}
		if ThreadStepsStale(steps, false, base.Add(48*time.Hour)) {
			t.Fatal("should not be stale without a working session")
		}
	})
}

func TestPlanThreadStepsReplacement(t *testing.T) {
	t.Parallel()
	firstAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	laterAt := firstAt.Add(time.Hour)
	current := []ThreadStep{
		{ID: 10, ThreadID: 7, Body: "Prepare", Status: ThreadStepStatusInProgress, AddedAt: firstAt, AddedBy: 1, StatusAt: &firstAt, UpdatedAt: firstAt},
		{ID: 11, ThreadID: 7, Body: "Verify", Status: ThreadStepStatusToDiscuss, AddedAt: firstAt, AddedBy: 1, UpdatedAt: firstAt},
	}
	firstVersion := ThreadStepsVersion(current)

	t.Run("stale version returns current list", func(t *testing.T) {
		t.Parallel()
		_, err := PlanThreadStepsReplacement(7, current, nil, "wrong-version", 2, laterAt)
		var staleErr *StaleThreadStepsError
		if !errors.As(err, &staleErr) {
			t.Fatalf("expected StaleThreadStepsError, got %v", err)
		}
		if staleErr.CurrentVersion != firstVersion || len(staleErr.CurrentSteps) != 2 {
			t.Fatalf("stale error = %+v", staleErr)
		}
		status, env := ToErrorResponse(err)
		if status != 409 || env.Error != apiv3.CodeStaleVersion || env.Details["current_version"] != firstVersion {
			t.Fatalf("error response = %d %+v", status, env)
		}
	})

	t.Run("diff produces status, remove, and add changes", func(t *testing.T) {
		t.Parallel()
		id10 := int64(10)
		plan, err := PlanThreadStepsReplacement(7, current, []ThreadStepInput{
			{ID: &id10, Body: "Prepare", Status: ThreadStepStatusDone},
			{Body: "Ship", Status: ThreadStepStatusInProgress},
		}, firstVersion, 2, laterAt)
		if err != nil {
			t.Fatalf("PlanThreadStepsReplacement: %v", err)
		}
		if !plan.Changed || len(plan.DeleteIDs) != 1 || plan.DeleteIDs[0] != 11 {
			t.Fatalf("unexpected delete plan: %+v", plan)
		}
		if plan.ReinsertFrom != 1 || !plan.ModifiedInPlace[0] {
			t.Fatalf("unexpected reinsert/modify plan: %+v", plan)
		}
		if len(plan.Changes) != 3 {
			t.Fatalf("want 3 changes (removed, status, added), got %+v", plan.Changes)
		}
		if plan.Changes[0].Kind != EventKindStepRemoved || plan.Changes[1].Kind != EventKindStepStatus || plan.Changes[2].Kind != EventKindStepAdded {
			t.Fatalf("unexpected change kinds: %+v", plan.Changes)
		}
	})

	t.Run("matching by body without ids preserves existing step", func(t *testing.T) {
		t.Parallel()
		plan, err := PlanThreadStepsReplacement(7, current, []ThreadStepInput{
			{Body: "Prepare", Status: ThreadStepStatusInProgress},
			{Body: "Verify", Status: ThreadStepStatusToDiscuss},
		}, firstVersion, 2, laterAt)
		if err != nil {
			t.Fatalf("PlanThreadStepsReplacement: %v", err)
		}
		if plan.Changed || len(plan.Changes) != 0 {
			t.Fatalf("identical list should be no-op, got %+v", plan)
		}
	})

	t.Run("reordering marks reinsert without spurious events", func(t *testing.T) {
		t.Parallel()
		id10, id11 := int64(10), int64(11)
		plan, err := PlanThreadStepsReplacement(7, current, []ThreadStepInput{
			{ID: &id11, Body: "Verify", Status: ThreadStepStatusToDiscuss},
			{ID: &id10, Body: "Prepare", Status: ThreadStepStatusInProgress},
		}, firstVersion, 2, laterAt)
		if err != nil {
			t.Fatalf("PlanThreadStepsReplacement: %v", err)
		}
		if !plan.Changed || plan.ReinsertFrom != 1 || len(plan.Changes) != 0 {
			t.Fatalf("unexpected reorder plan: %+v", plan)
		}
	})
}

func TestStepEventsEncodeDecodeRoundTrip(t *testing.T) {
	t.Parallel()
	actor := EventActor{Kind: EventActorAgent, Name: "alice@odea"}
	cases := []struct {
		name  string
		event ThreadEvent
		alias string
	}{
		{"added", StepAddedEvent{Actor: actor, Body: "Design API", Status: ThreadStepStatusInProgress, StepID: 12}, "etape_ajout"},
		{"status", StepStatusEvent{Actor: actor, Body: "Design API", From: ThreadStepStatusInProgress, To: ThreadStepStatusDone, StepID: 12}, "etape_statut"},
		{"removed", StepRemovedEvent{Actor: actor, Body: "Drop draft", Status: ThreadStepStatusToDiscuss, StepID: 13}, "etape_retrait"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			kind, raw, err := EncodeThreadEvent(tc.event)
			if err != nil {
				t.Fatalf("EncodeThreadEvent: %v", err)
			}
			decoded, err := DecodeThreadEvent(string(kind), raw, "", "")
			if err != nil {
				t.Fatalf("DecodeThreadEvent(%q): %v", kind, err)
			}
			back, err := json.Marshal(decoded)
			if err != nil {
				t.Fatal(err)
			}
			if string(back) != string(raw) {
				t.Fatalf("round-trip mismatch:\n got  %s\n want %s", back, raw)
			}
			aliased, err := DecodeThreadEvent(tc.alias, raw, "", "")
			if err != nil || aliased.Kind() != kind {
				t.Fatalf("legacy alias %q: got (%v, %v), want kind %q", tc.alias, aliased, err, kind)
			}
		})
	}
	if _, err := DecodeThreadEvent("step_added", json.RawMessage(`{"actor":{"name":"alice@odea"}}`), "", ""); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("incomplete step_added: got %v, want ErrIncompleteEvent", err)
	}
}

func TestSessionWorkingForStepsCountsRealWorkOnly(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		state  SessionState
		inTurn bool
		want   bool
	}{
		{"busy", SessionStateBusy, false, true},
		{"in turn while listening", SessionStateListening, true, true},
		{"listening waits for messages", SessionStateListening, false, false},
	}
	for _, tc := range cases {
		if got := SessionWorkingForSteps(tc.state, tc.inTurn); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
