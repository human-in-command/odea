package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

const (
	defaultOrgName          = "Odea"
	rotatedTokenGracePeriod = 5 * time.Minute
	sessionTouchDebounce    = 60 * time.Second
	sessionTouchCacheCap    = 4096

	loginMaxFailures           = 5
	loginPublicIDMaxFailures   = 1000
	loginFailureWindow         = 15 * time.Minute
	loginPublicIDFailureWindow = 1 * time.Hour
	loginBaseLockDur           = 5 * time.Minute
	loginMaxLockDur            = 1 * time.Hour
	loginStateTTL              = 24 * time.Hour
	statusTooManyRequests      = 429
)

var lanPrefixes = []netip.Prefix{
	netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 0, 0, 0}), 8),
	netip.PrefixFrom(netip.AddrFrom4([4]byte{172, 16, 0, 0}), 12),
	netip.PrefixFrom(netip.AddrFrom4([4]byte{192, 168, 0, 0}), 16),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fc00::/7"),
}

// ClassifyOrigin classifies a client IP address as "lan" (loopback, RFC 1918,
// link-local, IPv6 ULA, or Tailscale CGNAT 100.64.0.0/10) or "public".
// Unparseable or empty addresses fail safe to "public".
func ClassifyOrigin(rawIP string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return "public"
	}
	addr = addr.Unmap()
	for _, p := range lanPrefixes {
		if p.Contains(addr) {
			return "lan"
		}
	}
	return "public"
}

func isLegacyShortCode(code string) bool {
	trimmed := strings.TrimSpace(code)
	return trimmed != "" && utf8.RuneCountInString(trimmed) < domain.PersonalCodeMinLength
}

// SetupInput holds parameters for bootstrapping the first platform admin.
type SetupInput struct {
	Login            string
	Email            string
	DisplayName      string
	OrganizationName string
	PersonalCode     string
	RemoteIP         string
	UserAgent        string
}

// SetupResult holds the newly created platform admin, organization, and UI cookie token.
type SetupResult struct {
	User         domain.User
	Organization domain.Organization
	Team         domain.Team
	CookieToken  string
	ExpiresAt    time.Time
}

// Stores groups the auth domain repository ports used by Service.
type Stores struct {
	Users           authports.Users
	Provisioning    authports.UserProvisioning
	Sessions        authports.Sessions
	Browsers        authports.BrowserSessions
	EmailAuth       authports.EmailAuth
	Passkeys        authports.Passkeys
	PasskeySecurity authports.PasskeySecurity
	AdminTelemetry  authports.AdminTelemetry
	Feedback        authports.AgentFeedback
	Console         authports.AdminConsole
	AdminRefusals   authports.AdminRefusals
	Machines        authports.MachineTokenStore
	SessionsLookup  authports.SessionLookup
	Gateways        authports.GatewayLookup
	AccountStates   authports.AccountStates
	AccessLinks     authports.AccessLinks
	AccessLinkAudit authports.AccessLinkAudit
	AdminJournal    authports.AdminJournal
}

// Service resolves request actors and handles initial setup, UI login, passkeys, and admin telemetry.
type Service struct {
	tx         ports.TxManager
	stores     Stores
	ephemeral  ports.RateLimitStore
	clock      ports.Clock
	encryption contentEncryptionConfig

	touchMu     sync.Mutex
	lastTouched map[int64]time.Time

	loginMu   sync.Mutex
	memLimits map[string]ports.RateLimitState
}

type contentEncryptionConfig struct {
	configured   bool
	mode         domain.ContentEncryptionMode
	target       domain.ContentReencryptTarget
	keyState     domain.ContentKeyState
	activeKeyID  string
	formerKeyIDs []string
}

// NewService wires an auth Service with its required ports.
func NewService(
	tx ports.TxManager,
	stores Stores,
	clk ports.Clock,
) *Service {
	return &Service{
		tx:          tx,
		stores:      stores,
		clock:       clk,
		lastTouched: make(map[int64]time.Time),
		memLimits:   make(map[string]ports.RateLimitState),
	}
}

// SetEphemeralStore attaches an optional EphemeralStore for distributed login
// brute-force lockout tracking. When unset, an in-memory fallback is used.
func (s *Service) SetEphemeralStore(ephemeral ports.RateLimitStore) {
	s.ephemeral = ephemeral
}

