package auth

import (
	"context"
	"fmt"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ChangeCodeInput holds what the owner of an account sends to change their
// personal code. CookieToken is the browser session that stays open.
type ChangeCodeInput struct {
	UserID      int64
	UserLogin   string
	CookieToken string
	CurrentCode string
	NewCode     string
	RemoteIP    string
	UserAgent   string
}

// ChangePersonalCode replaces the personal code of an account after verifying
// the current one, then closes its other browser sessions. Passkeys are kept.
func (s *Service) ChangePersonalCode(ctx context.Context, in ChangeCodeInput) error {
	if err := s.VerifyUserCode(ctx, in.UserID, in.UserLogin, in.CurrentCode, in.RemoteIP, in.UserAgent); err != nil {
		return err
	}
	next := shared.NormalizePersonalCode(in.NewCode)
	if refusal := domain.ValidatePersonalCode(next); refusal != nil {
		return refusal
	}
	if next == shared.NormalizePersonalCode(in.CurrentCode) {
		return domain.InvalidInput(
			apiv3.CodeCodeUnchanged,
			"The new personal code is the same as the current one.",
			"Choose a different personal code.",
			apiv3.FieldProblem{Name: "new_code", Problem: "same as the current code"},
		)
	}
	factor, err := shared.HashPersonalCode(next)
	if err != nil {
		return fmt.Errorf("hash personal code: %w", err)
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.Sessions.UpsertCodeAuthFactor(txCtx, in.UserID, factor); err != nil {
			return err
		}
		return s.stores.CodeChange.KeepOnlyUISession(txCtx, in.UserID, shared.SHA256Hex(in.CookieToken))
	})
}
