package launch

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestLaunchOutsideThread(t *testing.T) {
	t.Parallel()
	owner, other := int64(1), int64(2)
	msgs := &lot1aMsgRepo{}
	msgSvc := newTestMessagingService(nil, msgs, nil, nil, nil)
	svc := newTestService(stubTxManager{}, lot1aStores(&lot1aOrchRepo{}), lot1aAccountStores(&lot1aOrchRepo{}), nil, nil, msgSvc, nil, &stubClock{})
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 6, SessionID: 60}
	for ownerID, want := range map[*int64]struct {
		status int
		code   apiv3.RefusalCode
	}{&owner: {403, apiv3.CodeNotParticipant}, &other: {404, apiv3.CodeNotFound}} {
		th := domain.Thread{ID: 10, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: ownerID}
		assertRefusal(t, svc.launchCheckThreadParticipant(context.Background(), session, th, launchRefusalContext{}, launchSelection{}), want.status, want.code)
	}
}
