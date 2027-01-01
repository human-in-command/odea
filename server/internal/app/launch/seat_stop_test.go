package launch

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestTheSessionOfARemovedSeatIsStoppedByOdea(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	for name, endedAt := range map[string]*time.Time{"awake": nil, "asleep": &now} {
		sessions := &endWritersSessionStub{detail: domain.SessionDetail{
			Session:   domain.Session{ID: 101, Code: "c101", Adapter: "gemini", LastSeenAt: now, EndedAt: endedAt},
			MachineID: 5, OwnerUserID: 1,
		}}
		actions := &endWritersOrchStub{hibernated: endedAt != nil, abandonMoved: true}
		err := newEndWritersTestService(actions, sessions, now).StopSeatSession(context.Background(), domain.StoppingSession{SessionID: 101, CrewID: 4, OwnerUserID: 1})
		if err != nil || len(actions.created) != 1 {
			t.Fatalf("%s: %v, %d actions", name, err, len(actions.created))
		}
		if stopped := actions.created[0]; stopped.RequesterKind != domain.RequesterKindOperator || stopped.RequesterHandle != "Odea" || stopped.RequesterSessionID != nil {
			t.Errorf("%s: asked by %s %q", name, stopped.RequesterKind, stopped.RequesterHandle)
		}
	}
}
