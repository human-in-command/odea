package launch

import (
	"context"
	"testing"

	"odea/server/internal/domain"
)

type recordedRule struct{ asked []domain.AskedGesture }

func (rule *recordedRule) ObserveGesture(_ context.Context, asked domain.AskedGesture) error {
	rule.asked = append(rule.asked, asked)
	return nil
}

func (*recordedRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func (*recordedRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, _ domain.KeptGesture) error {
	return stopped
}

func TestALaunchIsJudgedInTheThreadItsActionKeeps(t *testing.T) {
	for name, tc := range map[string]struct{ named, origin, want int64 }{
		"a named thread":              {named: 9, origin: 7, want: 9},
		"the thread of the requester": {origin: 7, want: 7},
		"a launch without any thread": {},
	} {
		rule, orch := &recordedRule{}, &lot1aOrchRepo{}
		service := &Service{stores: Stores{Launches: orch}, gestures: rule}
		_, err := service.createLaunchActionInTx(context.Background(), launchCreationInput{
			actor: domain.Actor{Kind: domain.ActorSession, AgentID: 4, SessionID: 5}, threadID: tc.named, originThreadID: tc.origin,
		})
		if err != nil || len(rule.asked) != 1 || rule.asked[0].Thread != tc.want {
			t.Errorf("%s: asked %+v, %v, want thread %d", name, rule.asked, err, tc.want)
			continue
		}
		if kept := orch.createdActions[0].OriginThreadID; (kept == nil) != (tc.want == 0) || (kept != nil && *kept != tc.want) {
			t.Errorf("%s: the action keeps thread %v, want %d", name, kept, tc.want)
		}
	}
}
