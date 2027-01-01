package ui

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIOperationsRepo struct {
	ownedMachines map[int64]int64
	streams       map[string]uiports.ReconnectStreamView
	streamOwners  map[string]int64
	sessions      map[int64]uiports.CompactSessionRow
	openCompacts  map[int64]*uiports.CompactActionRow
	nextActionID  int64
	lastCreated   uiports.CreateReconnectStreamParams
	lastCompact   uiports.CreateCompactActionParams
}

var (
	_ uiports.UIThreadPermissionsRepository = (*stubUIOperationsRepo)(nil)
	_ uiports.UIReconnectStreamsRepository  = (*stubUIOperationsRepo)(nil)
	_ uiports.UISessionCompactRepository    = (*stubUIOperationsRepo)(nil)
)

func (s *stubUIOperationsRepo) ListOpenThreadPermissions(context.Context, int64, int64, time.Time) ([]uiports.ThreadPermissionRow, error) {
	return nil, nil
}

func (s *stubUIOperationsRepo) ListOpenThreadSessionIDs(context.Context, int64) (map[int64]struct{}, error) {
	return map[int64]struct{}{}, nil
}

func (s *stubUIOperationsRepo) OwnedActiveMachineExists(_ context.Context, machineID, ownerUserID int64) (bool, error) {
	owner, ok := s.ownedMachines[machineID]
	return ok && owner == ownerUserID, nil
}

func (s *stubUIOperationsRepo) CreateReconnectStream(_ context.Context, params uiports.CreateReconnectStreamParams) error {
	s.lastCreated = params
	if s.streams == nil {
		s.streams = map[string]uiports.ReconnectStreamView{}
	}
	if s.streamOwners == nil {
		s.streamOwners = map[string]int64{}
	}
	s.streams[params.ID] = uiports.ReconnectStreamView{
		ID:        params.ID,
		Tool:      params.Tool,
		Step:      "request",
		ExpiresAt: params.ExpiresAt,
	}
	s.streamOwners[params.ID] = params.OwnerUserID
	return nil
}

func (s *stubUIOperationsRepo) GetReconnectStream(_ context.Context, streamID string, ownerUserID int64) (uiports.ReconnectStreamView, error) {
	view, ok := s.streams[streamID]
	if !ok || s.streamOwners[streamID] != ownerUserID {
		return uiports.ReconnectStreamView{}, domain.ErrNotFound
	}
	return view, nil
}

func (s *stubUIOperationsRepo) GetSessionForCompact(_ context.Context, sessionID int64) (uiports.CompactSessionRow, error) {
	row, ok := s.sessions[sessionID]
	if !ok {
		return uiports.CompactSessionRow{}, domain.ErrNotFound
	}
	return row, nil
}

func (s *stubUIOperationsRepo) FindOpenCompactAction(_ context.Context, sessionID int64) (*uiports.CompactActionRow, error) {
	return s.openCompacts[sessionID], nil
}

func (s *stubUIOperationsRepo) CreateCompactAction(_ context.Context, params uiports.CreateCompactActionParams) (int64, error) {
	s.lastCompact = params
	s.nextActionID++
	return s.nextActionID, nil
}

