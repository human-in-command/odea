package session

import (
	"context"

	sessionports "odea/server/internal/ports/session"
)

func (s *Service) ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) []sessionports.ConnectorSessionMeta {
	meta, err := s.stores.AdminMeta.ListConnectorSessionMeta(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	return meta
}

func (s *Service) ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) []sessionports.MachineDeclaredModelsRow {
	rows, err := s.stores.AdminMeta.ListInstallationsDeclaredModels(ctx, machineIDs)
	if err != nil {
		return nil
	}
	return rows
}