func (s *Service) SetContentEncryptionConfig(
	mode domain.ContentEncryptionMode,
	target domain.ContentReencryptTarget,
	keyState domain.ContentKeyState,
	activeKeyID string,
	formerKeyIDs []string,
) {
	copied := make([]string, len(formerKeyIDs))
	copy(copied, formerKeyIDs)
	s.encryption = contentEncryptionConfig{
		configured:   true,
		mode:         mode,
		target:       target,
		keyState:     keyState,
		activeKeyID:  activeKeyID,
		formerKeyIDs: copied,
	}
}

// ResolveActor resolves transport credentials into a domain.Actor.
// When no credential is present, ActorAnonymous is returned with a nil error.
func (s *Service) ResolveActor(ctx context.Context, creds authports.AuthCredentials) (domain.Actor, error) {
	now := s.clock.Now().UTC()
	if actor, handled, err := s.resolveGatewayActor(ctx, creds, now); handled || err != nil {
		return actor, err
	}
	if actor, handled, err := s.resolveInterfaceActor(ctx, creds, now); handled || err != nil {
		return actor, err
	}
	if creds.RawMachineToken() != "" {
		return s.resolveMachineActor(ctx, creds, now)
	}
	return domain.Actor{Kind: domain.ActorAnonymous}, nil
}

// resolveGatewayActor resolves the external guest gateway token, which takes
// precedence over ambient browser interface cookies so an authenticated
// operator opening a guest gateway link is not rejected for missing
// X-Odea-Interface.
func (s *Service) resolveGatewayActor(ctx context.Context, creds authports.AuthCredentials, now time.Time) (domain.Actor, bool, error) {
	rawGatewayToken := creds.RawGatewayToken()
	if rawGatewayToken == "" {
		return domain.Actor{}, false, nil
	}
	tokenHash := shared.SHA256Hex(rawGatewayToken)
	gw, err := s.stores.Gateways.GetGatewayByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Actor{}, true, domain.Unauthorized(
				apiv3.CodeUnknownToken,
				"The provided gateway token is not recognized.",
				"Verify X-Odea-Gateway or request a new gateway access.",
			)
		}
		return domain.Actor{}, true, fmt.Errorf("resolve gateway token: %w", err)
	}
	if gw.RevokedAt != nil {
		return domain.Actor{}, true, domain.Unauthorized(
			apiv3.CodeTokenRevoked,
			"This gateway access has been revoked.",
			"Request a new gateway invitation.",
		)
	}
	if !gw.ExpiresAt.After(now) {
		return domain.Actor{}, true, domain.Unauthorized(
			apiv3.CodeExpiredToken,
			"This gateway access has expired.",
			"Request a new gateway invitation.",
		)
	}
	if gw.IssuerSuspended {
		return domain.Actor{}, true, domain.RefuseGatewayClosed()
	}
	return domain.Actor{
		Kind:            domain.ActorGateway,
		GatewayID:       gw.ID,
		GatewayThreadID: gw.ThreadID,
		AgentID:         gw.AgentID,
	}, true, nil
}

func (s *Service) resolveInterfaceActor(ctx context.Context, creds authports.AuthCredentials, now time.Time) (domain.Actor, bool, error) {
	rawInterfaceToken := creds.RawInterfaceToken()
	if rawInterfaceToken == "" {
		return domain.Actor{}, false, nil
	}
	if !creds.HasInterfaceHdr {
		// A browser page loaded before a server update can send an older header
		// name. The human reads why and what_to_do; the header stays in details.
		return domain.Actor{}, true, domain.Forbidden(
			apiv3.CodeInterfaceHeaderMiss,
			"This page is older than the server and can no longer talk to it.",
			"Reload the page.",
		).WithDetail("required_header", "X-Odea-Interface: 1")
	}
	tokenHash := shared.SHA256Hex(rawInterfaceToken)
	uiSess, user, err := s.stores.Sessions.GetUISessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Actor{}, true, domain.Unauthorized(
				apiv3.CodeUnknownToken,
				"The interface session cookie is invalid or unknown.",
				"Sign in again through the web interface.",
			)
		}
		return domain.Actor{}, true, fmt.Errorf("resolve ui session: %w", err)
	}
	if !uiSess.ExpiresAt.After(now) {
		return domain.Actor{}, true, domain.Unauthorized(
			apiv3.CodeExpiredToken,
			"The interface session has expired.",
			"Sign in again through the web interface.",
		)
	}
	if user.State != "active" {
		return domain.Actor{}, true, domain.Forbidden(
			apiv3.CodeAccountDisabled,
			"This account is suspended.",
			"Contact a platform administrator.",
		)
	}
	s.bestEffortRecordBrowserUse(ctx, uiSess, now)
	return domain.Actor{
		Kind:          domain.ActorOperator,
		UserID:        user.ID,
		UserLogin:     user.Login,
		PlatformAdmin: user.PlatformAdmin,
		AccountKind:   user.Kind,
	}, true, nil
}

