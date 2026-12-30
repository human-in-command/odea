package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

// LoginInput holds parameters for human UI login with a personal code.
type LoginInput struct {
	Login     string
	Code      string
	RemoteIP  string
	UserAgent string
}

// LoginResult holds the authenticated user and new UI cookie token.
type LoginResult struct {
	User        domain.User
	CookieToken string
	ExpiresAt   time.Time
}

// Login authenticates a human user with their login and personal code.
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	login := strings.ToLower(strings.TrimSpace(in.Login))
	remoteIP := strings.TrimSpace(in.RemoteIP)
	origin := ClassifyOrigin(remoteIP)

	// Legacy short codes (< minCodeLength characters) are rejected from public
	// origins before any hash derivation or lockout counting.
	if origin != "lan" && isLegacyShortCode(in.Code) {
		return LoginResult{}, domain.Forbidden(
			apiv3.CodeCodeTooShort,
			"Code too short for an external sign-in: set a personal code of at least 8 characters.",
			"Sign in from the local network, then change your personal code under My sign-in methods.",
		)
	}
	now := s.clock.Now().UTC()
	limitKeys := loginRateLimitKeys(remoteIP, login, origin)
	if err := s.loginLockedError(ctx, limitKeys, now); err != nil {
		return LoginResult{}, err
	}
	if in.Code == "" {
		return LoginResult{}, s.loginFailureRefusal(ctx, limitKeys, now)
	}
	user, err := s.lookupLoginUser(ctx, login)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			_ = s.stores.Sessions.RecordUILogin(ctx, nil, false, remoteIP, origin, in.UserAgent, "code")
			return LoginResult{}, s.loginFailureRefusal(ctx, limitKeys, now)
		}
		return LoginResult{}, fmt.Errorf("lookup login %q: %w", login, err)
	}
	if user.State != "active" {
		return LoginResult{}, domain.Forbidden(
			apiv3.CodeAccountDisabled,
			"This account is suspended.",
			"Contact a platform administrator.",
		)
	}
	// Include the resolved account login in public rate-limit keys so
	// single-user blank-login attempts and explicit login attempts share one
	// public safety-net counter without ever locking out LAN logins.
	limitKeys = loginRateLimitKeys(remoteIP, user.Login, origin)
	if err := s.loginLockedError(ctx, limitKeys, now); err != nil {
		return LoginResult{}, err
	}
	factorData, err := s.stores.Sessions.GetCodeAuthFactor(ctx, user.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return LoginResult{}, domain.Unauthorized(
				apiv3.CodeCodeNotSet,
				"No personal code is configured for this account.",
				"Use another authentication factor or contact an administrator.",
			)
		}
		return LoginResult{}, fmt.Errorf("load code factor: %w", err)
	}
	if !shared.VerifyPersonalCode(in.Code, factorData) {
		_ = s.stores.Sessions.RecordUILogin(ctx, &user.ID, false, remoteIP, origin, in.UserAgent, "code")
		return LoginResult{}, s.loginFailureRefusal(ctx, limitKeys, now)
	}
	s.clearLoginFailures(ctx, limitKeys)
	rawCookie, err := shared.RandomHex(32)
	if err != nil {
		return LoginResult{}, fmt.Errorf("generate ui session token: %w", err)
	}
	expiresAt := now.Add(user.Kind.SessionTTL())
	shortCode := isLegacyShortCode(in.Code)
	if err := s.createLoginUISession(ctx, user, factorData, rawCookie, shortCode, remoteIP, origin, in.UserAgent, now, expiresAt); err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		User:        user,
		CookieToken: rawCookie,
		ExpiresAt:   expiresAt,
	}, nil
}

func (s *Service) loginLockedError(ctx context.Context, keys []loginRateLimitKey, now time.Time) error {
	remainingSec := s.checkLoginLocked(ctx, keys, now)
	if remainingSec <= 0 {
		return nil
	}
	return domain.NewRefusal(
		statusTooManyRequests,
		apiv3.CodeLocked,
		fmt.Sprintf("Too many failed login attempts: UI is locked for %d s.", remainingSec),
		"Wait for the lockout period to expire before trying again.",
	).WithRetryAfter(remainingSec)
}

