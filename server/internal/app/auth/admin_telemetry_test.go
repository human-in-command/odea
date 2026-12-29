package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

type adminTelemetryFakeRepo struct {
	authports.AdminTelemetry
	authports.AgentFeedback
	authports.AdminConsole
	createdFeedback authports.AgentFeedbackRow
	createErr       error
	listFeedback    []authports.AgentFeedbackRow
	listErr         error
	lastListLimit   int
	lastListStatus  string
	updatedFeedback authports.AgentFeedbackRow
	updateErr       error
	handoffs        authports.AdminHandoffsTelemetryRow
	handoffsErr     error
	arbitration     authports.AdminArbitrationTelemetryRow
	arbitrationErr  error
	feedbackTel     authports.AdminFeedbackTelemetryRow
	feedbackTelErr  error
	dbOK            bool
	incidents24h    int64
	consoleStats    authports.AdminConsoleSystemStatsRow
	consoleUsers    []authports.AdminConsoleUserRow
	consoleUsersErr error
	consoleOrgs     []authports.AdminConsoleOrgRow
	consoleOrgsErr  error
	consoleMachines []authports.AdminConsoleMachineRow
	consoleMachErr  error
	encryptionUsage []domain.ContentKeyUsageCount
	encryptionErr   error
}

func (f *adminTelemetryFakeRepo) CreateAgentFeedback(_ context.Context, p authports.CreateAgentFeedbackParams) (authports.AgentFeedbackRow, error) {
	if f.createErr != nil {
		return authports.AgentFeedbackRow{}, f.createErr
	}
	out := f.createdFeedback
	out.Category = p.Category
	out.Title = p.Title
	out.Detail = p.Detail
	out.Command = p.Command
	out.ActorHandle = p.ActorHandle
	return out, nil
}

func (f *adminTelemetryFakeRepo) ListAgentFeedback(_ context.Context, statusFilter string, limit int) ([]authports.AgentFeedbackRow, error) {
	f.lastListStatus = statusFilter
	f.lastListLimit = limit
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listFeedback, nil
}

func (f *adminTelemetryFakeRepo) UpdateAgentFeedback(context.Context, int64, *string, *string) (authports.AgentFeedbackRow, error) {
	if f.updateErr != nil {
		return authports.AgentFeedbackRow{}, f.updateErr
	}
	return f.updatedFeedback, nil
}

func (f *adminTelemetryFakeRepo) GetHandoffsTelemetry(context.Context, int) (authports.AdminHandoffsTelemetryRow, error) {
	return f.handoffs, f.handoffsErr
}
func (f *adminTelemetryFakeRepo) GetArbitrationTelemetry(context.Context, int) (authports.AdminArbitrationTelemetryRow, error) {
	return f.arbitration, f.arbitrationErr
}
func (f *adminTelemetryFakeRepo) GetFeedbackTelemetry(context.Context, int) (authports.AdminFeedbackTelemetryRow, error) {
	return f.feedbackTel, f.feedbackTelErr
}
func (f *adminTelemetryFakeRepo) GetTechnicalDBTelemetry(context.Context) (bool, int64) {
	return f.dbOK, f.incidents24h
}
func (f *adminTelemetryFakeRepo) GetAdminConsoleSystemStats(context.Context, time.Time) authports.AdminConsoleSystemStatsRow {
	return f.consoleStats
}
func (f *adminTelemetryFakeRepo) ListAdminConsoleUsers(context.Context) ([]authports.AdminConsoleUserRow, error) {
	return f.consoleUsers, f.consoleUsersErr
}
func (f *adminTelemetryFakeRepo) ListAdminConsoleOrganizations(context.Context) ([]authports.AdminConsoleOrgRow, error) {
	return f.consoleOrgs, f.consoleOrgsErr
}
func (f *adminTelemetryFakeRepo) ListAdminConsoleMachines(context.Context, time.Time) ([]authports.AdminConsoleMachineRow, error) {
	return f.consoleMachines, f.consoleMachErr
}
func (f *adminTelemetryFakeRepo) GetContentEncryptionUsage(context.Context) ([]domain.ContentKeyUsageCount, error) {
	return f.encryptionUsage, f.encryptionErr
}

func assertAdminTelemetryRefusal(t *testing.T, err error, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected refusal %d/%s, got nil", wantStatus, wantCode)
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal, got %T (%v)", err, err)
	}
	if ref.HTTPStatus() != wantStatus || ref.Code != wantCode {
		t.Fatalf("refusal = %d/%s, want %d/%s", ref.HTTPStatus(), ref.Code, wantStatus, wantCode)
	}
}

type adminTelemetryStores interface {
	authports.AdminTelemetry
	authports.AgentFeedback
	authports.AdminConsole
}

func newAdminTelemetryTestService(repo adminTelemetryStores) *Service {
	return NewService(nil, Stores{AdminTelemetry: repo, Feedback: repo, Console: repo}, ports.NewFakeClock(time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)))
}