func (s *Service) resolveMachineActor(ctx context.Context, creds authports.AuthCredentials, now time.Time) (domain.Actor, error) {
	tokenHash := shared.SHA256Hex(creds.RawMachineToken())
	machine, tok, owner, err := s.stores.Machines.GetMachineByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Actor{}, domain.Unauthorized(
				apiv3.CodeUnknownToken,
				"The provided machine token is not recognized.",
				"Verify X-Odea-Token or enroll this machine again.",
			)
		}
		return domain.Actor{}, fmt.Errorf("resolve machine token: %w", err)
	}
	if tok.RevokedAt != nil {
		if !s.isValidRotationOverlap(ctx, machine.ID, tok, now) {
			return domain.Actor{}, domain.Unauthorized(
				apiv3.CodeTokenRevoked,
				"This machine token has been revoked.",
				"Re-enroll the machine to obtain a new token.",
			)
		}
	}
	if machine.RetiredAt != nil {
		return domain.Actor{}, domain.Forbidden(
			apiv3.CodeMachineRetired,
			"This machine has been retired.",
			"Enroll a new machine or reactivate it via an operator.",
		)
	}
	if owner.State != "active" {
		return domain.Actor{}, domain.Forbidden(
			apiv3.CodeAccountDisabled,
			"The owner account for this machine is suspended.",
			"Contact a platform administrator.",
		)
	}
	if refusal := owner.Kind.AreaRefusal(domain.AccountAreaWork); refusal != nil {
		return domain.Actor{}, refusal
	}

	// Best-effort usage touch; failure should not block the request.
	_ = s.stores.Machines.TouchMachineToken(ctx, tok.ID, creds.RemoteIP, now)

	actor := domain.Actor{
		Kind:               domain.ActorMachine,
		UserID:             owner.ID,
		UserLogin:          owner.Login,
		PlatformAdmin:      false,
		AccountKind:        owner.Kind,
		MachineID:          machine.ID,
		MachineName:        machine.Name,
		MachineIsInterface: machine.IsInterface,
		LaunchesElsewhere:  machine.LaunchesElsewhere,
	}
	if creds.SessionRef == "" {
		return actor, nil
	}
	return s.attachResolvedSession(ctx, creds, machine, actor, now)
}

func (s *Service) attachResolvedSession(ctx context.Context, creds authports.AuthCredentials, machine domain.Machine, actor domain.Actor, now time.Time) (domain.Actor, error) {
	sessDetail, err := s.resolveSessionRef(ctx, creds, machine.ID)
	if err != nil {
		return domain.Actor{}, err
	}
	if sessDetail.MachineID != machine.ID {
		return domain.Actor{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"The requested session does not belong to this machine.",
			"Use a session declared on the authenticated machine.",
		)
	}
	if sessDetail.EndedAt != nil {
		return domain.Actor{}, domain.Unauthorized(
			apiv3.CodeSessionEnded,
			"This session has already ended.",
			"Declare a new session before making requests.",
		)
	}
	// Before the refresh below: a refused call is not an activity of the session.
	if err := checkSessionPresentation(sessDetail, creds); err != nil {
		return domain.Actor{}, err
	}
	// Best-effort debounced last_seen_at refresh so active sessions do not silently expire.
	if !sessDetail.HandedOver && s.shouldTouchSession(sessDetail.ID, sessDetail.LastSeenAt, now) {
		_ = s.stores.SessionsLookup.TouchSession(ctx, sessDetail.ID, now)
	}
	actor.Kind = domain.ActorSession
	actor.SessionID = sessDetail.ID
	actor.SessionCode = sessDetail.Code
	actor.SessionHandedOver = sessDetail.HandedOver
	actor.AgentID = sessDetail.AgentID
	actor.AgentName = sessDetail.AgentName
	actor.AgentType = sessDetail.AgentType
	actor.Repo = sessDetail.Repo
	return actor, nil
}

