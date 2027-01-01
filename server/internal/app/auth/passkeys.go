package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

type PasskeyLoginResult struct {
	User    domain.User
	Session LoginResult
	Now     time.Time
}

type PasskeyRegistrationProfile struct {
	UserName             string
	DisplayName          string
	ExcludeCredentialIDs []string
}

type RegisterPasskeyParams struct {
	UserID       int64
	StoredData   []byte
	Label        string
	CredentialID string
	IP           string
	UserAgent    string
}

type WithdrawPasskeyParams struct {
	UserID    int64
	UserLogin string
	FactorID  int64
	Code      string
	IP        string
	UserAgent string
}

func (s *Service) CompletePasskeyLogin(
	ctx context.Context,
	credID, ip, userAgent string,
	verifyFn func(rawData []byte) (updatedData []byte, invalidStored bool, err error),
) (PasskeyLoginResult, error) {
	factor, err := s.stores.Passkeys.GetPasskeyFactorByCredentialID(ctx, credID)
	if err != nil {
		return PasskeyLoginResult{}, s.passkeyFailureRefusal(
			ctx, nil, "", ip, userAgent,
			domain.Unauthorized("passkey_rejected", "Passkey was not recognized.", "Try another passkey or sign in with your access code."),
		)
	}
	if lockSec := s.CheckLoginLock(ctx, ip, factor.User.Login); lockSec > 0 {
		return PasskeyLoginResult{}, domain.NewRefusal(
			429,
			apiv3.CodeLocked,
			fmt.Sprintf("Too many failed attempts: UI locked for %d s.", lockSec),
			"Wait for the lockout period to expire before trying again.",
		).WithRetryAfter(lockSec)
	}
	if factor.User.State != "active" {
		return PasskeyLoginResult{}, s.passkeyFailureRefusal(
			ctx, &factor.User.ID, factor.User.Login, ip, userAgent,
			domain.Forbidden(apiv3.CodeAccountDisabled, "This account is suspended.", "Contact a platform administrator."),
		)
	}

	updatedData, invalidStored, err := verifyFn(factor.RawData)
	if err != nil {
		fallback := domain.Unauthorized("passkey_rejected", "Passkey verification failed.", "Try again or sign in with your access code.")
		if invalidStored {
			fallback = domain.Unauthorized("passkey_rejected", "Stored passkey data is invalid.", "Sign in with your access code.")
		}
		return PasskeyLoginResult{}, s.passkeyFailureRefusal(ctx, &factor.User.ID, factor.User.Login, ip, userAgent, fallback)
	}

	s.ClearLoginLock(ctx, ip, factor.User.Login)

	now := s.clock.Now().UTC()
	// Best-effort counter update; login still succeeds if metadata persistence fails.
	_ = s.stores.Passkeys.UpdatePasskeyFactorUsage(ctx, factor.FactorID, updatedData, now)

	loginRes, err := s.IssueUISession(ctx, factor.User, ip, userAgent, "passkey")
	if err != nil {
		return PasskeyLoginResult{}, err
	}
	return PasskeyLoginResult{
		User:    factor.User,
		Session: loginRes,
		Now:     now,
	}, nil
}

// LoadPasskeyRegistrationProfile falls back to fallbackLogin for an unknown
// user; a failed read is an error.
func (s *Service) LoadPasskeyRegistrationProfile(ctx context.Context, userID int64, fallbackLogin string) (PasskeyRegistrationProfile, error) {
	profile := PasskeyRegistrationProfile{
		UserName:    fallbackLogin,
		DisplayName: fallbackLogin,
	}
	email, dname, err := s.stores.PasskeySecurity.GetUserPasskeyIdentity(ctx, userID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
	case err != nil:
		return PasskeyRegistrationProfile{}, fmt.Errorf("read passkey identity: %w", err)
	default:
		if email != "" {
			profile.UserName = email
		}
		if dname != "" {
			profile.DisplayName = dname
		}
	}
	ids, err := s.stores.PasskeySecurity.ListUserPasskeyCredentialIDs(ctx, userID)
	if err != nil {
		return PasskeyRegistrationProfile{}, fmt.Errorf("list passkey credentials: %w", err)
	}
	profile.ExcludeCredentialIDs = ids
	return profile, nil
}

// The security alert is best-effort: its failure does not fail the registration.
func (s *Service) RegisterPasskey(ctx context.Context, p RegisterPasskeyParams) (int64, error) {
	now := s.clock.Now().UTC()
	factorID, err := s.stores.Passkeys.InsertPasskeyFactor(ctx, p.UserID, p.StoredData, p.Label, p.CredentialID, now)
	if err != nil {
		return 0, domain.Conflict("passkey_already_registered", "This passkey is already registered.", "No action needed.")
	}
	label := p.Label
	s.recordPasskeyAlert(ctx, p.UserID, now, domain.AuthFactorActionAdded, &label, p.IP, p.UserAgent)
	return factorID, nil
}