func TestStartAndGetReconnect(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	repo := &stubUIOperationsRepo{
		ownedMachines: map[int64]int64{10: 1, 20: 2},
	}
	svc := NewService(Stores{ReconnectStreams: repo, SessionCompact: repo}, ports.NewFakeClock(now), "test")
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}

	_, err := svc.StartReconnect(context.Background(), alice, int64Ptr(20), 5, "cursor")
	assertRefusalStatus(t, err, http.StatusNotFound)

	res, err := svc.StartReconnect(context.Background(), alice, int64Ptr(10), 7, " cursor ")
	if err != nil {
		t.Fatalf("StartReconnect unexpected error: %v", err)
	}
	if !strings.HasPrefix(res.ID, "rc-") || res.Tool != "cursor" || res.Step != "request" {
		t.Fatalf("unexpected StartReconnectResult: %+v", res)
	}
	if !res.ExpiresAt.Equal(now.Add(15 * time.Minute)) {
		t.Fatalf("expiresAt = %v, want %v", res.ExpiresAt, now.Add(15*time.Minute))
	}

	view, err := svc.GetReconnect(context.Background(), alice, res.ID)
	if err != nil {
		t.Fatalf("GetReconnect unexpected error: %v", err)
	}
	if view.ID != res.ID || view.Tool != "cursor" {
		t.Fatalf("unexpected ReconnectStreamView: %+v", view)
	}

	bob := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob"}
	_, err = svc.GetReconnect(context.Background(), bob, res.ID)
	assertRefusalStatus(t, err, http.StatusNotFound)

	_, err = svc.StartReconnect(context.Background(), alice, nil, 42, "  ")
	assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	_, err = svc.StartReconnect(context.Background(), alice, int64Ptr(10), 0, "unknown-tool")
	assertRefusalStatus(t, err, http.StatusConflict)

	noMachine, err := svc.StartReconnect(context.Background(), alice, nil, 9, "claude")
	if err != nil {
		t.Fatalf("StartReconnect without machine unexpected error: %v", err)
	}
	if repo.lastCreated.MachineID != nil || repo.lastCreated.CardID != 9 || noMachine.Tool != "claude" {
		t.Fatalf("unexpected machine-less reconnect params=%+v result=%+v", repo.lastCreated, noMachine)
	}
}

func TestRequestSessionCompact(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	ended := now.Add(-time.Minute)
	role := "Dev Back"
	repo := &stubUIOperationsRepo{
		sessions: map[int64]uiports.CompactSessionRow{
			1: {Code: "abc12", Role: &role, AgentName: "worker", OwnerUserID: 1, ContextUsed: intPtr(150), ContextMax: intPtr(200)},
			2: {Code: "def34", AgentName: "worker", OwnerUserID: 1, EndedAt: &ended},
			3: {Code: "ghi56", AgentName: "worker", OwnerUserID: 1},
		},
		openCompacts: map[int64]*uiports.CompactActionRow{
			3: {
				ID:          42,
				Type:        domain.ActionTypeSessionCompact,
				State:       "requested",
				RequestedAt: now.Add(-2 * time.Minute),
				Parameters:  []byte(`{"lane":"human","reason":"existing","human_line":"line","percentage":80}`),
			},
		},
		nextActionID: 100,
	}
	svc := NewService(Stores{ReconnectStreams: repo, SessionCompact: repo}, ports.NewFakeClock(now), "test")
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	bob := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob"}

	// Missing or cross-user session (including platform admin) -> 404.
	_, err := svc.RequestSessionCompact(context.Background(), alice, 999, nil, "")
	assertRefusalStatus(t, err, http.StatusNotFound)
	_, err = svc.RequestSessionCompact(context.Background(), bob, 1, nil, "")
	assertRefusalStatus(t, err, http.StatusNotFound)
	bobAdmin := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob-admin", PlatformAdmin: true}
	_, err = svc.RequestSessionCompact(context.Background(), bobAdmin, 1, nil, "")
	assertRefusalStatus(t, err, http.StatusNotFound)

	_, err = svc.RequestSessionCompact(context.Background(), alice, 2, nil, "")
	assertRefusalStatus(t, err, http.StatusConflict)

	existing, err := svc.RequestSessionCompact(context.Background(), alice, 3, nil, "")
	if err != nil {
		t.Fatalf("idempotent compact error: %v", err)
	}
	if existing.Created || existing.ID != 42 || existing.Reason == nil || *existing.Reason != "existing" {
		t.Fatalf("unexpected existing compact result: %+v", existing)
	}

	created, err := svc.RequestSessionCompact(context.Background(), alice, 1, int64Ptr(50), "")
	if err != nil {
		t.Fatalf("new compact error: %v", err)
	}
	if !created.Created || created.ID != 101 || created.Percentage == nil || *created.Percentage != 75 {
		t.Fatalf("unexpected created compact result: %+v", created)
	}
	if created.HumanLine == nil || !strings.Contains(*created.HumanLine, "75%") {
		t.Fatalf("expected 75%% in human_line, got %v", created.HumanLine)
	}
	if repo.lastCompact.RequesterHandle != "alice@odea" {
		t.Fatalf("requester handle = %q, want alice@odea", repo.lastCompact.RequesterHandle)
	}
}
