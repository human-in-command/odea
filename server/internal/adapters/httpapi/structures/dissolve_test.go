package structures

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func (store *oneStructure) ListOpenTemplateThreads(context.Context, int64) ([]domain.CrewThreadOrigin, error) {
	return nil, nil
}

func TestRemovalPreviewAndCancelWaitingHTTP(t *testing.T) {
	store := benchWithARemovalThatWaits()
	stale := written.Add(-time.Hour)
	store.facts = domain.CrewRemovalFacts{
		ActiveCrewCount:   1,
		WaitingRemoval:    true,
		PendingAgreements: 1,
		OpenRequests:      2,
		ScheduledWakeups:  1,
		Sessions: []domain.CrewRemovalSessionFact{
			{SessionID: 9, ActionID: 42, Seat: "desk", Handle: "claude@work#aaaaa", MachineName: "work", ConnectorSeenAt: &stale, IsLaunched: true, OpenRequests: 2},
			{SessionID: 10, Seat: "desk", Handle: "gemini@home#bbbbb", MachineName: "home", ConnectorSeenAt: &written, IsLaunched: false},
		},
		Threads: []domain.CrewRemovalThreadFact{
			{ThreadID: 30, Subject: "Daily", PlanObject: domain.CrewRemovalThreadObjectThread, PlanKey: "daily", IsOpen: true, OpenRequests: 2},
			{ThreadID: 31, Subject: "Linked", PlanObject: domain.CrewRemovalThreadObjectThread, PlanKey: "linked", IsLinked: true, IsOpen: true},
		},
	}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	got := call(store, owner, http.MethodGet, "/crews/8/removal-preview", "")
	if got.Code != http.StatusOK {
		t.Fatalf("preview = %d %s", got.Code, got.Body)
	}
	body := got.Body.String()
	for _, snippet := range []string{
		`"crew_id":8`, `"crew_name":"Shop"`, `"structure_id":5`, `"structure_name":"Support"`,
		`"active_crew_count":1`, `"waiting_removal":true`, `"seat_name":"Front desk"`,
		`"offline_machines":["work"]`, `"plan_object":"thread"`, `"pending_agreements":1`,
		`"open_requests":2`, `"scheduled_wakeups":1`,
	} {
		if !strings.Contains(body, snippet) {
			t.Errorf("preview body missing %s: %s", snippet, body)
		}
	}

	cancelled := call(store, owner, http.MethodDelete, "/crews/8/waiting", "")
	if cancelled.Code != http.StatusOK || store.settled != domain.CrewChangeReplaced || strings.Contains(cancelled.Body.String(), "waiting_change") {
		t.Fatalf("cancel waiting = %d %s", cancelled.Code, cancelled.Body)
	}
	again := call(store, owner, http.MethodDelete, "/crews/8/waiting", "")
	if again.Code != http.StatusConflict || !strings.Contains(again.Body.String(), `"structure_refuses"`) {
		t.Errorf("cancel when nothing waits = %d %s", again.Code, again.Body)
	}
	store.waiting = &domain.WaitingCrewChange{ChangeID: 4, CrewID: 8, OwnerUserID: 1, StructureID: 5, Version: 1, Gesture: domain.CrewChangeReplace, Since: written}
	wrongGesture := call(store, owner, http.MethodDelete, "/crews/8/waiting", "")
	if wrongGesture.Code != http.StatusConflict || !strings.Contains(wrongGesture.Body.String(), `"structure_refuses"`) {
		t.Errorf("cancel non-removal wait = %d %s", wrongGesture.Code, wrongGesture.Body)
	}
}

func TestArchiveWithDissolveOnlyCrewHTTP(t *testing.T) {
	store := benchWithARemovalThatWaits()
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	archived := call(store, owner, http.MethodPost, "/structures/5/archive", `{"reason":"Done","dissolve_only_crew":true}`)
	if archived.Code != http.StatusOK || store.record.ArchivedAt == nil || len(store.crews) != 0 {
		t.Fatalf("archive with dissolve = %d %s", archived.Code, archived.Body)
	}
}

func TestForYouCardIncludesRemovalPreview(t *testing.T) {
	preview := domain.CrewRemovalPreview{
		CrewID: 8, CrewName: "Shop", StructureID: 5, StructureName: "Support",
		ActiveCrewCount: 1, WaitingRemoval: false,
		StoppingSessions: []domain.CrewRemovalSession{{SessionID: 9, Seat: "desk", SeatName: "Front desk", State: domain.CrewRemovalSessionActive}},
		FreedSessions:    []domain.CrewRemovalSession{},
		ClosingThreads:   []domain.CrewRemovalThread{{ThreadID: 30, Subject: "Daily", PlanObject: domain.CrewRemovalThreadObjectThread, PlanKey: "daily"}},
		DetachedThreads:  []domain.CrewRemovalThread{},
		OfflineMachines:  []string{},
	}
	card := requestCardToJSON(structuresapp.RequestCard{
		Request:        domain.StructureChangeRecord{ID: 3, StructureID: 5, Gesture: domain.CrewChangeRemove, Reason: "Closing", CreatedAt: written},
		StructureName:  "Support",
		RemovalPreview: &preview,
	})
	raw, err := json.Marshal(card)
	if err != nil || !strings.Contains(string(raw), `"removal_preview":{"crew_id":8`) {
		t.Fatalf("card json = %s, %v", raw, err)
	}
}
