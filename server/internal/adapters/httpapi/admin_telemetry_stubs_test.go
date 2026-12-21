package httpapi

import (
	"context"
	"time"

	authports "odea/server/internal/ports/auth"
)

var _ authports.AdminTelemetry = (*fakeAuthRepo)(nil)

func (f *fakeAuthRepo) CreateAgentFeedback(context.Context, authports.CreateAgentFeedbackParams) (authports.AgentFeedbackRow, error) {
	return authports.AgentFeedbackRow{}, nil
}

func (f *fakeAuthRepo) ListAgentFeedback(context.Context, string, int) ([]authports.AgentFeedbackRow, error) {
	return nil, nil
}

func (f *fakeAuthRepo) UpdateAgentFeedback(context.Context, int64, *string, *string) (authports.AgentFeedbackRow, error) {
	return authports.AgentFeedbackRow{}, nil
}

func (f *fakeAuthRepo) GetHandoffsTelemetry(context.Context, int) (authports.AdminHandoffsTelemetryRow, error) {
	return authports.AdminHandoffsTelemetryRow{}, nil
}

func (f *fakeAuthRepo) GetArbitrationTelemetry(context.Context, int) (authports.AdminArbitrationTelemetryRow, error) {
	return authports.AdminArbitrationTelemetryRow{}, nil
}

func (f *fakeAuthRepo) GetFeedbackTelemetry(context.Context, int) (authports.AdminFeedbackTelemetryRow, error) {
	return authports.AdminFeedbackTelemetryRow{}, nil
}

func (f *fakeAuthRepo) GetTechnicalDBTelemetry(context.Context) (bool, int64) {
	return false, 0
}

func (f *fakeAuthRepo) GetAdminConsoleSystemStats(context.Context, time.Time) authports.AdminConsoleSystemStatsRow {
	return authports.AdminConsoleSystemStatsRow{}
}

func (f *fakeAuthRepo) ListAdminConsoleUsers(context.Context) ([]authports.AdminConsoleUserRow, error) {
	return nil, nil
}

func (f *fakeAuthRepo) ListAdminConsoleOrganizations(context.Context) ([]authports.AdminConsoleOrgRow, error) {
	return nil, nil
}

func (f *fakeAuthRepo) ListAdminConsoleMachines(context.Context, time.Time) ([]authports.AdminConsoleMachineRow, error) {
	return nil, nil
}
