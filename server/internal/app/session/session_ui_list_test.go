package session

import (
	"context"
	"errors"
	sessionports "odea/server/internal/ports/session"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type sessionUIListStubRepo struct {
	sessions        []sessionports.UISessionListRow
	sessionsErr     error
	parts           []sessionports.AgentThreadParticipationRow
	partsErr        error
	lastMsgs        map[int64]time.Time
	lastMsgsErr     error
	openActions     []sessionports.SessionOpenActionRow
	openActionsErr  error
	takeovers       []domain.SessionTakeover
	takeoversErr    error
	installations   []sessionports.UIInstallationRow
	installationsEr error
	lastLegacyArg   []int64
	secondaryCalled bool
}

var _ sessionports.SessionUIListRepository = (*sessionUIListStubRepo)(nil)

func (r *sessionUIListStubRepo) ListUISessions(context.Context, int64) ([]sessionports.UISessionListRow, error) {
	if r.sessionsErr != nil {
		return nil, r.sessionsErr
	}
	return r.sessions, nil
}

func (r *sessionUIListStubRepo) ListAgentThreadParticipations(context.Context, []int64) ([]sessionports.AgentThreadParticipationRow, error) {
	r.secondaryCalled = true
	if r.partsErr != nil {
		return nil, r.partsErr
	}
	return r.parts, nil
}

func (r *sessionUIListStubRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	r.secondaryCalled = true
	if r.lastMsgsErr != nil {
		return nil, r.lastMsgsErr
	}
	return r.lastMsgs, nil
}

func (r *sessionUIListStubRepo) ListUISessionActions(_ context.Context, _ []int64, legacySpawnIDs []int64) ([]sessionports.SessionOpenActionRow, error) {
	r.secondaryCalled = true
	r.lastLegacyArg = legacySpawnIDs
	if r.openActionsErr != nil {
		return nil, r.openActionsErr
	}
	return r.openActions, nil
}

func (r *sessionUIListStubRepo) ListSessionTakeoversByCode(context.Context, int64, []string) ([]domain.SessionTakeover, error) {
	return nil, nil
}

func (r *sessionUIListStubRepo) ListSessionTakeoverSources(context.Context, int64, []int64) ([]domain.SessionTakeover, error) {
	r.secondaryCalled = true
	if r.takeoversErr != nil {
		return nil, r.takeoversErr
	}
	return r.takeovers, nil
}

func (r *sessionUIListStubRepo) ListUIInstallations(context.Context, []int64) ([]sessionports.UIInstallationRow, error) {
	r.secondaryCalled = true
	if r.installationsEr != nil {
		return nil, r.installationsEr
	}
	return r.installations, nil
}

func TestGetUISessionsSnapshotEmptySkipsSecondaryReads(t *testing.T) {
	t.Parallel()
	repo := &sessionUIListStubRepo{}
	svc := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test")

	snap, err := svc.GetUISessionsSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Sessions) != 0 || repo.secondaryCalled {
		t.Fatalf("expected empty sessions and no secondary reads, got len=%d secondary=%v", len(snap.Sessions), repo.secondaryCalled)
	}
}

func TestGetUISessionsSnapshotErrorPropagates(t *testing.T) {
	t.Parallel()
	repo := &sessionUIListStubRepo{sessionsErr: errors.New("db down")}
	svc := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test")

	if _, err := svc.GetUISessionsSnapshot(context.Background(), 1); err == nil {
		t.Fatal("expected error when ListUISessions fails")
	}
	if repo.secondaryCalled {
		t.Fatal("expected secondary reads to be skipped on ListUISessions error")
	}
}