func TestAdminTelemetry_FeedbackValidationAndLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &adminTelemetryFakeRepo{
		createdFeedback: authports.AgentFeedbackRow{ID: 7, Status: "open"},
		listFeedback:    []authports.AgentFeedbackRow{{ID: 7, Status: "open"}},
		updatedFeedback: authports.AgentFeedbackRow{ID: 7, Status: "triaged", TriageNote: "Planned"},
	}
	svc := newAdminTelemetryTestService(repo)

	badTID := int64(0)
	for _, tc := range []struct {
		name string
		in   CreateAgentFeedbackInput
	}{
		{"bad category", CreateAgentFeedbackInput{Category: "unknown", Title: "Title"}},
		{"empty title", CreateAgentFeedbackInput{Category: "bug", Title: "   "}},
		{"long title", CreateAgentFeedbackInput{Category: "bug", Title: strings.Repeat("a", 201)}},
		{"long detail", CreateAgentFeedbackInput{Category: "bug", Title: "ok", Detail: strings.Repeat("d", 4001)}},
		{"long command", CreateAgentFeedbackInput{Category: "bug", Title: "ok", Command: strings.Repeat("c", 121)}},
		{"non-positive thread_id", CreateAgentFeedbackInput{Category: "bug", Title: "ok", ThreadID: &badTID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateAgentFeedback(ctx, tc.in)
			assertAdminTelemetryRefusal(t, err, 422, apiv3.CodeInvalidField)
		})
	}

	created, err := svc.CreateAgentFeedback(ctx, CreateAgentFeedbackInput{
		ActorHandle: "worker@host",
		Category:    "  FRICTION ",
		Title:       "  Clarify help text  ",
		Detail:      "Details",
		Command:     "odea spawn",
	})
	if err != nil || created.ID != 7 || created.Category != "friction" || created.Title != "Clarify help text" {
		t.Fatalf("unexpected created feedback: row=%+v err=%v", created, err)
	}

	_, err = svc.ListAgentFeedback(ctx, "bogus", "")
	assertAdminTelemetryRefusal(t, err, 422, apiv3.CodeInvalidField)
	_, err = svc.ListAgentFeedback(ctx, "open", "0")
	assertAdminTelemetryRefusal(t, err, 422, apiv3.CodeInvalidField)
	listed, err := svc.ListAgentFeedback(ctx, " OPEN ", "999")
	if err != nil || len(listed) != 1 || repo.lastListStatus != "open" || repo.lastListLimit != 200 {
		t.Fatalf("unexpected list result: len=%d status=%q limit=%d err=%v", len(listed), repo.lastListStatus, repo.lastListLimit, err)
	}

	badStatus := "bogus"
	longNote := strings.Repeat("n", 1001)
	_, err = svc.UpdateAgentFeedback(ctx, UpdateAgentFeedbackInput{ID: 7})
	assertAdminTelemetryRefusal(t, err, 422, apiv3.CodeInvalidField)
	_, err = svc.UpdateAgentFeedback(ctx, UpdateAgentFeedbackInput{ID: 7, Status: &badStatus})
	assertAdminTelemetryRefusal(t, err, 422, apiv3.CodeInvalidField)
	_, err = svc.UpdateAgentFeedback(ctx, UpdateAgentFeedbackInput{ID: 7, TriageNote: &longNote})
	assertAdminTelemetryRefusal(t, err, 422, apiv3.CodeInvalidField)

	repo.updateErr = domain.ErrNotFound
	goodStatus := "triaged"
	_, err = svc.UpdateAgentFeedback(ctx, UpdateAgentFeedbackInput{ID: 999, Status: &goodStatus})
	assertAdminTelemetryRefusal(t, err, 404, apiv3.CodeNotFound)

	repo.updateErr = nil
	updated, err := svc.UpdateAgentFeedback(ctx, UpdateAgentFeedbackInput{ID: 7, Status: &goodStatus})
	if err != nil || updated.Status != "triaged" {
		t.Fatalf("unexpected updated feedback: row=%+v err=%v", updated, err)
	}
}

