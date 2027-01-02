package launch

import (
	"context"
	"testing"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

type replacedSeatRule struct {
	session int64
	levels  domain.SeatLevels
}

func (replacedSeatRule) ObserveGesture(context.Context, domain.AskedGesture) error { return nil }

func (replacedSeatRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func (replacedSeatRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, _ domain.KeptGesture) error {
	return stopped
}

func (rule replacedSeatRule) LevelBounds(_ context.Context, asked domain.AskedGesture) domain.SeatLevels {
	if len(asked.Targets) == 1 && asked.Targets[0].Session == rule.session {
		return rule.levels
	}
	return domain.SeatLevels{}
}

func TestAReplacementRefusedAtOnceKeepsTheLevelsOfTheReplacedSession(t *testing.T) {
	svc, repo, _ := reliefEnv(t, reliefParams, nil)
	svc.gestures = replacedSeatRule{session: 4, levels: domain.SeatLevels{Lowest: domain.CognitiveLevelMax, Highest: domain.CognitiveLevelMax}}
	reportRefusal(t, svc)
	if next := chainSpawnOf(repo); next != nil {
		t.Fatalf("launched outside the levels: %s", next.Parameters)
	}
}

type handoffOfLaunch struct {
	launchports.ReliefRepository
	handoff domain.Handoff
}

func (r handoffOfLaunch) GetHandoffByActionID(context.Context, int64) (domain.Handoff, error) {
	return r.handoff, nil
}

func TestARetryKeepsWhatTheOwnerChose(t *testing.T) {
	seat := domain.SeatLevels{Highest: domain.CognitiveLevelStandard}
	chosen := domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}
	named := []byte(`{"requester_named":true}`)
	for name, tc := range map[string]struct {
		requester domain.RequesterKind
		params    string
		handoff   domain.Handoff
		want      domain.SeatLevels
	}{
		"a level the owner asked":  {requester: domain.RequesterKindHuman, params: `{"level":"expert"}`, want: chosen},
		"a level an agent asked":   {requester: domain.RequesterKindAgent, params: `{"level":"expert"}`, want: seat},
		"a setup the owner named":  {params: `{"handoff_id":1}`, handoff: domain.Handoff{RequesterKind: domain.RequesterKindHuman, Parameters: named}},
		"a setup an agent named":   {params: `{"handoff_id":1}`, handoff: domain.Handoff{RequesterKind: domain.RequesterKindAgent, Parameters: named}, want: seat},
		"a handoff left to choose": {params: `{"handoff_id":1}`, handoff: domain.Handoff{RequesterKind: domain.RequesterKindHuman}, want: seat},
	} {
		svc, _, _ := reliefEnv(t, reliefParams, nil)
		svc.gestures = replacedSeatRule{session: 4, levels: seat}
		svc.stores.Relief = handoffOfLaunch{handoff: tc.handoff}
		target := int64(4)
		failed := domain.Action{RequesterKind: tc.requester, TargetSessionID: &target, Parameters: []byte(tc.params)}
		if got := shared.LevelBoundsIn(svc.withRetryBounds(context.Background(), failed)); got != tc.want {
			t.Errorf("%s: bounds %+v, want %+v", name, got, tc.want)
		}
	}
}