func TestGetUISessionsSnapshotFullAggregation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	act13 := int64(500)
	repo := &sessionUIListStubRepo{
		sessions: []sessionports.UISessionListRow{
			{ID: 11, AgentID: 1, MachineID: 10, Code: "s11", Agent: "alice", AgentType: "claude-code", StartedAt: now, LastSeenAt: now},
			{ID: 12, AgentID: 1, MachineID: 10, Code: "s12", Agent: "alice", AgentType: "claude-code", StartedAt: now, LastSeenAt: now},
			{ID: 13, AgentID: 2, MachineID: 20, Code: "s13", Agent: "bob", AgentType: "gemini", StartedAt: now, LastSeenAt: now, SpawnActionID: &act13, SpawnActionType: "odea/host.session.spawn", SpawnParameters: []byte(`{"level":"advanced"}`)},
		},
		parts: []sessionports.AgentThreadParticipationRow{
			{AgentID: 1, ThreadID: 42, Subject: "Topic A", State: "open"},
			{AgentID: 2, ThreadID: 50, Subject: "Topic B", State: "closed"},
		},
		lastMsgs: map[int64]time.Time{11: now.Add(time.Minute)},
		openActions: []sessionports.SessionOpenActionRow{
			{TargetSessionID: 11, ID: 101, Type: domain.ActionTypeSessionCompact, State: "queued", RequestedAt: now},
			{TargetSessionID: 11, ID: 100, Type: domain.ActionTypeSessionCompact, State: "running", RequestedAt: now},
			{TargetSessionID: 11, ID: 102, Type: domain.ActionTypeSessionTerminate, State: "queued", RequestedAt: now},
			{TargetSessionID: 11, ID: 103, Type: domain.ActionTypeSessionEffortSet, State: "queued", Parameters: []byte(`{"reasoning":"high"}`), RequestedAt: now},
			{TargetSessionID: 12, ID: 104, Type: domain.ActionTypeSessionEffortSet, State: "queued", Parameters: []byte(`{"effort":"medium"}`), RequestedAt: now},
		},
		takeovers: []domain.SessionTakeover{
			{SuccessorID: 12, PreviousID: 11, PreviousCode: "s11", PreviousName: "Lead"},
			{SuccessorID: 12, PreviousID: 9, PreviousCode: "s9", PreviousName: "Older"},
		},
		installations: []sessionports.UIInstallationRow{
			{ID: 1, MachineID: 10, Tool: "claude-code", Capabilities: []byte(`{"present":{"odea/session.effort.set":{"via":"cli"}}}`)},
		},
	}
	svc := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test")

	snap, err := svc.GetUISessionsSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.SessionIDs) != 3 || len(snap.MachineIDs) != 2 {
		t.Fatalf("unexpected IDs: sessions=%v machines=%v", snap.SessionIDs, snap.MachineIDs)
	}
	if len(snap.PartsByAgent[1]) != 1 || len(snap.PartsByAgent[2]) != 1 {
		t.Fatalf("unexpected PartsByAgent: %+v", snap.PartsByAgent)
	}
	if snap.CompactionBySess[11].ID != 101 || snap.RequestedEndBySess[11].ID != 102 {
		t.Fatalf("unexpected compact/end actions: compact=%+v end=%+v", snap.CompactionBySess[11], snap.RequestedEndBySess[11])
	}
	if snap.RequestedEffortBySess[11].Level != "high" || snap.RequestedEffortBySess[12].Level != "medium" {
		t.Fatalf("unexpected effort actions: s11=%+v s12=%+v", snap.RequestedEffortBySess[11], snap.RequestedEffortBySess[12])
	}
	if snap.TakeoverOfBySess[12].ID != 11 || snap.TakeoverOfBySess[12].Name != "Lead" {
		t.Fatalf("unexpected takeover: %+v", snap.TakeoverOfBySess[12])
	}
	if !snap.SpawnedByAgora[12] || !snap.SpawnedByAgora[13] || snap.SpawnedByAgora[11] {
		t.Fatalf("unexpected SpawnedByAgora: %+v", snap.SpawnedByAgora)
	}
	if snap.RequestedLevels[13] != "advanced" {
		t.Fatalf("expected requested level advanced for session 13, got %q", snap.RequestedLevels[13])
	}
	if string(snap.Sessions[0].InstCaps) == "" {
		t.Fatal("expected InstCaps hydrated from ListUIInstallations")
	}
}