func (s *Service) loginFailureRefusal(ctx context.Context, keys []loginRateLimitKey, now time.Time) error {
	if lockSec := s.recordLoginFailure(ctx, keys, now); lockSec > 0 {
		return domain.NewRefusal(
			statusTooManyRequests,
			apiv3.CodeLocked,
			fmt.Sprintf("Invalid login or personal code. UI locked for %d s.", lockSec),
			"Wait for the lockout period to expire before trying again.",
		).WithRetryAfter(lockSec)
	}
	return wrongLoginOrCode()
}

func wrongLoginOrCode() *domain.Refusal {
	return domain.Unauthorized(
		apiv3.CodeWrongInterfaceCode,
		"Invalid login or personal code.",
		"Check your credentials and retry.",
	)
}

func wrongCurrentCode() *domain.Refusal {
	return domain.Forbidden(
		apiv3.CodeWrongInterfaceCode,
		"Wrong personal code.",
		"Re-enter your personal access code and try again.",
	)
}

func (s *Service) lookupLoginUser(ctx context.Context, login string) (domain.User, error) {
	if login == "" {
		// With one active personal account (login_required: false), the lock screen omits the login field.
		return s.stores.Users.GetSoleActivePerson(ctx)
	}
	if strings.Contains(login, "@") {
		return s.stores.EmailAuth.GetUserByEmail(ctx, login)
	}
	return s.stores.Users.GetUserByLogin(ctx, login)
}

func (s *Service) createLoginUISession(ctx context.Context, user domain.User, verified []byte, rawCookie string, shortCode bool, remoteIP, origin, userAgent string, now, expiresAt time.Time) error {
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		stored, err := s.codeStillStored(txCtx, user.ID, verified)
		if err != nil {
			return err
		}
		if !stored {
			return wrongLoginOrCode()
		}
		if err := s.stores.Sessions.CreateUISession(txCtx, domain.UISession{
			TokenHash: shared.SHA256Hex(rawCookie),
			UserID:    user.ID,
			ShortCode: shortCode,
			CreatedAt: now,
			ExpiresAt: expiresAt,
			Browser:   userAgent,
			IP:        remoteIP,
		}); err != nil {
			return err
		}
		_ = s.stores.Sessions.RecordUILogin(txCtx, &user.ID, true, remoteIP, origin, userAgent, "code")
		return nil
	})
}

type loginRateLimitKey struct {
	key           string
	maxFailures   int
	failureWindow time.Duration
}

// loginRateLimitKeys builds the active rate-limit buckets for a login attempt.
// The per-IP bucket always uses the strict threshold; the per-login safety net
// is only consulted and incremented for public origins with a high threshold so
// external brute-force attempts can never lock out LAN users.
func loginRateLimitKeys(remoteIP, login, origin string) []loginRateLimitKey {
	keys := make([]loginRateLimitKey, 0, 2)
	if remoteIP != "" {
		keys = append(keys, loginRateLimitKey{
			key:           "login:ip:" + remoteIP,
			maxFailures:   loginMaxFailures,
			failureWindow: loginFailureWindow,
		})
	}
	if origin == "public" && login != "" {
		keys = append(keys, loginRateLimitKey{
			key:           "login:id:" + strings.ToLower(strings.TrimSpace(login)),
			maxFailures:   loginPublicIDMaxFailures,
			failureWindow: loginPublicIDFailureWindow,
		})
	}
	return keys
}

func (s *Service) getRateLimit(ctx context.Context, key string, now time.Time) *ports.RateLimitState {
	if s.ephemeral != nil {
		st, err := s.ephemeral.GetRateLimit(ctx, key)
		if err == nil {
			return st
		}
	}
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	st, ok := s.memLimits[key]
	if !ok {
		return nil
	}
	if !st.Until.After(now) && now.Sub(st.UpdatedAt) > loginStateTTL {
		delete(s.memLimits, key)
		return nil
	}
	cp := st
	return &cp
}