func (s *Service) RenamePasskey(ctx context.Context, userID, factorID int64, rawLabel string) (string, error) {
	label := strings.TrimSpace(rawLabel)
	if label == "" || utf8.RuneCountInString(label) > 60 || strings.ContainsAny(label, "\r\n") {
		return "", domain.InvalidInput(apiv3.CodeInvalidField, "Passkey label must be 1..60 single-line characters.", "Provide a valid label.")
	}
	found, err := s.stores.Passkeys.RenamePasskeyFactor(ctx, factorID, userID, label)
	if err != nil {
		return "", fmt.Errorf("rename passkey %d: %w", factorID, err)
	}
	if !found {
		return "", domain.NotFound(apiv3.CodeNotFound, "Passkey not found.", "Reload your sign-in methods.")
	}
	return label, nil
}

// WithdrawPasskey refuses to remove the last auth factor. The security alert is
// best-effort.
func (s *Service) WithdrawPasskey(ctx context.Context, p WithdrawPasskeyParams) error {
	if err := s.VerifyUserCode(ctx, p.UserID, p.UserLogin, p.Code, p.IP, p.UserAgent); err != nil {
		return err
	}
	totalFactors, err := s.stores.PasskeySecurity.CountUserAuthFactors(ctx, p.UserID)
	if err != nil {
		return fmt.Errorf("count auth factors: %w", err)
	}
	if totalFactors <= 1 {
		return domain.Conflict("last_auth_factor", "Cannot withdraw the last remaining authentication factor.", "Keep at least one sign-in method.")
	}
	label, err := s.stores.Passkeys.DeletePasskeyFactor(ctx, p.FactorID, p.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NotFound(apiv3.CodeNotFound, "Passkey not found.", "Reload your sign-in methods.")
		}
		return fmt.Errorf("withdraw passkey %d: %w", p.FactorID, err)
	}
	s.recordPasskeyAlert(ctx, p.UserID, s.clock.Now().UTC(), domain.AuthFactorActionRemoved, label, p.IP, p.UserAgent)
	return nil
}

func (s *Service) MarkAuthFactorAlertSeen(ctx context.Context, userID, alertID int64) error {
	found, err := s.stores.PasskeySecurity.MarkAuthFactorAlertSeen(ctx, alertID, userID, s.clock.Now().UTC())
	if err != nil {
		return fmt.Errorf("mark alert seen %d: %w", alertID, err)
	}
	if !found {
		return domain.NotFound(apiv3.CodeNotFound, "Alert not found.", "Reload For You.")
	}
	return nil
}

func (s *Service) passkeyFailureRefusal(ctx context.Context, userID *int64, login, ip, userAgent string, fallback error) error {
	if lockSec := s.RecordPasskeyLoginFailure(ctx, userID, login, ip, userAgent); lockSec > 0 {
		return domain.NewRefusal(
			429,
			apiv3.CodeLocked,
			fmt.Sprintf("Passkey rejected. Too many failed attempts: UI locked for %d s.", lockSec),
			"Wait for the lockout period to expire before trying again.",
		).WithRetryAfter(lockSec)
	}
	return fallback
}

func (s *Service) recordPasskeyAlert(ctx context.Context, userID int64, at time.Time, action domain.AuthFactorAction, label *string, rawIP, rawUA string) {
	alert := authFactorAlert(userID, at, action, domain.AuthFactorKindPasskey, rawIP, rawUA)
	alert.Label = label
	// Best-effort audit alert; passkey mutation has already succeeded.
	_ = s.stores.PasskeySecurity.InsertAuthFactorAlert(ctx, alert)
}

// authFactorAlert builds an alert the table accepts whatever the browser sent.
func authFactorAlert(userID int64, at time.Time, action domain.AuthFactorAction, kind domain.AuthFactorKind, rawIP, rawUA string) authports.AuthFactorAlertParams {
	ip := storableText(rawIP, 64)
	if ip == "" {
		ip = "unknown"
	}
	return authports.AuthFactorAlertParams{
		UserID:  userID,
		At:      at,
		Action:  action,
		Kind:    kind,
		IP:      ip,
		Origin:  ClassifyOrigin(rawIP),
		Browser: storableText(rawUA, 200),
	}
}

// storableText drops what PostgreSQL refuses in a text value, then bounds it.
func storableText(s string, maxRunes int) string {
	clean := strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	return domain.TruncateRunes(clean, maxRunes)
}
