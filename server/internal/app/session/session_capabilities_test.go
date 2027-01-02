package session

import (
	"context"
	"errors"
	sessionports "odea/server/internal/ports/session"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type sessionCapsStubRepo struct {
	row        sessionports.SessionCapabilitiesRow
	rowErr     error
	account    sessionports.SessionToolAccountSummary
	hasAccount bool
	accountErr error
	modelsRaw  []sessionports.InstallationDeclaredModelsRow
	modelsErr  error
	quotas     []sessionports.SessionQuotaRow
	quotasErr  error
	launched   []sessionports.SessionLaunchedActionRow
	launchErr  error
	seat       *sessionports.SessionSeatRow
	seatErr    error
}

func (r *sessionCapsStubRepo) GetSessionCapabilitiesRow(_ context.Context, _ int64) (sessionports.SessionCapabilitiesRow, error) {
	if r.rowErr != nil {
		return sessionports.SessionCapabilitiesRow{}, r.rowErr
	}
	return r.row, nil
}

func (r *sessionCapsStubRepo) ResolveSessionToolAccount(_ context.Context, _ *int64, _ int64, _ string) (sessionports.SessionToolAccountSummary, bool, error) {
	if r.accountErr != nil {
		return sessionports.SessionToolAccountSummary{}, false, r.accountErr
	}
	return r.account, r.hasAccount, nil
}

func (r *sessionCapsStubRepo) ListInstallationDeclaredModelsRaw(_ context.Context, _ int64) ([]sessionports.InstallationDeclaredModelsRow, error) {
	if r.modelsErr != nil {
		return nil, r.modelsErr
	}
	return r.modelsRaw, nil
}

func (r *sessionCapsStubRepo) ListToolAccountQuotas(_ context.Context, _ int64) ([]sessionports.SessionQuotaRow, error) {
	if r.quotasErr != nil {
		return nil, r.quotasErr
	}
	return r.quotas, nil
}

func (r *sessionCapsStubRepo) ListSessionLaunchedActions(_ context.Context, _ int64) ([]sessionports.SessionLaunchedActionRow, error) {
	if r.launchErr != nil {
		return nil, r.launchErr
	}
	return r.launched, nil
}

func (r *sessionCapsStubRepo) GetSessionSeat(_ context.Context, _ int64, _ domain.Actor) (*sessionports.SessionSeatRow, error) {
	if r.seatErr != nil {
		return nil, r.seatErr
	}
	return r.seat, nil
}

func TestGetSessionCapabilitiesSnapshotUnauthenticated(t *testing.T) {
	t.Parallel()
	svc := NewService(nil, Stores{Capabilities: &sessionCapsStubRepo{}}, nil, nil, "test")

	_, err := svc.GetSessionCapabilitiesSnapshot(context.Background(), domain.Actor{}, 42)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 401 || ref.Code != apiv3.CodeMissingToken {
		t.Fatalf("want 401 %s, got %v", apiv3.CodeMissingToken, err)
	}
}

func TestGetSessionCapabilitiesSnapshotUnknownSession(t *testing.T) {
	t.Parallel()
	svc := NewService(nil, Stores{Capabilities: &sessionCapsStubRepo{rowErr: domain.ErrNotFound}}, nil, nil, "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 10}

	_, err := svc.GetSessionCapabilitiesSnapshot(context.Background(), actor, 999)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 404 || ref.Code != apiv3.CodeUnknownSession {
		t.Fatalf("want 404 %s, got %v", apiv3.CodeUnknownSession, err)
	}
}

func TestGetSessionCapabilitiesSnapshotSealsCrossUserEvenForPlatformAdmin(t *testing.T) {
	t.Parallel()
	repo := &sessionCapsStubRepo{
		row: sessionports.SessionCapabilitiesRow{
			SessionID:   77,
			Code:        "abcde",
			AgentName:   "alice",
			AgentType:   "claude-code",
			MachineID:   5,
			MachineName: "workstation",
			OwnerUserID: 10,
		},
	}
	svc := NewService(nil, Stores{Capabilities: repo}, nil, nil, "test")
	otherAdmin := domain.Actor{
		Kind:          domain.ActorOperator,
		UserID:        20,
		PlatformAdmin: true,
	}

	_, err := svc.GetSessionCapabilitiesSnapshot(context.Background(), otherAdmin, 77)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 404 || ref.Code != apiv3.CodeUnknownSession {
		t.Fatalf("cross-user platform_admin must be sealed with 404 %s, got %v", apiv3.CodeUnknownSession, err)
	}
}

func TestGetSessionCapabilitiesSnapshotHappyPath(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	accID := int64(33)
	targetSID := int64(88)
	targetCode := "xy12z"
	repo := &sessionCapsStubRepo{
		row: sessionports.SessionCapabilitiesRow{
			SessionID:     42,
			Code:          "ab12c",
			AgentName:     "bob",
			AgentType:     "claude-code",
			MachineID:     7,
			MachineName:   "alpha",
			OwnerUserID:   10,
			WakeMode:      "push",
			ToolAccountID: &accID,
		},
		account: sessionports.SessionToolAccountSummary{
			ID:       accID,
			Provider: "anthropic",
			Label:    "bob-work",
		},
		hasAccount: true,
		modelsRaw: []sessionports.InstallationDeclaredModelsRow{
			{Tool: "claude-code", ModelsRaw: []byte(`[{"id":"claude-sonnet-4-6","window":1000000}]`)},
		},
		quotas: []sessionports.SessionQuotaRow{
			{Scope: "account", WindowName: "5h", MeasuredAt: now},
		},
		launched: []sessionports.SessionLaunchedActionRow{
			{ActionID: 501, TargetSessionID: &targetSID, TargetCode: &targetCode, RequestedAt: now},
		},
	}
	svc := NewService(nil, Stores{Capabilities: repo}, nil, nil, "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 10}

	snap, err := svc.GetSessionCapabilitiesSnapshot(context.Background(), actor, 42)
	if err != nil {
		t.Fatalf("GetSessionCapabilitiesSnapshot: %v", err)
	}
	if snap.Row.SessionID != 42 || !snap.HasAccount || snap.Account.ID != accID {
		t.Fatalf("unexpected snapshot identity/account: %+v", snap)
	}
	if len(snap.DeclaredModelsRaw) != 1 || len(snap.Quotas) != 1 || len(snap.Launched) != 1 {
		t.Fatalf("unexpected snapshot slices: models=%d quotas=%d launched=%d",
			len(snap.DeclaredModelsRaw), len(snap.Quotas), len(snap.Launched))
	}
}

func TestGetSessionCapabilitiesSnapshotSeatAudience(t *testing.T) {
	t.Parallel()
	baseRow := sessionports.SessionCapabilitiesRow{
		SessionID:   42,
		Code:        "abcde",
		AgentName:   "dev",
		AgentType:   "claude-code",
		MachineID:   5,
		MachineName: "workstation",
		OwnerUserID: 10,
	}
	makeSeat := func(holdsSeat bool) *sessionports.SessionSeatRow {
		return &sessionports.SessionSeatRow{
			CrewID:        8,
			CrewName:      "Support",
			StructureID:   3,
			StructureName: "Desk",
			Key:           "dev",
			Name:          "Developer",
			Audience:      domain.CrewAudience{OwnerUserID: 10, HoldsSeat: holdsSeat},
		}
	}

	for _, tc := range []struct {
		name     string
		actor    domain.Actor
		seat     *sessionports.SessionSeatRow
		wantSeat bool
	}{
		{"owner operator sees seat", domain.Actor{Kind: domain.ActorOperator, UserID: 10}, makeSeat(false), true},
		{"target session itself sees seat", domain.Actor{Kind: domain.ActorSession, UserID: 10, SessionID: 42}, makeSeat(true), true},
		{"crew colleague sees seat", domain.Actor{Kind: domain.ActorSession, UserID: 10, SessionID: 99}, makeSeat(true), true},
		{"outside session of same owner does not see seat", domain.Actor{Kind: domain.ActorSession, UserID: 10, SessionID: 100}, makeSeat(false), false},
		{"non-structure session has nil seat", domain.Actor{Kind: domain.ActorSession, UserID: 10, SessionID: 42}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(nil, Stores{Capabilities: &sessionCapsStubRepo{row: baseRow, seat: tc.seat}}, nil, nil, "test")
			snap, err := svc.GetSessionCapabilitiesSnapshot(context.Background(), tc.actor, 42)
			if err != nil {
				t.Fatalf("GetSessionCapabilitiesSnapshot: %v", err)
			}
			if (snap.Seat != nil) != tc.wantSeat {
				t.Fatalf("wantSeat=%v, got seat=%+v", tc.wantSeat, snap.Seat)
			}
		})
	}
}