func (s *Service) isValidRotationOverlap(ctx context.Context, machineID int64, tok domain.MachineToken, now time.Time) bool {
	if tok.RevokedAt == nil || !now.Before(tok.RevokedAt.Add(rotatedTokenGracePeriod)) {
		return false
	}
	if tok.RevokedBy == "rotation" && strings.HasPrefix(tok.RevokedReason, "rotation:") {
		rawID := strings.TrimPrefix(tok.RevokedReason, "rotation:")
		successorID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || successorID <= 0 {
			return false
		}
		active, err := s.stores.Machines.IsMachineTokenActive(ctx, machineID, successorID)
		return err == nil && active
	}
	if tok.RevokedReason == "rotated" {
		active, err := s.stores.Machines.HasActiveMachineToken(ctx, machineID)
		return err == nil && active
	}
	return false
}

func (s *Service) shouldTouchSession(sessionID int64, dbLastSeen, now time.Time) bool {
	if !dbLastSeen.IsZero() && now.Sub(dbLastSeen) < sessionTouchDebounce {
		return false
	}
	s.touchMu.Lock()
	defer s.touchMu.Unlock()
	if s.lastTouched == nil {
		s.lastTouched = make(map[int64]time.Time)
	}
	if prev, ok := s.lastTouched[sessionID]; ok && now.Sub(prev) < sessionTouchDebounce {
		return false
	}
	if len(s.lastTouched) >= sessionTouchCacheCap {
		cutoff := now.Add(-sessionTouchDebounce)
		for id, ts := range s.lastTouched {
			if ts.Before(cutoff) {
				delete(s.lastTouched, id)
			}
		}
		if len(s.lastTouched) >= sessionTouchCacheCap {
			clear(s.lastTouched)
		}
	}
	s.lastTouched[sessionID] = now
	return true
}

func (s *Service) resolveSessionRef(ctx context.Context, creds authports.AuthCredentials, machineID int64) (domain.SessionDetail, error) {
	ref := creds.SessionRef
	// Resolve by session code first: random 5-character codes can consist solely
	// of digits (2-9), which would otherwise be misread as a numeric session ID.
	relays, err := s.stores.SessionsLookup.ListRelaysByCode(ctx, ref)
	if err != nil {
		return domain.SessionDetail{}, fmt.Errorf("resolve session code %q: %w", ref, err)
	}
	if len(relays) > 0 {
		return chooseRelay(relays, creds, machineID)
	}
	if id, parseErr := strconv.ParseInt(ref, 10, 64); parseErr == nil && id > 0 {
		detail, err := s.stores.SessionsLookup.GetSessionByID(ctx, id)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.SessionDetail{}, domain.Unauthorized(
					apiv3.CodeUnknownSession,
					"The specified session was not found.",
					"Verify X-Odea-Session or declare a new session.",
				)
			}
			return domain.SessionDetail{}, fmt.Errorf("resolve session %d: %w", id, err)
		}
		return detail, nil
	}
	return domain.SessionDetail{}, domain.Unauthorized(
		apiv3.CodeUnknownSession,
		"The specified session code was not found.",
		"Verify X-Odea-Session or declare a new session.",
	)
}

// Setup bootstraps the first platform administrator, default organization,
// default team, personal code auth factor, and initial UI session cookie.
func (s *Service) Setup(ctx context.Context, in SetupInput) (SetupResult, error) {
	login, email, displayName, orgName, err := validateSetupInput(in)
	if err != nil {
		return SetupResult{}, err
	}
	codeFactor, err := shared.HashPersonalCode(in.PersonalCode)
	if err != nil {
		return SetupResult{}, fmt.Errorf("hash personal code: %w", err)
	}
	rawCookie, err := shared.RandomHex(32)
	if err != nil {
		return SetupResult{}, fmt.Errorf("generate ui session token: %w", err)
	}
	now := s.clock.Now().UTC()
	expiresAt := now.Add(domain.AccountKindPerson.SessionTTL())
	return s.runSetupTx(ctx, in, login, email, displayName, orgName, codeFactor, rawCookie, now, expiresAt)
}

