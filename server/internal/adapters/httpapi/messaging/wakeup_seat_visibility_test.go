package messaging

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type seatVisibilityThreadQueries struct {
	messagingports.ThreadQueryRepository
}

func (r *seatVisibilityThreadQueries) GetThread(context.Context, int64) (domain.Thread, error) {
	teamID := int64(3)
	return domain.Thread{
		ID:      10,
		Subject: "crew thread",
		State:   domain.ThreadStateOpen,
		Scope:   domain.ThreadScopeTeam,
		TeamID:  &teamID,
	}, nil
}

func (r *seatVisibilityThreadQueries) IsTeamMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type seatVisibilityWakeups struct {
	messagingports.WakeupRepository
}

func (r *seatVisibilityWakeups) ListWakeups(context.Context, int64, bool) ([]domain.Wakeup, error) {
	return []domain.Wakeup{{
		Number:      1,
		Body:        "check",
		State:       "active",
		TargetSeats: []domain.SeatKey{"desk", "billing"},
	}}, nil
}

type seatVisibilityThreadView struct {
	messagingports.ThreadViewRepository
}

func (r *seatVisibilityThreadView) ListThreadWakeupsRaw(context.Context, int64) ([]messagingports.RawThreadWakeup, error) {
	at := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	return []messagingports.RawThreadWakeup{
		{Number: 1, ThreadID: 10, Body: "active", State: "active", FirstAt: at, SetAt: at, TargetSeats: []domain.SeatKey{"desk"}},
		{Number: 2, ThreadID: 10, Body: "ended", State: "done", FirstAt: at, SetAt: at, TargetSeats: []domain.SeatKey{"billing"}},
	}, nil
}

func (r *seatVisibilityThreadView) ListAnnouncementsForMessages(context.Context, []int64) ([]messagingports.AnnouncementRow, error) {
	return nil, nil
}

type seatVisibilityOrigins struct {
	messagingports.StructureOriginRepository
	seatSessions map[int64]bool
}

func (r *seatVisibilityOrigins) GetThreadCrewAudience(_ context.Context, _ int64, sessionID int64) (*domain.CrewAudience, error) {
	return &domain.CrewAudience{OwnerUserID: 7, HoldsSeat: r.seatSessions[sessionID]}, nil
}

func (r *seatVisibilityOrigins) ListEscalatedRequestOrigins(context.Context, []int64, int64) (map[int64]domain.StructureOriginReading, error) {
	return nil, nil
}

type seatVisibilityMsgContext struct {
	messagingports.ThreadMessagesContextRepository
}

func (r *seatVisibilityMsgContext) GetThreadTeamID(context.Context, int64) (*int64, error) {
	teamID := int64(3)
	return &teamID, nil
}
func (r *seatVisibilityMsgContext) ListThreadInvolvedAgentIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (r *seatVisibilityMsgContext) GetTeamThreadTeamName(context.Context, int64) (string, error) {
	return "Crew Team", nil
}
func (r *seatVisibilityMsgContext) ListThreadSecretMeta(context.Context, int64) ([]messagingports.MessageSecretMetaRaw, error) {
	return nil, nil
}
func (r *seatVisibilityMsgContext) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}

type seatVisibilityTeamMembership struct {
	messagingports.TeamMembershipRepository
}

func (r *seatVisibilityTeamMembership) IsTeamMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type seatVisibilityAvailability struct {
	messagingports.AvailabilityRepository
}

func (r *seatVisibilityAvailability) HasActiveLiaisonAvailability(context.Context, int64, int64, *int64, string) (bool, error) {
	return true, nil
}

type seatVisibilityParticipantReads struct {
	messagingports.ParticipantReadRepository
}

func (r *seatVisibilityParticipantReads) FindParticipant(context.Context, int64, int64, *int64) (domain.ThreadParticipant, bool, error) {
	return domain.ThreadParticipant{ID: 1, ThreadID: 10}, true, nil
}

