package machines

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func launchStatesFixture() (machinesapp.MachinesOverviewSnapshot, []machinesports.OverviewInstallationRow, []domain.Installation) {
	caps := []byte(`{"repositories":[
		{"name":"app","path":"/srv/app","source":"session"},
		{"name":"pending","path":"/srv/pending","source":"session","to_approve":true},
		{"name":"ignored","path":"/srv/ignored","source":"session"}
	]}`)
	snap := machinesapp.MachinesOverviewSnapshot{
		Machines: []machinesports.OverviewMachineRow{{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner"}},
		Choices: []machinesports.MachineInventoryChoiceRow{
			{MachineID: 1, Kind: "repository", Key: "/srv/app", State: "confirmed"},
			{MachineID: 1, Kind: "repository", Key: "/srv/gone", State: "confirmed"},
		},
		IgnoredRepos: []machinesports.MachineIgnoredRepoRow{{MachineID: 1, Key: "/srv/ignored"}},
	}
	rows := []machinesports.OverviewInstallationRow{{ID: 11, Tool: "claude-code", Capabilities: caps}}
	insts := []domain.Installation{{ID: 11, MachineID: 1, Tool: "claude-code", Capabilities: caps}}
	return snap, rows, insts
}

func TestMachineOverviewLaunchNumbersFollowTheProjectStates(t *testing.T) {
	snap, rows, insts := launchStatesFixture()
	idx := buildOverviewMachineIndexes(snap)
	idx.launchRules = map[int64]*domain.OwnerLaunchRules{
		7: {Installations: map[int64][]domain.Installation{1: insts}, Available: map[int64][]domain.Installation{1: insts}},
	}
	instRes := buildMachineInstallationsAndRepos(1, rows, idx)
	handler := &Handler{}
	var machIdx *domain.ProjectIndex
	reposOut, _, _ := handler.buildMachineRepositories(context.Background(), 7, 1, domain.SpaceKeyAll, instRes.reposByKey, idx, &machIdx, machinesapp.NewUnreadParts(nil), idx.launchRules[7])

	want := map[string]apiv3.ProjectLaunchState{
		"/srv/app":     apiv3.ProjectLaunchLaunchable,
		"/srv/pending": apiv3.ProjectLaunchToApprove,
	}
	states := 0
	for _, repo := range reposOut {
		if repo.LaunchState != nil {
			states++
		}
		if got, ok := want[repo.Key]; ok && (repo.LaunchState == nil || *repo.LaunchState != got) {
			t.Errorf("%s: state %v, want %q", repo.Key, repo.LaunchState, got)
		}
		if (repo.Key == "/srv/ignored" || repo.Key == "/srv/gone") && repo.LaunchState != nil {
			t.Errorf("%s is ignored or missing but carries a state %q", repo.Key, *repo.LaunchState)
		}
	}
	if states != 2 {
		t.Fatalf("states = %d, want 2 counted projects", states)
	}

	actor := domain.Actor{UserID: 7, Kind: domain.ActorOperator}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	detail := machinesapp.MachineOverviewDetail{Machine: snap.Machines[0], Installations: rows}
	out := handler.buildMachineOverviewJSON(context.Background(), actor, domain.SpaceKeyAll, now, detail, idx, &machIdx, machinesapp.NewUnreadParts(nil))
	if out.LaunchState == nil || *out.LaunchState != apiv3.MachineLaunchSome {
		t.Fatalf("machine launch state = %v, want some", out.LaunchState)
	}
	if out.CountedProjects == nil || *out.CountedProjects != states || out.LaunchableProjects == nil || *out.LaunchableProjects != 1 {
		t.Fatalf("counts = %v/%v, want 1 of %d", out.LaunchableProjects, out.CountedProjects, states)
	}
}

func TestMachineOverviewLaunchStatesAbsentWhenRulesUnread(t *testing.T) {
	snap, rows, _ := launchStatesFixture()
	idx := buildOverviewMachineIndexes(snap)
	handler := &Handler{}
	var machIdx *domain.ProjectIndex
	actor := domain.Actor{UserID: 7, Kind: domain.ActorOperator}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	detail := machinesapp.MachineOverviewDetail{Machine: snap.Machines[0], Installations: rows}
	out := handler.buildMachineOverviewJSON(context.Background(), actor, domain.SpaceKeyAll, now, detail, idx, &machIdx, machinesapp.NewUnreadParts(nil))
	if out.LaunchState != nil || out.LaunchableProjects != nil || out.CountedProjects != nil {
		t.Fatalf("launch state %v, counts %v/%v, want all absent", out.LaunchState, out.LaunchableProjects, out.CountedProjects)
	}
	for _, repo := range out.Repositories {
		if repo.LaunchState != nil {
			t.Fatalf("%s carries a state although the rules are unread", repo.Key)
		}
	}
}

func TestOverviewAssemblyLaunchStatesAbsentWhenSnapshotReadFailed(t *testing.T) {
	snap, rows, insts := launchStatesFixture()
	snap.Unread = []apiv3.UnreadPart{apiv3.UnreadPartMachineChoices}
	snap.LaunchRules = map[int64]*domain.OwnerLaunchRules{
		7: {Installations: map[int64][]domain.Installation{1: insts}, Available: map[int64][]domain.Installation{1: insts}},
	}
	snap.DetailsByMachine = map[int64]machinesapp.MachineOverviewDetail{1: {Machine: snap.Machines[0], Installations: rows}}
	handler := &Handler{deps: Deps{LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
		return map[int64]domain.SpaceSet{}, nil
	}}}
	actor := domain.Actor{UserID: 7, Kind: domain.ActorOperator}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	machines, _, unread := handler.assembleMachinesOverview(context.Background(), actor, domain.SpaceKeyAll, now, snap, nil)
	if len(machines) != 1 {
		t.Fatalf("machines = %d, want 1", len(machines))
	}
	out := machines[0]
	if out.LaunchState != nil || out.LaunchableProjects != nil || out.CountedProjects != nil {
		t.Fatalf("launch state %v, counts %v/%v, want absent", out.LaunchState, out.LaunchableProjects, out.CountedProjects)
	}
	if !containsPart(unread, apiv3.UnreadPartMachineChoices) {
		t.Fatalf("unread = %v, want the machine choices part named", unread)
	}
}

func TestMachineOverviewLaunchStateAbsentWhenProjectIndexUnreadInSpace(t *testing.T) {
	snap, rows, insts := launchStatesFixture()
	idx := buildOverviewMachineIndexes(snap)
	idx.launchRules = map[int64]*domain.OwnerLaunchRules{
		7: {Installations: map[int64][]domain.Installation{1: insts}, Available: map[int64][]domain.Installation{1: insts}},
	}
	handler := &Handler{deps: Deps{LoadProjectIndex: func(context.Context, int64) (*domain.ProjectIndex, error) {
		return nil, errors.New("project index unavailable")
	}}}
	var machIdx *domain.ProjectIndex
	actor := domain.Actor{UserID: 7, Kind: domain.ActorOperator}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	detail := machinesapp.MachineOverviewDetail{Machine: snap.Machines[0], Installations: rows}
	unread := machinesapp.NewUnreadParts(slog.New(slog.NewTextHandler(io.Discard, nil)))
	out := handler.buildMachineOverviewJSON(context.Background(), actor, "sp-1", now, detail, idx, &machIdx, unread)
	if out.LaunchState != nil || out.LaunchableProjects != nil || out.CountedProjects != nil {
		t.Fatalf("launch state %v, counts %v/%v, want absent", out.LaunchState, out.LaunchableProjects, out.CountedProjects)
	}
	if !containsPart(unread.List(), apiv3.UnreadPartProjectIndex) {
		t.Fatalf("unread = %v, want the project index part named", unread.List())
	}
}

func containsPart(parts []apiv3.UnreadPart, want apiv3.UnreadPart) bool {
	for _, p := range parts {
		if p == want {
			return true
		}
	}
	return false
}