func (s *Service) deleteRateLimit(ctx context.Context, key string) {
	if s.ephemeral != nil {
		_ = s.ephemeral.DeleteRateLimit(ctx, key)
	}
	s.loginMu.Lock()
	delete(s.memLimits, key)
	s.loginMu.Unlock()
}

func (s *Service) checkLoginLocked(ctx context.Context, keys []loginRateLimitKey, now time.Time) int {
	var maxRem time.Duration
	for _, entry := range keys {
		st := s.getRateLimit(ctx, entry.key, now)
		if st != nil && st.Until.After(now) {
			if rem := st.Until.Sub(now); rem > maxRem {
				maxRem = rem
			}
		}
	}
	if maxRem <= 0 {
		return 0
	}
	sec := int((maxRem + time.Second - 1) / time.Second)
	if sec < 1 {
		sec = 1
	}
	return sec
}

func advanceLoginFailureState(st ports.RateLimitState, maxFailures int, window time.Duration, now time.Time) (ports.RateLimitState, time.Duration) {
	if !st.UpdatedAt.IsZero() && now.Sub(st.UpdatedAt) > window {
		st.Failures = 0
	}
	st.Failures++
	st.UpdatedAt = now
	var lockDur time.Duration
	if st.Failures >= maxFailures {
		st.Locks++
		st.Failures = 0
		lockDur = loginBaseLockDur
		for i := 1; i < st.Locks && lockDur < loginMaxLockDur; i++ {
			lockDur *= 2
		}
		if lockDur > loginMaxLockDur {
			lockDur = loginMaxLockDur
		}
		st.Until = now.Add(lockDur)
	}
	return st, lockDur
}

// advanceMemoryLoginFailure counts one failure in the in-memory login counter of entry.
func (s *Service) advanceMemoryLoginFailure(entry loginRateLimitKey, now time.Time) time.Duration {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	st := s.memLimits[entry.key]
	if !st.Until.After(now) && !st.UpdatedAt.IsZero() && now.Sub(st.UpdatedAt) > loginStateTTL {
		st = ports.RateLimitState{}
	}
	st, lockDur := advanceLoginFailureState(st, entry.maxFailures, entry.failureWindow, now)
	s.memLimits[entry.key] = st
	return lockDur
}

func (s *Service) recordLoginFailure(ctx context.Context, keys []loginRateLimitKey, now time.Time) int {
	var maxLock time.Duration
	for _, entry := range keys {
		var lockDur time.Duration
		if s.ephemeral != nil {
			existing, err := s.ephemeral.GetRateLimit(ctx, entry.key)
			if err != nil {
				// The stored counter cannot be read: count in memory and leave the stored state untouched.
				lockDur = s.advanceMemoryLoginFailure(entry, now)
			} else {
				var st ports.RateLimitState
				if existing != nil {
					st = *existing
				}
				st, lockDur = advanceLoginFailureState(st, entry.maxFailures, entry.failureWindow, now)
				if err := s.ephemeral.SetRateLimit(ctx, entry.key, st, loginStateTTL); err != nil {
					s.loginMu.Lock()
					s.memLimits[entry.key] = st
					s.loginMu.Unlock()
				}
			}
		} else {
			lockDur = s.advanceMemoryLoginFailure(entry, now)
		}
		if lockDur > maxLock {
			maxLock = lockDur
		}
	}
	if maxLock <= 0 {
		return 0
	}
	return int((maxLock + time.Second - 1) / time.Second)
}

func (s *Service) clearLoginFailures(ctx context.Context, keys []loginRateLimitKey) {
	for _, entry := range keys {
		s.deleteRateLimit(ctx, entry.key)
	}
}