func seatVisibilityActors() []struct {
	name  string
	actor domain.Actor
	want  bool
} {
	return []struct {
		name  string
		actor domain.Actor
		want  bool
	}{
		{"crew owner", domain.Actor{Kind: domain.ActorOperator, UserID: 7}, true},
		{"crew seat session", domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 11, SessionID: 101}, true},
		{"non-seat session", domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 11, SessionID: 102}, false},
		{"other account", domain.Actor{Kind: domain.ActorOperator, UserID: 8}, false},
		{"guest", domain.Actor{Kind: domain.ActorGateway, UserID: 7, GatewayThreadID: 10}, false},
	}
}

func newSeatVisibilityHandler() *Handler {
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	svc := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries:         &seatVisibilityThreadQueries{},
		TeamMembership:        &seatVisibilityTeamMembership{},
		Availability:          &seatVisibilityAvailability{},
		ParticipantReads:      &seatVisibilityParticipantReads{},
		Wakeups:               &seatVisibilityWakeups{},
		ThreadView:            &seatVisibilityThreadView{},
		StructureOrigins:      &seatVisibilityOrigins{seatSessions: map[int64]bool{101: true}},
		ThreadMessagesContext: &seatVisibilityMsgContext{},
	}, nil, nil, clk)
	return NewHandler(Deps{
		Clock:     clk,
		Messaging: svc,
		Reads:     &httpx.ReadModel{Clock: clk, Messaging: wakeupListIdentities{}},
	})
}

