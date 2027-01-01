package launch

import (
	"context"
	"errors"
	"testing"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
)

func TestAnAgreedLaunchChecksItsThreadsAgain(t *testing.T) {
	t.Parallel()
	owner := int64(3)
	messaging := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries:    joinedThreadQueries{thread: domain.Thread{ID: 42, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}},
		ParticipantReads: joinedParticipantReads{},
	}, nil, nil, nil)
	service := &Service{messaging: messaging}
	for _, input := range []string{`{"ThreadID":42}`, `{"OriginThreadID":42}`} {
		made, err := service.RepeatKeptGesture(context.Background(), domain.KeptGesture{
			Asker: domain.Actor{Kind: domain.ActorSession, UserID: 8, AgentID: 5, SessionID: 50},
			Call:  domain.KeptCallLaunchSession, Input: []byte(input),
		})
		if !errors.Is(err, domain.ErrNotFound) || made.ThreadID != 0 {
			t.Errorf("%s: made %+v, %v, want the thread refused", input, made, err)
		}
	}
}
