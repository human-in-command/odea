package launch

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestOnlyASignedInOwnerLaunchesIntoASeat(t *testing.T) {
	handler := NewHandler(Deps{Logger: slog.New(slog.DiscardHandler)})
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  int
	}{
		"an agent": {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}, http.StatusForbidden},
		"a guest":  {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, http.StatusForbidden},
		"nobody":   {domain.Actor{}, http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/crews/8/seats/desk/launch", strings.NewReader(`{"machine":"host"}`))
		resp := httptest.NewRecorder()
		handler.handleUILaunchIntoSeat(resp, req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, tc.actor)))
		if resp.Code != tc.want {
			t.Errorf("%s: %d %s", name, resp.Code, resp.Body)
		}
	}
}

func TestConnectorActionToJSONHidesStructureOrigin(t *testing.T) {
	handler := NewHandler(Deps{Logger: slog.New(slog.DiscardHandler)})
	act := domain.Action{
		ID:         77,
		Type:       domain.ActionTypeSessionSpawn,
		Parameters: []byte(`{"role":"Technical","tool":"claude-code"}`),
		StructureOrigin: &domain.StructureOrigin{
			CrewID: 7, StructureID: 3, Version: 2,
			Kind: domain.StructureObjectSeat, Key: "desk", Constraint: string(domain.SeatConstraintReinforcement),
		},
		OriginAudience: domain.CrewAudience{OwnerUserID: 1},
	}
	wire := handler.ConnectorActionToJSON(context.Background(), act)
	if wire.StructureOrigin != nil {
		t.Fatalf("ConnectorActionToJSON exposed StructureOrigin to machine: %+v", wire.StructureOrigin)
	}
	for label, forbidden := range map[string]domain.Actor{
		"machine":          {Kind: domain.ActorMachine, UserID: 1, MachineID: 5},
		"gateway":          {Kind: domain.ActorGateway, UserID: 1},
		"other user":       {Kind: domain.ActorOperator, UserID: 2},
		"unseated session": {Kind: domain.ActorSession, UserID: 1, SessionID: 44},
	} {
		if got := httpx.ActionToJSONFor(forbidden, act); got.StructureOrigin != nil {
			t.Errorf("ActionToJSONFor(%s) exposed StructureOrigin: %+v", label, got.StructureOrigin)
		}
	}
	if got := httpx.ActionToJSONFor(domain.Actor{Kind: domain.ActorOperator, UserID: 1}, act); got.StructureOrigin == nil || got.StructureOrigin.Key != "desk" {
		t.Errorf("ActionToJSONFor(owner) = %+v, want origin desk", got.StructureOrigin)
	}
	act.OriginAudience.HoldsSeat = true
	if got := httpx.ActionToJSONFor(domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 44}, act); got.StructureOrigin == nil || got.StructureOrigin.Key != "desk" {
		t.Errorf("ActionToJSONFor(seated colleague) = %+v, want origin desk", got.StructureOrigin)
	}
}