// CheckLoginLock returns the remaining lockout duration in seconds for remoteIP
// (and optionally login on public origins), or 0 when not locked.
func (s *Service) CheckLoginLock(ctx context.Context, remoteIP, login string) int {
	ip := strings.TrimSpace(remoteIP)
	origin := ClassifyOrigin(ip)
	keys := loginRateLimitKeys(ip, strings.ToLower(strings.TrimSpace(login)), origin)
	if len(keys) == 0 {
		return 0
	}
	return s.checkLoginLocked(ctx, keys, s.clock.Now().UTC())
}

// RecordPasskeyLoginFailure logs a failed passkey sign-in attempt to ui_logins
// and increments the IP/account login lockout counters. Returns the lockout
// duration in seconds when a lockout is triggered, or 0 otherwise.
func (s *Service) RecordPasskeyLoginFailure(ctx context.Context, userID *int64, login, remoteIP, userAgent string) int {
	ip := strings.TrimSpace(remoteIP)
	origin := ClassifyOrigin(ip)
	_ = s.stores.Sessions.RecordUILogin(ctx, userID, false, ip, origin, userAgent, "passkey")
	keys := loginRateLimitKeys(ip, strings.ToLower(strings.TrimSpace(login)), origin)
	if len(keys) == 0 {
		return 0
	}
	return s.recordLoginFailure(ctx, keys, s.clock.Now().UTC())
}

// ClearLoginLock clears active login failure counters for remoteIP (and login on
// public origins) after a successful sign-in.
func (s *Service) ClearLoginLock(ctx context.Context, remoteIP, login string) {
	ip := strings.TrimSpace(remoteIP)
	origin := ClassifyOrigin(ip)
	keys := loginRateLimitKeys(ip, strings.ToLower(strings.TrimSpace(login)), origin)
	s.clearLoginFailures(ctx, keys)
}

// SessionState inspects an optional interface cookie and returns whether the
// browser is authenticated and whether initial instance setup is still needed.
func (s *Service) SessionState(ctx context.Context, cookieToken string) (authports.UISessionState, error) {
	userCount, err := s.stores.Users.CountUsers(ctx)
	if err != nil {
		return authports.UISessionState{}, fmt.Errorf("count users: %w", err)
	}
	state := authports.UISessionState{
		SetupRequired: userCount == 0,
		CodeDefined:   userCount > 0,
	}
	if userCount > 0 {
		if state.LoginRequired, err = s.loginRequired(ctx); err != nil {
			return authports.UISessionState{}, err
		}
	}
	if strings.TrimSpace(cookieToken) == "" {
		return state, nil
	}
	sess, user, err := s.stores.Sessions.GetUISessionByTokenHash(ctx, shared.SHA256Hex(cookieToken))
	if err != nil {
		return state, nil
	}
	if s.clock.Now().UTC().After(sess.ExpiresAt) || user.State != "active" {
		return state, nil
	}
	state.Authenticated = true
	state.ShortCode = sess.ShortCode
	state.User = &user
	return state, nil
}

func (s *Service) loginRequired(ctx context.Context) (bool, error) {
	_, err := s.stores.Users.GetSoleActivePerson(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("find sole active person: %w", err)
	}
	return false, nil
}

// BrowserSessionEnded reports that the session behind cookieToken is gone or
// expired, or its account no longer active. A lookup that fails says nothing.
func (s *Service) BrowserSessionEnded(ctx context.Context, cookieToken string) bool {
	sess, user, err := s.stores.Sessions.GetUISessionByTokenHash(ctx, shared.SHA256Hex(cookieToken))
	if err != nil {
		return errors.Is(err, domain.ErrNotFound)
	}
	return !sess.ExpiresAt.After(s.clock.Now().UTC()) || user.State != "active"
}

// Logout revokes the durable browser interface session associated with cookieToken.
func (s *Service) Logout(ctx context.Context, cookieToken string) error {
	trimmed := strings.TrimSpace(cookieToken)
	if trimmed == "" {
		return nil
	}
	return s.stores.Sessions.DeleteUISessionByTokenHash(ctx, shared.SHA256Hex(trimmed))
}

