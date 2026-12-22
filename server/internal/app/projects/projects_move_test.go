package projects

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
)

type movePresenceStore struct {
	projectports.Presence
	presences []domain.RepositoryPresence
	live      []string
}

func (f movePresenceStore) ListPresencesForRepo(context.Context, int64) ([]domain.RepositoryPresence, error) {
	return f.presences, nil
}

func (f movePresenceStore) ListLiveSessionFolders(context.Context, int64, int64, time.Time) ([]string, error) {
	return f.live, nil
}

type moveLookups struct {
	projectports.RepositoryLookups
	owner *domain.Repository
}

func (f moveLookups) GetRepositoryByPresencePath(context.Context, int64, int64, string) (domain.Repository, bool, error) {
	if f.owner == nil {
		return domain.Repository{}, false, nil
	}
	return *f.owner, true, nil
}

func moveService(presence movePresenceStore, lookups moveLookups) *Service {
	return NewService(nil, Stores{Presence: presence, RepositoryLookups: lookups}, ports.RealClock{})
}

var (
	moveRepo    = domain.Repository{ID: 1, OwnerUserID: 9, DisplayName: "app"}
	moveMachine = domain.Machine{ID: 4, Name: "box"}
	declared    = []domain.RepositoryPresence{{RepositoryID: 1, MachineID: 4, Path: "/home/a/app"}}
)

func TestGuardPresenceChangeRefusesAnAgentWorkedInFolder(t *testing.T) {
	s := moveService(movePresenceStore{presences: declared, live: []string{"/home/a/app/pkg"}}, moveLookups{})
	for _, kind := range []domain.ActorKind{domain.ActorSession, domain.ActorMachine} {
		ref, err := s.guardPresenceChange(context.Background(), domain.Actor{Kind: kind}, moveRepo, moveMachine, "/srv/app", false)
		if err != nil || ref == nil || ref.Code != apiv3.CodeAmbiguousRepositoryMove {
			t.Fatalf("actor kind %v without confirmation: ref %+v, err %v", kind, ref, err)
		}
	}
}

func TestGuardPresenceChangePassesWhenConfirmed(t *testing.T) {
	s := moveService(movePresenceStore{presences: declared, live: []string{"/home/a/app/pkg"}}, moveLookups{})
	ref, err := s.guardPresenceChange(context.Background(), domain.Actor{Kind: domain.ActorSession}, moveRepo, moveMachine, "/srv/app", true)
	if err != nil || ref != nil {
		t.Fatalf("confirmed change: ref %+v, err %v", ref, err)
	}
}

// Only the interface operator is exempt: never a session, even one the person launched.
func TestGuardPresenceChangeExemptsOnlyTheOperator(t *testing.T) {
	s := moveService(movePresenceStore{presences: declared, live: []string{"/home/a/app/pkg"}}, moveLookups{})
	ref, err := s.guardPresenceChange(context.Background(), domain.Actor{Kind: domain.ActorOperator}, moveRepo, moveMachine, "/srv/app", false)
	if err != nil || ref != nil {
		t.Fatalf("operator without confirmation: ref %+v, err %v", ref, err)
	}
	ref, err = s.guardPresenceChange(context.Background(), domain.Actor{Kind: domain.ActorSession, SessionID: 7}, moveRepo, moveMachine, "/srv/app", false)
	if err != nil || ref == nil || ref.Code != apiv3.CodeAmbiguousRepositoryMove {
		t.Fatalf("session without confirmation: ref %+v, err %v", ref, err)
	}
}

func TestGuardPresenceChangeRefusesAFolderAnotherProjectDeclares(t *testing.T) {
	other := domain.Repository{ID: 2, OwnerUserID: 9, DisplayName: "other-app"}
	s := moveService(movePresenceStore{presences: declared}, moveLookups{owner: &other})
	ref, err := s.guardPresenceChange(context.Background(), domain.Actor{Kind: domain.ActorSession}, moveRepo, moveMachine, "/srv/other", false)
	if err != nil || ref == nil || ref.Code != apiv3.CodeAmbiguousRepositoryMove || ref.Why == "" || ref.WhatToDo == "" {
		t.Fatalf("folder of another project: ref %+v, err %v", ref, err)
	}
	same := moveRepo
	s = moveService(movePresenceStore{presences: declared}, moveLookups{owner: &same})
	if ref, err := s.guardPresenceChange(context.Background(), domain.Actor{Kind: domain.ActorSession}, moveRepo, moveMachine, "/srv/app", false); err != nil || ref != nil {
		t.Fatalf("folder of the same project, idle declared folder: ref %+v, err %v", ref, err)
	}
}
