package ui

import (
	"context"
	"errors"
	"odea/shared/apiv3"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

// teamVisibilityRepo is the team read side of the Work / Personal filter, with one failing read.
type teamVisibilityRepo struct {
	uiports.UITeamVisibilityRepository
	threadsErr error
	avails     []uiports.UITeamAvailabilityRef
	availsErr  error
}

func (r *teamVisibilityRepo) ListTeamThreadRefs(context.Context, []int64) ([]uiports.UITeamThreadRef, error) {
	return nil, r.threadsErr
}

func (r *teamVisibilityRepo) ListUserTeamAvailabilities(context.Context, []int64, int64) ([]uiports.UITeamAvailabilityRef, error) {
	return r.avails, r.availsErr
}

func teamVisibilityHandler(team *teamVisibilityRepo, idx *projectIndexUIRepo) *Handler {
	clock := ports.NewFakeClock(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	stores := uiapp.Stores{TeamVisibility: team, ProjectIndex: idx}
	return &Handler{deps: Deps{
		UI:    uiapp.NewService(stores, clock, "test"),
		Reads: &httpx.ReadModel{},
	}}
}

// Without a filter every team stays, whatever the reads do.
func TestTeamsVisibleUnderKeepsEveryTeamWithoutFilter(t *testing.T) {
	h := teamVisibilityHandler(&teamVisibilityRepo{threadsErr: errors.New("db unavailable")}, &projectIndexUIRepo{})
	got, _ := h.teamsVisibleUnder(context.Background(), 7, []int64{1, 2}, domain.SpaceKeyAll)
	if !got[1] || !got[2] {
		t.Fatalf("visibility without a filter = %v, want every team", got)
	}
}

// A failed team-thread read hides every team under a filter.
func TestTeamsVisibleUnderHidesTeamsWhenThreadsFail(t *testing.T) {
	h := teamVisibilityHandler(&teamVisibilityRepo{threadsErr: errors.New("db unavailable")}, &projectIndexUIRepo{})
	got, _ := h.teamsVisibleUnder(context.Background(), 7, []int64{1, 2}, "work")
	if got[1] || got[2] {
		t.Fatalf("visibility under a filter = %v, want every team hidden", got)
	}
}

// A failed availability read hides the team under a filter, even with nothing else against it.
func TestTeamsVisibleUnderHidesTeamWhenAvailabilitiesFail(t *testing.T) {
	h := teamVisibilityHandler(&teamVisibilityRepo{availsErr: errors.New("db unavailable")}, &projectIndexUIRepo{})
	got, _ := h.teamsVisibleUnder(context.Background(), 7, []int64{1}, "work")
	if got[1] {
		t.Fatalf("visibility under a filter = %v, want the team hidden", got)
	}
}

// An unreadable project index hides a team whose agent works in a project under a filter.
func TestTeamsVisibleUnderHidesTeamWhenProjectIndexFails(t *testing.T) {
	team := &teamVisibilityRepo{avails: []uiports.UITeamAvailabilityRef{{TeamID: 1, Repo: "repo-a", MachineID: 3}}}
	h := teamVisibilityHandler(team, &projectIndexUIRepo{err: errors.New("db unavailable")})
	got, unread := h.teamsVisibleUnder(context.Background(), 7, []int64{1}, "work")
	if got[1] {
		t.Fatalf("visibility under a filter = %v, want the team hidden", got)
	}
	if len(unread) != 1 || unread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", unread)
	}
}