func TestThreadDetailFiltersWakeupSeatsByCrewAudience(t *testing.T) {
	t.Parallel()
	handler := newSeatVisibilityHandler()
	for _, tc := range seatVisibilityActors() {
		active, ended, err := handler.loadThreadWakeups(t.Context(), tc.actor, 10, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(active) != 1 || len(ended) != 1 {
			t.Fatalf("%s: active=%d ended=%d", tc.name, len(active), len(ended))
		}
		wantActive := []string{"desk"}
		wantEnded := []string{"billing"}
		if !tc.want {
			wantActive = nil
			wantEnded = nil
		}
		if !slices.Equal(active[0].Seats, wantActive) || !slices.Equal(ended[0].Seats, wantEnded) {
			t.Errorf("%s: active.Seats=%v ended.Seats=%v, want %v / %v", tc.name, active[0].Seats, ended[0].Seats, wantActive, wantEnded)
		}
	}
}

func TestListWakeupsRouteFiltersSeatsByCrewAudience(t *testing.T) {
	t.Parallel()
	handler := newSeatVisibilityHandler()
	for _, tc := range seatVisibilityActors() {
		req := httptest.NewRequest(http.MethodGet, "/api/v3/threads/10/wakeups?all=true", nil)
		req.SetPathValue("thread_id", "10")
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, tc.actor))
		rec := httptest.NewRecorder()
		handler.handleListWakeups(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", tc.name, rec.Code, rec.Body.String())
		}
		var payload struct {
			Items []struct {
				Seats []string `json:"seats"`
			} `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("%s: decode: %v", tc.name, err)
		}
		var want []string
		if tc.want {
			want = []string{"desk", "billing"}
		}
		if len(payload.Items) != 1 || !slices.Equal(payload.Items[0].Seats, want) {
			t.Errorf("%s: seats=%v, want %v", tc.name, payload.Items[0].Seats, want)
		}
	}
}

func TestMessagesPageFiltersWakeEventSeatsByCrewAudience(t *testing.T) {
	t.Parallel()
	handler := newSeatVisibilityHandler()
	_, raw, err := domain.EncodeStoredWake(domain.WakeEvent{
		Actor:     domain.SystemEventActor(),
		HasNumber: true,
		Number:    1,
		Seats:     []domain.SeatKey{"desk", "billing"},
		Text:      "check",
		What:      domain.WakeWhatOccurrence,
	}, []int64{77, 88})
	if err != nil {
		t.Fatal(err)
	}
	page := messagingapp.MessagePage{
		Items: []domain.Message{{
			ID:        42,
			ThreadID:  10,
			Kind:      domain.MessageKindSystem,
			Content:   "Wake-up #1: check",
			Event:     string(domain.EventKindWake),
			EventData: raw,
			CreatedAt: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC),
		}},
		Total: 1,
	}
	for _, tc := range seatVisibilityActors() {
		resp, err := handler.buildMessagesPageJSON(t.Context(), tc.actor, 10, page)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got map[string]any
		if err := json.Unmarshal(resp.Items[0].EventData, &got); err != nil {
			t.Fatalf("%s: unmarshal event_data: %v", tc.name, err)
		}
		if _, hasTL := got["target_lineages"]; hasTL {
			t.Errorf("%s: target_lineages must never be served: %v", tc.name, got)
		}
		seatsRaw, hasSeats := got["seats"]
		if tc.want {
			if !hasSeats {
				t.Errorf("%s: expected seats in %v", tc.name, got)
			}
		} else if hasSeats || seatsRaw != nil {
			t.Errorf("%s: expected seats omitted, got %v in %v", tc.name, seatsRaw, got)
		}
	}
}

func TestMessagesPageEnrichesEmptySeatWakeContentByCrewAudience(t *testing.T) {
	t.Parallel()
	handler := newSeatVisibilityHandler()
	zero := 0
	one := 1
	_, emptyRaw, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:       domain.SystemEventActor(),
		DeliveredTo: &zero,
		HasNumber:   true,
		Number:      1,
		Seats:       []domain.SeatKey{"desk", "billing"},
		Text:        "check",
		What:        domain.WakeWhatOccurrence,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, deliveredRaw, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:       domain.SystemEventActor(),
		DeliveredTo: &one,
		HasNumber:   true,
		Number:      2,
		Seats:       []domain.SeatKey{"desk"},
		Text:        "check",
		What:        domain.WakeWhatOccurrence,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, partialRaw, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:       domain.SystemEventActor(),
		DeliveredTo: &one,
		EmptySeats:  []domain.SeatKey{"billing"},
		HasNumber:   true,
		Number:      3,
		Seats:       []domain.SeatKey{"desk", "billing"},
		Text:        "check",
		What:        domain.WakeWhatOccurrence,
	})
	if err != nil {
		t.Fatal(err)
	}
	page := messagingapp.MessagePage{
		Items: []domain.Message{
			{
				ID:        42,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "Wake-up #1: check",
				Event:     string(domain.EventKindWake),
				EventData: emptyRaw,
				CreatedAt: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC),
			},
			{
				ID:        43,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "Wake-up #2: check",
				Event:     string(domain.EventKindWake),
				EventData: deliveredRaw,
				CreatedAt: time.Date(2026, 12, 24, 12, 1, 0, 0, time.UTC),
			},
			{
				ID:        44,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "Wake-up #3: check",
				Event:     string(domain.EventKindWake),
				EventData: partialRaw,
				CreatedAt: time.Date(2026, 12, 24, 12, 2, 0, 0, time.UTC),
			},
		},
		Total: 3,
	}
	for _, tc := range seatVisibilityActors() {
		resp, err := handler.buildMessagesPageJSON(t.Context(), tc.actor, 10, page)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		wantEmpty := "Wake-up #1: check"
		wantPartial := "Wake-up #3: check"
		if tc.want {
			wantEmpty = "Wake-up #1: check (no one on seats: desk, billing)"
			wantPartial = "Wake-up #3: check (no one on seat: billing)"
		}
		if resp.Items[0].Content != wantEmpty {
			t.Errorf("%s: empty seat content=%q, want %q", tc.name, resp.Items[0].Content, wantEmpty)
		}
		if resp.Items[1].Content != "Wake-up #2: check" {
			t.Errorf("%s: delivered seat content=%q, want unchanged", tc.name, resp.Items[1].Content)
		}
		if resp.Items[2].Content != wantPartial {
			t.Errorf("%s: partial empty seat content=%q, want %q", tc.name, resp.Items[2].Content, wantPartial)
		}
		var partialData map[string]any
		if err := json.Unmarshal(resp.Items[2].EventData, &partialData); err != nil {
			t.Fatalf("%s: unmarshal partial event_data: %v", tc.name, err)
		}
		_, hasEmpty := partialData["empty_seats"]
		if hasEmpty != tc.want {
			t.Errorf("%s: has empty_seats=%v, want %v in %v", tc.name, hasEmpty, tc.want, partialData)
		}
	}
}
