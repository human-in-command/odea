package messaging

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type threadCrewStub struct {
	messagingports.StructureOriginRepository
	audience *domain.CrewAudience
	crew     *domain.ThreadCrew
}

func (stub threadCrewStub) GetThreadCrewAudience(context.Context, int64, int64) (*domain.CrewAudience, error) {
	return stub.audience, nil
}

func (stub threadCrewStub) GetThreadCrew(context.Context, int64) (*domain.ThreadCrew, error) {
	if stub.crew == nil {
		return nil, errors.New("unreadable plan")
	}
	return stub.crew, nil
}

func TestOnlyTheOwnerAndTheCrewOpenTheTextsOfACrew(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	read := func(stub threadCrewStub, actor domain.Actor) (*domain.ThreadCrew, error) {
		return (&Service{stores: Stores{StructureOrigins: stub}}).GetThreadCrew(ctx, actor, 7)
	}
	for name, reader := range map[string]struct {
		actor     domain.Actor
		holdsSeat bool
		want      bool
	}{
		"the owner":                   {domain.Actor{Kind: domain.ActorOperator, UserID: 1}, false, true},
		"a session of the crew":       {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 5}, true, true},
		"a session outside the crew":  {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 6}, false, false},
		"a machine without a session": {domain.Actor{Kind: domain.ActorMachine, UserID: 1}, false, false},
		"another account":             {domain.Actor{Kind: domain.ActorOperator, UserID: 2}, false, false},
		"an agent of another account": {domain.Actor{Kind: domain.ActorSession, UserID: 2, SessionID: 8}, true, false},
		"a guest":                     {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, true, false},
	} {
		audience := &domain.CrewAudience{OwnerUserID: 1, HoldsSeat: reader.holdsSeat}
		crew, err := read(threadCrewStub{audience: audience, crew: &domain.ThreadCrew{CrewID: 3}}, reader.actor)
		if err != nil || (crew != nil) != reader.want {
			t.Errorf("%s reads %+v, %v, want the crew %v", name, crew, err, reader.want)
		}
		crew, err = read(threadCrewStub{audience: audience}, reader.actor)
		if crew != nil || (err != nil) != reader.want {
			t.Errorf("%s, on an unreadable plan: %+v, %v, want an error %v", name, crew, err, reader.want)
		}
	}
	if crew, err := read(threadCrewStub{}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}); crew != nil || err != nil {
		t.Errorf("an ordinary thread shows %+v, %v", crew, err)
	}
}
