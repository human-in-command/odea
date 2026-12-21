package auth

import (
	"context"
	"time"

	authports "odea/server/internal/ports/auth"
)

// ListAuthRefusals returns a page of authentication refusals and their total. The caller checks the administrator privilege.
func (s *Service) ListAuthRefusals(ctx context.Context, limit, offset int) ([]authports.AuthRefusalRow, int64, error) {
	return s.stores.AdminRefusals.ListAuthRefusals(ctx, limit, offset)
}

// ListWriteRefusals returns a page of refused writes and the total matching the filter. The caller checks the administrator privilege.
func (s *Service) ListWriteRefusals(ctx context.Context, f authports.WriteRefusalFilter, limit, offset int) ([]authports.WriteRefusalRow, int64, error) {
	return s.stores.AdminRefusals.ListWriteRefusals(ctx, f, limit, offset)
}

// ProbeWrite proves the database accepts writes (the health write self-test).
func (s *Service) ProbeWrite(ctx context.Context, now time.Time) error {
	return s.stores.AdminRefusals.ProbeWrite(ctx, now)
}
