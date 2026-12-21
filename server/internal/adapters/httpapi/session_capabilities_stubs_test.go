package httpapi

import (
	"context"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionCapabilitiesRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) GetSessionCapabilitiesRow(context.Context, int64) (sessionports.SessionCapabilitiesRow, error) {
	return sessionports.SessionCapabilitiesRow{}, nil
}

func (r *f1StubSessionRepo) ResolveSessionToolAccount(context.Context, *int64, int64, string) (sessionports.SessionToolAccountSummary, bool, error) {
	return sessionports.SessionToolAccountSummary{}, false, nil
}

func (r *f1StubSessionRepo) ListInstallationDeclaredModelsRaw(context.Context, int64) ([]sessionports.InstallationDeclaredModelsRow, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListToolAccountQuotas(context.Context, int64) ([]sessionports.SessionQuotaRow, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListSessionLaunchedActions(context.Context, int64) ([]sessionports.SessionLaunchedActionRow, error) {
	return nil, nil
}