// VerifyUserCode re-verifies the personal access code of userID for sensitive
// account gestures such as registering or withdrawing a passkey. It applies the
// same off-LAN short-code refusal and IP/account lockout rules as UI sign-in.
func (s *Service) VerifyUserCode(ctx context.Context, userID int64, login, code, remoteIP, userAgent string) error {
	_, err := s.verifyUserCode(ctx, userID, login, code, remoteIP, userAgent)
	return err
}

// verifyUserCode is VerifyUserCode, returning the factor the code was verified against.
func (s *Service) verifyUserCode(ctx context.Context, userID int64, login, code, remoteIP, userAgent string) ([]byte, error) {
	ip := strings.TrimSpace(remoteIP)
	origin := ClassifyOrigin(ip)
	if origin != "lan" && isLegacyShortCode(code) {
		return nil, domain.Forbidden(
			apiv3.CodeCodeTooShort,
			"Code too short for an external verification: set a personal code of at least 8 characters.",
			"From the local network, change your personal code under My sign-in methods.",
		)
	}

	now := s.clock.Now().UTC()
	limitKeys := loginRateLimitKeys(ip, strings.ToLower(strings.TrimSpace(login)), origin)
	if remainingSec := s.checkLoginLocked(ctx, limitKeys, now); remainingSec > 0 {
		return nil, domain.NewRefusal(
			statusTooManyRequests,
			apiv3.CodeLocked,
			fmt.Sprintf("Too many failed attempts: code verification locked for %d s.", remainingSec),
			"Wait for the lockout period to expire before trying again.",
		).WithRetryAfter(remainingSec)
	}

	factorData, err := s.stores.Sessions.GetCodeAuthFactor(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.Conflict(
				apiv3.CodeCodeNotSet,
				"No personal code is configured for this account.",
				"Set a personal access code first.",
			)
		}
		return nil, fmt.Errorf("load code factor: %w", err)
	}
	if !shared.VerifyPersonalCode(code, factorData) {
		_ = s.stores.Sessions.RecordUILogin(ctx, &userID, false, ip, origin, userAgent, "code")
		if lockSec := s.recordLoginFailure(ctx, limitKeys, now); lockSec > 0 {
			return nil, domain.NewRefusal(
				statusTooManyRequests,
				apiv3.CodeLocked,
				fmt.Sprintf("Wrong personal code. Too many failed attempts: locked for %d s.", lockSec),
				"Wait for the lockout period to expire before trying again.",
			).WithRetryAfter(lockSec)
		}
		return nil, wrongCurrentCode()
	}
	s.clearLoginFailures(ctx, limitKeys)
	return factorData, nil
}

// IssueUISession creates a new durable browser session cookie for an already
// authenticated user (e.g. after WebAuthn passkey verification).
func (s *Service) IssueUISession(ctx context.Context, user domain.User, remoteIP, userAgent, method string) (LoginResult, error) {
	if user.State != "active" {
		return LoginResult{}, domain.Forbidden(
			apiv3.CodeAccountDisabled,
			"This account is suspended.",
			"Contact a platform administrator.",
		)
	}
	rawCookie, err := shared.RandomHex(32)
	if err != nil {
		return LoginResult{}, fmt.Errorf("generate ui session token: %w", err)
	}
	now := s.clock.Now().UTC()
	expiresAt := now.Add(user.Kind.SessionTTL())
	if method != "passkey" {
		method = "code"
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.Sessions.CreateUISession(txCtx, domain.UISession{
			TokenHash: shared.SHA256Hex(rawCookie),
			UserID:    user.ID,
			ShortCode: false,
			CreatedAt: now,
			ExpiresAt: expiresAt,
			Browser:   userAgent,
			IP:        remoteIP,
		}); err != nil {
			return err
		}
		_ = s.stores.Sessions.RecordUILogin(txCtx, &user.ID, true, remoteIP, ClassifyOrigin(remoteIP), userAgent, method)
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		User:        user,
		CookieToken: rawCookie,
		ExpiresAt:   expiresAt,
	}, nil
}