func TestGetUISessionsSnapshotNullSpawnActionFallback(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	actGold := int64(700)
	repo := &sessionUIListStubRepo{
		sessions: []sessionports.UISessionListRow{
			{ID: 1, AgentID: 1, MachineID: 10, Code: "g1", StartedAt: now, LastSeenAt: now, SpawnActionID: &actGold, SpawnActionType: "odea/host.session.spawn", SpawnParameters: []byte(`{"level":"expert"}`)},
			{ID: 2, AgentID: 1, MachineID: 10, Code: "n1", StartedAt: now, LastSeenAt: now}, // SpawnActionID is nil (legacy row)
			{ID: 3, AgentID: 1, MachineID: 10, Code: "e1", StartedAt: now, LastSeenAt: now}, // SpawnActionID is nil (external session)
		},
		openActions: []sessionports.SessionOpenActionRow{
			{TargetSessionID: 2, ID: 400, Type: "odea/host.session.spawn", State: "done", Parameters: []byte(`{"level":"basic"}`), IsFinished: true, RequestedAt: now},
		},
	}
	svc := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test")

	snap, err := svc.GetUISessionsSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Sessions) != 3 {
		t.Fatalf("expected all 3 sessions preserved (including NULL spawn_action_id), got %d", len(snap.Sessions))
	}
	if len(repo.lastLegacyArg) != 2 || repo.lastLegacyArg[0] != 2 || repo.lastLegacyArg[1] != 3 {
		t.Fatalf("expected only NULL spawn_action_id sessions passed to fallback, got %v", repo.lastLegacyArg)
	}
	if !snap.SpawnedByAgora[1] || !snap.SpawnedByAgora[2] || snap.SpawnedByAgora[3] {
		t.Fatalf("unexpected SpawnedByAgora: %+v", snap.SpawnedByAgora)
	}
	if snap.RequestedLevels[1] != "expert" || snap.RequestedLevels[2] != "" || snap.RequestedLevels[3] != "" {
		t.Fatalf("unexpected RequestedLevels: %+v", snap.RequestedLevels)
	}
}

func TestGetUISessionsSnapshotBestEffortSecondaryErrors(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	repo := &sessionUIListStubRepo{
		sessions:        []sessionports.UISessionListRow{{ID: 11, AgentID: 1, MachineID: 10, Code: "s11", StartedAt: now, LastSeenAt: now}},
		partsErr:        errors.New("parts failed"),
		lastMsgsErr:     errors.New("msgs failed"),
		openActionsErr:  errors.New("actions failed"),
		takeoversErr:    errors.New("takeovers failed"),
		installationsEr: errors.New("installations failed"),
	}
	svc := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test")

	snap, err := svc.GetUISessionsSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("expected nil error on secondary failures, got %v", err)
	}
	if len(snap.Sessions) != 1 || len(snap.MachineIDs) != 1 {
		t.Fatalf("expected primary session preserved, got %+v", snap)
	}
	if len(snap.PartsByAgent) != 0 || len(snap.LastMsgBySession) != 0 || len(snap.SpawnedByAgora) != 0 {
		t.Fatal("expected empty secondary maps on secondary errors")
	}
}

func TestGetUISessionsSnapshotRequestedLevelsIgnoreActionTypeAndLegacy(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	other := int64(701)
	repo := &sessionUIListStubRepo{
		sessions: []sessionports.UISessionListRow{
			{ID: 1, AgentID: 1, MachineID: 10, Code: "o1", StartedAt: now, LastSeenAt: now, SpawnActionID: &other, SpawnActionType: "other", SpawnParameters: []byte(`{"level":"expert"}`)},
			{ID: 2, AgentID: 1, MachineID: 10, Code: "l1", StartedAt: now, LastSeenAt: now},
		},
		openActions: []sessionports.SessionOpenActionRow{
			{TargetSessionID: 2, ID: 400, Type: domain.ActionTypeSessionSpawn, State: "done", Parameters: []byte(`{"level":"basic"}`), IsFinished: true, RequestedAt: now},
		},
	}
	snap, err := NewService(nil, Stores{UIList: repo, Takeovers: repo}, nil, nil, "test").GetUISessionsSnapshot(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if snap.RequestedLevels[1] != "expert" {
		t.Fatalf("level must come from spawn_action_id whatever its type: %+v", snap.RequestedLevels)
	}
	if _, ok := snap.RequestedLevels[2]; ok {
		t.Fatalf("legacy target_session_id must not give a level: %+v", snap.RequestedLevels)
	}
	if snap.SpawnedByAgora[1] || !snap.SpawnedByAgora[2] {
		t.Fatalf("unexpected SpawnedByAgora: %+v", snap.SpawnedByAgora)
	}
}
