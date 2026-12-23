package auth

import (
	"bytes"
	"context"
	"errors"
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
// The security alert is written with the new code: no change without it.
func (s *Service) ChangePersonalCode(ctx context.Context, in ChangeCodeInput) error {
	verified, err := s.verifyUserCode(ctx, in.UserID, in.UserLogin, in.CurrentCode, in.RemoteIP, in.UserAgent)
	if err != nil {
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
		stored, err := s.codeStillStored(txCtx, in.UserID, verified)
		if err != nil {
			return err
		}
		if !stored {
			return wrongCurrentCode()
		}
		if err := s.stores.Sessions.UpsertCodeAuthFactor(txCtx, in.UserID, factor); err != nil {
			return err
		}
		if err := s.stores.CodeChange.KeepOnlyUISession(txCtx, in.UserID, shared.SHA256Hex(in.CookieToken)); err != nil {
			return err
		}
		return s.stores.PasskeySecurity.InsertAuthFactorAlert(txCtx, authFactorAlert(in.UserID, s.clock.Now().UTC(),
			domain.AuthFactorActionChanged, domain.AuthFactorKindCode, in.RemoteIP, in.UserAgent))
	})
}

// codeStillStored reports whether the factor a code was verified against is
// still the stored one, and holds it for the rest of the transaction.
func (s *Service) codeStillStored(txCtx context.Context, userID int64, verified []byte) (bool, error) {
	current, err := s.stores.CodeChange.LockCodeAuthFactor(txCtx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock code factor: %w", err)
	}
	return bytes.Equal(current, verified), nil
}
