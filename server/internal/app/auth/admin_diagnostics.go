package auth

import (
	"context"
	"time"

	authports "odea/server/internal/ports/auth"
)

// The caller checks the administrator privilege.
func (s *Service) ListAuthRefusals(ctx context.Context, limit, offset int) ([]authports.AuthRefusalRow, int64, error) {
	return s.stores.AdminRefusals.ListAuthRefusals(ctx, limit, offset)
}

// The caller checks the administrator privilege.
func (s *Service) ListWriteRefusals(ctx context.Context, f authports.WriteRefusalFilter, limit, offset int) ([]authports.WriteRefusalRow, int64, error) {
	return s.stores.AdminRefusals.ListWriteRefusals(ctx, f, limit, offset)
}

func (s *Service) ProbeWrite(ctx context.Context, now time.Time) error {
	return s.stores.AdminRefusals.ProbeWrite(ctx, now)
}