func TestAdminTelemetry_GracefulDefaultsAndHappyPaths(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	nilSvc := newAdminTelemetryTestService(nil)
	if h := nilSvc.GetHandoffsTelemetry(ctx, 20); h.Recent == nil || h.Total != 0 {
		t.Fatalf("unexpected nil-repo handoffs: %+v", h)
	}
	if a := nilSvc.GetArbitrationTelemetry(ctx, 30); a.ByKind == nil || a.ByTool == nil || a.Recent == nil {
		t.Fatalf("unexpected nil-repo arbitration: %+v", a)
	}
	if fb := nilSvc.GetFeedbackTelemetry(ctx, 20); fb.Recent == nil || fb.TotalCount != 0 {
		t.Fatalf("unexpected nil-repo feedback: %+v", fb)
	}
	if dbOK, inc := nilSvc.GetTechnicalDBTelemetry(ctx); dbOK || inc != 0 {
		t.Fatalf("unexpected nil-repo technical: dbOK=%v inc=%d", dbOK, inc)
	}
	if ov, err := nilSvc.GetAdminConsoleOverview(ctx, now, now.Add(-90*time.Second)); err != nil || ov.Users == nil || ov.Organizations == nil || ov.Machines == nil {
		t.Fatalf("unexpected nil-repo overview: %+v", ov)
	}

	repo := &adminTelemetryFakeRepo{
		handoffs: authports.AdminHandoffsTelemetryRow{Total: 3, Done: 1, AvgCompletionS: 12.3456},
		arbitration: authports.AdminArbitrationTelemetryRow{
			Total:  2,
			ByKind: []authports.AdminArbitrationCountRow{{Key: "spawn", Count: 2}},
		},
		feedbackTel:     authports.AdminFeedbackTelemetryRow{OpenCount: 1, TotalCount: 2},
		dbOK:            true,
		incidents24h:    4,
		consoleStats:    authports.AdminConsoleSystemStatsRow{DBOK: true, ActiveSessions: 5},
		consoleUsersErr: errors.New("boom"),
		consoleOrgs:     []authports.AdminConsoleOrgRow{{ID: 1, Name: "Acme"}},
	}
	svc := newAdminTelemetryTestService(repo)
	nilConsoleSvc := NewService(nil, Stores{AdminTelemetry: repo}, ports.NewFakeClock(now))
	if ov, err := nilConsoleSvc.GetAdminConsoleOverview(ctx, now, now.Add(-90*time.Second)); err != nil || ov.Users == nil || ov.Organizations == nil || ov.Machines == nil {
		t.Fatalf("unexpected nil-console overview: %+v", ov)
	}
	if h := svc.GetHandoffsTelemetry(ctx, 20); h.AvgCompletionS != 12.35 || h.Recent == nil {
		t.Fatalf("unexpected handoffs: %+v", h)
	}
	if a := svc.GetArbitrationTelemetry(ctx, 30); a.Total != 2 || a.ByTool == nil || a.Recent == nil {
		t.Fatalf("unexpected arbitration: %+v", a)
	}
	if fb := svc.GetFeedbackTelemetry(ctx, 20); fb.OpenCount != 1 || fb.Recent == nil {
		t.Fatalf("unexpected feedback telemetry: %+v", fb)
	}
	if dbOK, inc := svc.GetTechnicalDBTelemetry(ctx); !dbOK || inc != 4 {
		t.Fatalf("unexpected technical telemetry: dbOK=%v inc=%d", dbOK, inc)
	}
	if _, err := svc.GetAdminConsoleOverview(ctx, now, now.Add(-90*time.Second)); !errors.Is(err, repo.consoleUsersErr) {
		t.Fatalf("expected the failed user list to fail the overview, got %v", err)
	}
	repo.consoleUsersErr = nil
	overview, err := svc.GetAdminConsoleOverview(ctx, now, now.Add(-90*time.Second))
	if err != nil || !overview.System.DBOK || overview.System.ActiveSessions != 5 || len(overview.Users) != 0 || len(overview.Organizations) != 1 || overview.Machines == nil {
		t.Fatalf("unexpected console overview: %+v", overview)
	}
	if overview.Encryption != nil {
		t.Fatalf("expected nil encryption status before config, got %+v", overview.Encryption)
	}

	keyV1 := "v1"
	keyV2 := "v2"
	repo.encryptionUsage = []domain.ContentKeyUsageCount{
		{Table: "messages", KeyID: nil, Count: 3},
		{Table: "messages", KeyID: &keyV2, Count: 10},
		{Table: "attachments", KeyID: &keyV1, Count: 2},
	}
	svc.SetContentEncryptionConfig(
		domain.ContentEncryptionOn,
		domain.ContentReencryptTargetEncrypt,
		domain.ContentKeyLasting,
		"v2",
		[]string{"v1"},
	)
	overview, err = svc.GetAdminConsoleOverview(ctx, now, now.Add(-90*time.Second))
	if err != nil || overview.Encryption == nil {
		t.Fatalf("expected encryption status, got ov=%+v err=%v", overview, err)
	}
	if overview.Encryption.State != domain.ContentEncryptionStateEncrypting ||
		overview.Encryption.PlainRows != 3 ||
		overview.Encryption.ActiveKeyRows != 10 ||
		overview.Encryption.OldKeyAttachments != 2 ||
		overview.Encryption.CanRemoveFormerKeys {
		t.Fatalf("unexpected encryption status: %+v", overview.Encryption)
	}

	repo.encryptionErr = errors.New("usage failed")
	if _, err := svc.GetAdminConsoleOverview(ctx, now, now.Add(-90*time.Second)); !errors.Is(err, repo.encryptionErr) {
		t.Fatalf("expected encryption usage error to fail overview, got %v", err)
	}
}