func validateSetupInput(in SetupInput) (string, string, string, string, error) {
	login, refusal := domain.ValidateLogin(in.Login)
	if refusal != nil {
		return "", "", "", "", refusal
	}
	email, refusal := domain.ValidateEmail(in.Email)
	if refusal != nil {
		return "", "", "", "", refusal
	}
	if refusal := domain.ValidatePersonalCode(shared.NormalizePersonalCode(in.PersonalCode)); refusal != nil {
		return "", "", "", "", refusal
	}
	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		displayName = login
	}
	displayName = domain.TruncateRunes(displayName, 100)
	orgName := strings.TrimSpace(in.OrganizationName)
	if orgName == "" {
		orgName = defaultOrgName
	}
	orgName = domain.TruncateRunes(orgName, 100)
	return login, email, displayName, orgName, nil
}

func (s *Service) runSetupTx(ctx context.Context, in SetupInput, login, email, displayName, orgName string, codeFactor []byte, rawCookie string, now, expiresAt time.Time) (SetupResult, error) {
	var res SetupResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		r, txErr := s.setupInitialAdminInTx(txCtx, in, login, email, displayName, orgName, codeFactor, rawCookie, now, expiresAt)
		res = r
		return txErr
	})
	if err != nil {
		return SetupResult{}, err
	}
	return res, nil
}

func (s *Service) setupInitialAdminInTx(txCtx context.Context, in SetupInput, login, email, displayName, orgName string, codeFactor []byte, rawCookie string, now, expiresAt time.Time) (SetupResult, error) {
	count, err := s.stores.Users.CountUsers(txCtx)
	if err != nil {
		return SetupResult{}, err
	}
	if count > 0 {
		return SetupResult{}, domain.Conflict(
			apiv3.CodeSetupAlreadyDone,
			"Initial platform setup has already been completed.",
			"Sign in with an existing administrator account instead.",
		)
	}
	user, err := s.stores.Provisioning.CreateUser(txCtx, domain.User{
		Login:         login,
		DisplayName:   displayName,
		Email:         email,
		PlatformAdmin: true,
		Kind:          domain.AccountKindPerson,
		State:         "active",
	})
	if err != nil {
		return SetupResult{}, err
	}
	org, err := s.stores.Provisioning.CreateOrganization(txCtx, orgName)
	if err != nil {
		return SetupResult{}, err
	}
	if err := s.stores.Provisioning.CreateMembership(txCtx, org.ID, user.ID, "owner"); err != nil {
		return SetupResult{}, err
	}
	team, err := s.stores.Provisioning.CreateTeam(txCtx, org.ID, domain.DefaultTeamName, true)
	if err != nil {
		return SetupResult{}, err
	}
	if err := s.stores.Provisioning.AddTeamMember(txCtx, team.ID, user.ID); err != nil {
		return SetupResult{}, err
	}
	if err := s.stores.Sessions.UpsertCodeAuthFactor(txCtx, user.ID, codeFactor); err != nil {
		return SetupResult{}, err
	}
	if err := s.stores.Sessions.CreateUISession(txCtx, domain.UISession{
		TokenHash: shared.SHA256Hex(rawCookie),
		UserID:    user.ID,
		ShortCode: false,
		CreatedAt: now,
		ExpiresAt: expiresAt,
		Browser:   in.UserAgent,
		IP:        in.RemoteIP,
	}); err != nil {
		return SetupResult{}, err
	}
	if err := s.recordSetup(txCtx, user, org, now); err != nil {
		return SetupResult{}, err
	}
	_ = s.stores.Sessions.RecordUILogin(txCtx, &user.ID, true, in.RemoteIP, ClassifyOrigin(in.RemoteIP), in.UserAgent, "code")
	return SetupResult{
		User:         user,
		Organization: org,
		Team:         team,
		CookieToken:  rawCookie,
		ExpiresAt:    expiresAt,
	}, nil
}
