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
	audience  *domain.CrewAudience
	crew      *domain.ThreadCrew
	escalated map[int64]domain.StructureOriginReading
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

func (stub threadCrewStub) ListEscalatedRequestOrigins(context.Context, []int64, int64) (map[int64]domain.StructureOriginReading, error) {
	return stub.escalated, nil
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

func TestListEscalatedRequestOriginsAudience(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	escalated := domain.StructureOrigin{
		CrewID:      3,
		StructureID: 5,
		Version:     2,
		Kind:        domain.StructureObjectSeat,
		Key:         "desk",
		Constraint:  "answer_within",
	}
	for name, tc := range map[string]struct {
		actor     domain.Actor
		holdsSeat bool
		want      bool
	}{
		"owner":           {domain.Actor{Kind: domain.ActorOperator, UserID: 1}, false, true},
		"crew member":     {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 5}, true, true},
		"outside session": {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 6}, false, false},
		"guest":           {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, true, false},
		"other account":   {domain.Actor{Kind: domain.ActorOperator, UserID: 2}, false, false},
	} {
		svc := &Service{stores: Stores{StructureOrigins: threadCrewStub{
			escalated: map[int64]domain.StructureOriginReading{
				101: {Origin: escalated, Audience: domain.CrewAudience{OwnerUserID: 1, HoldsSeat: tc.holdsSeat}},
			},
		}}}
		got, err := svc.ListEscalatedRequestOrigins(ctx, tc.actor, []int64{101})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, ok := got[101]; ok != tc.want {
			t.Errorf("%s: got %+v, want present=%v", name, got, tc.want)
		}
	}
}
