package app

import (
	"context"

	"odea/server/internal/ports"
)

// ListConnectorSessionMeta returns, best effort, the deliverer and last measure of sessions.
func (s *SessionService) ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) []ports.ConnectorSessionMeta {
	meta, err := s.sessions.ListConnectorSessionMeta(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	return meta
}

// ListInstallationsDeclaredModels returns, best effort, the models the installations of machines declare.
func (s *SessionService) ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) []ports.MachineDeclaredModelsRow {
	rows, err := s.sessions.ListInstallationsDeclaredModels(ctx, machineIDs)
	if err != nil {
		return nil
	}
	return rows
}
