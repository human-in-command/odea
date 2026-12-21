package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	passkeyCeremonyTTL       = 5 * time.Minute
	passkeyMaxCeremonies     = 1000
	passkeyRPName            = "Odea"
	passkeyCeremonyKeyPrefix = "webauthn:"
)

type passkeyCeremonyKind string

const (
	ceremonyRegistration   passkeyCeremonyKind = "registration"
	ceremonyAuthentication passkeyCeremonyKind = "authentication"
)

func (h *handler) registerPasskeyRoutes(mux *http.ServeMux) {
	// Public passkey sign-in routes
	mux.HandleFunc("POST /api/v3/ui/login/passkey/options", h.handlePasskeyLoginOptions)
	mux.HandleFunc("POST /api/v3/ui/login/passkey/verify", h.handlePasskeyLoginVerify)

	// Authenticated passkey management routes
	mux.HandleFunc("POST /api/v3/ui/passkeys/options", h.handlePasskeyRegisterOptions)
	mux.HandleFunc("POST /api/v3/ui/passkeys/register", h.handlePasskeyRegister)
	mux.HandleFunc("PATCH /api/v3/ui/passkeys/{factor_id}", h.handlePasskeyRename)
	mux.HandleFunc("POST /api/v3/ui/passkeys/{factor_id}/withdraw", h.handlePasskeyWithdraw)
	mux.HandleFunc("POST /api/v3/ui/auth-factors/alerts/{alert_id}/seen", h.handleAuthFactorAlertSeen)
}

func (h *handler) ensureAuthService(w http.ResponseWriter, r *http.Request) bool {
	if h.deps.Auth == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			httpx.CodeServiceUnavailable,
			"Auth service is unavailable.",
			"Retry when the database is available.",
		))
		return false
	}
	return true
}

// EffectivePasskeyRPID resolves the WebAuthn Relying Party ID from configuration or the request Host.
func EffectivePasskeyRPID(r *http.Request, passkeyRPID string) string {
	if rp := strings.TrimSpace(passkeyRPID); rp != "" {
		return rp
	}
	host := r.Host
	if hostPort, _, err := net.SplitHostPort(host); err == nil {
		host = hostPort
	}
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return "localhost"
	}
	return host
}

// EffectivePasskeyOrigin resolves the expected WebAuthn origin from configuration or RPID.
func EffectivePasskeyOrigin(r *http.Request, passkeyRPID, passkeyOrigin string) string {
	if orig := strings.TrimSpace(passkeyOrigin); orig != "" {
		return orig
	}
	return "https://" + EffectivePasskeyRPID(r, passkeyRPID)
}

// PasskeysAvailable reports whether WebAuthn passkeys are allowed on this request origin.
func PasskeysAvailable(r *http.Request, passkeyRPID string) bool {
	https := httpx.IsHTTPSRequest(r)
	host := r.Host
	if hostPort, _, err := net.SplitHostPort(host); err == nil {
		host = hostPort
	}
	host = strings.TrimRight(strings.TrimSpace(strings.ToLower(host)), ".")
	isLoopback := host == "localhost" || host == "127.0.0.1"

	if rp := strings.TrimRight(strings.TrimSpace(strings.ToLower(passkeyRPID)), "."); rp != "" {
		if rp == "localhost" && isLoopback {
			return true
		}
		if !https {
			return false
		}
		return host == rp || strings.HasSuffix(host, "."+rp)
	}
	if https {
		return true
	}
	return isLoopback
}

func (h *handler) effectivePasskeyRPID(r *http.Request) string {
	return EffectivePasskeyRPID(r, h.deps.PasskeyRPID)
}

func (h *handler) effectivePasskeyOrigin(r *http.Request) string {
	return EffectivePasskeyOrigin(r, h.deps.PasskeyRPID, h.deps.PasskeyOrigin)
}

func (h *handler) passkeysAvailable(r *http.Request) bool {
	return PasskeysAvailable(r, h.deps.PasskeyRPID)
}

func (h *handler) handlePasskeyLoginOptions(w http.ResponseWriter, r *http.Request) {
	if !h.passkeysAvailable(r) {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict("passkeys_unavailable", "Passkeys are not available on this origin.", "Access Odea over HTTPS."))
		return
	}
	now := h.deps.Clock.Now().UTC()
	ceremonyID, challenge, err := h.deps.Passkeys.open(r.Context(), ceremonyAuthentication, now, 0, "")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("open passkey login ceremony: %w", err))
		return
	}
	rpID := h.effectivePasskeyRPID(r)
	opts := passkeyLoginOptionsJSON{
		Challenge:        base64.RawURLEncoding.EncodeToString(challenge),
		Timeout:          int(passkeyCeremonyTTL.Milliseconds()),
		RPID:             rpID,
		UserVerification: "required",
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, passkeyLoginOptionsResponseJSON{
		Ceremony: ceremonyID,
		Options:  opts,
	})
}

func (h *handler) writePasskeyLoginFailure(w http.ResponseWriter, r *http.Request, ip, ua, lockPrefix string, fallback error) {
	if h.deps.Auth != nil {
		if lockSec := h.deps.Auth.RecordPasskeyLoginFailure(r.Context(), nil, "", ip, ua); lockSec > 0 {
			httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
				http.StatusTooManyRequests,
				apiv3.CodeLocked,
				fmt.Sprintf("%s Too many failed attempts: UI locked for %d s.", lockPrefix, lockSec),
				"Wait for the lockout period to expire before trying again.",
			).WithRetryAfter(lockSec))
			return
		}
	}
	httpx.WriteError(w, r, h.deps.Logger, fallback)
}

func (h *handler) verifyStoredPasskeyAssertion(r *http.Request, cred webauthnCredential, challenge, rawData []byte) ([]byte, bool, error) {
	var stored passkeyStoredData
	if err := json.Unmarshal(rawData, &stored); err != nil {
		return nil, true, err
	}
	newSignCount, backedUp, err := verifyWebAuthnAssertion(
		cred,
		challenge,
		h.effectivePasskeyRPID(r),
		h.effectivePasskeyOrigin(r),
		stored.PublicKeyCOSE,
		stored.SignCount,
	)
	if err != nil {
		return nil, false, err
	}
	stored.SignCount = newSignCount
	stored.BackedUp = backedUp
	updatedData, _ := json.Marshal(stored)
	return updatedData, false, nil
}

func (h *handler) handlePasskeyLoginVerify(w http.ResponseWriter, r *http.Request) {
	if !h.passkeysAvailable(r) {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict("passkeys_unavailable", "Passkeys are not available on this origin.", "Access Odea over HTTPS."))
		return
	}
	var body struct {
		Ceremony   string             `json:"ceremony"`
		Credential webauthnCredential `json:"credential"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	ip := httpx.ClientIP(r)
	ua := r.UserAgent()
	if h.deps.Auth != nil {
		if lockSec := h.deps.Auth.CheckLoginLock(r.Context(), ip, ""); lockSec > 0 {
			httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
				http.StatusTooManyRequests,
				apiv3.CodeLocked,
				fmt.Sprintf("Too many failed attempts: UI locked for %d s.", lockSec),
				"Wait for the lockout period to expire before trying again.",
			).WithRetryAfter(lockSec))
			return
		}
	}
	now := h.deps.Clock.Now().UTC()
	c, ok := h.deps.Passkeys.take(r.Context(), strings.TrimSpace(body.Ceremony), ceremonyAuthentication, now)
	if !ok {
		h.writePasskeyLoginFailure(w, r, ip, ua, "Passkey ceremony rejected.", domain.Unauthorized("unknown_ceremony", "Passkey ceremony is unknown or expired.", "Restart sign-in."))
		return
	}
	credID := strings.TrimSpace(body.Credential.RawID)
	if credID == "" {
		credID = strings.TrimSpace(body.Credential.ID)
	}
	if credID == "" || h.deps.Auth == nil {
		h.writePasskeyLoginFailure(w, r, ip, ua, "Passkey rejected.", domain.Unauthorized("passkey_rejected", "Passkey verification failed.", "Try again or sign in with your access code."))
		return
	}

	res, err := h.deps.Auth.CompletePasskeyLogin(r.Context(), credID, ip, ua, func(rawData []byte) ([]byte, bool, error) {
		return h.verifyStoredPasskeyAssertion(r, body.Credential, c.Challenge, rawData)
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	httpx.SetInterfaceCookie(w, r, res.Session.CookieToken, res.Session.ExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, passkeyLoginResultJSON{
		Authenticated: true,
		ExpiresInS:    int(res.Session.ExpiresAt.Sub(now).Seconds()),
		User: passkeyLoginUserJSON{
			ID:            res.User.ID,
			Login:         res.User.Login,
			DisplayName:   res.User.DisplayName,
			Email:         res.User.Email,
			PlatformAdmin: res.User.PlatformAdmin,
			CodeCourt:     false,
		},
	})
}

func (h *handler) handlePasskeyRegisterOptions(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.passkeysAvailable(r) {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict("passkeys_unavailable", "Passkeys are not available on this origin.", "Access Odea over HTTPS."))
		return
	}
	var body struct {
		Code  string `json:"code"`
		Label string `json:"label"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	userName := actor.UserLogin
	displayName := actor.UserLogin
	exclude := make([]passkeyExcludeCredentialJSON, 0)
	if h.deps.Auth != nil {
		if err := h.deps.Auth.VerifyUserCode(r.Context(), actor.UserID, actor.UserLogin, body.Code, httpx.ClientIP(r), r.UserAgent()); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		prof := h.deps.Auth.LoadPasskeyRegistrationProfile(r.Context(), actor.UserID, actor.UserLogin)
		userName = prof.UserName
		displayName = prof.DisplayName
		for _, cid := range prof.ExcludeCredentialIDs {
			exclude = append(exclude, passkeyExcludeCredentialJSON{Type: "public-key", ID: cid})
		}
	}

	label := strings.TrimSpace(body.Label)
	if label == "" {
		label = "Passkey"
	}
	label = domain.TruncateRunes(label, 60)

	now := h.deps.Clock.Now().UTC()
	ceremonyID, challenge, err := h.deps.Passkeys.open(r.Context(), ceremonyRegistration, now, actor.UserID, label)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("open passkey registration ceremony: %w", err))
		return
	}

	userHandle := []byte(fmt.Sprintf("agora-user-%d", actor.UserID))
	rpID := h.effectivePasskeyRPID(r)

	opts := passkeyRegisterOptionsJSON{
		RP: passkeyRPJSON{
			ID:   rpID,
			Name: passkeyRPName,
		},
		User: passkeyUserJSON{
			ID:          base64.RawURLEncoding.EncodeToString(userHandle),
			Name:        userName,
			DisplayName: displayName,
		},
		Challenge: base64.RawURLEncoding.EncodeToString(challenge),
		PubKeyCredParams: []passkeyCredParamJSON{
			{Type: "public-key", Alg: -7},   // ES256
			{Type: "public-key", Alg: -8},   // EdDSA
			{Type: "public-key", Alg: -257}, // RS256
		},
		Timeout: int(passkeyCeremonyTTL.Milliseconds()),
		AuthenticatorSelection: passkeyAuthenticatorSelectionJSON{
			ResidentKey:      "required",
			UserVerification: "required",
		},
		Attestation:        "none",
		ExcludeCredentials: exclude,
	}

	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, passkeyRegisterOptionsResponseJSON{
		Ceremony: ceremonyID,
		Options:  opts,
	})
}

func (h *handler) handlePasskeyRegister(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.passkeysAvailable(r) {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict("passkeys_unavailable", "Passkeys are not available on this origin.", "Access Odea over HTTPS."))
		return
	}
	var body struct {
		Ceremony   string             `json:"ceremony"`
		Credential webauthnCredential `json:"credential"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	c, ok := h.deps.Passkeys.take(r.Context(), strings.TrimSpace(body.Ceremony), ceremonyRegistration, now)
	if !ok || c.UserID != actor.UserID {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput("unknown_ceremony", "Passkey registration ceremony is unknown or expired.", "Restart passkey registration."))
		return
	}

	reg, err := verifyWebAuthnRegistration(
		body.Credential,
		c.Challenge,
		h.effectivePasskeyRPID(r),
		h.effectivePasskeyOrigin(r),
	)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput("passkey_rejected", "Passkey registration response is invalid.", "Try registering the passkey again.").WithCause(err))
		return
	}
	if !h.ensureAuthService(w, r) {
		return
	}

	storedJSON, _ := json.Marshal(passkeyStoredData{
		PublicKeyCOSE: base64.RawURLEncoding.EncodeToString(reg.PublicKeyCOSE),
		SignCount:     reg.SignCount,
		AAGUID:        reg.AAGUID,
		BackedUp:      reg.BackedUp,
		Transports:    body.Credential.Response.Transports,
	})
	credIDB64 := base64.RawURLEncoding.EncodeToString(reg.CredentialID)

	factorID, err := h.deps.Auth.RegisterPasskey(r.Context(), authapp.RegisterPasskeyParams{
		UserID:       actor.UserID,
		StoredData:   storedJSON,
		Label:        c.Label,
		CredentialID: credIDB64,
		IP:           httpx.ClientIP(r),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, passkeyIDLabelJSON{
		ID:    factorID,
		Label: c.Label,
	})
}

func (h *handler) handlePasskeyRename(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	factorID, err := httpx.ParsePositiveID(r.PathValue("factor_id"), "factor_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(w, r) {
		return
	}
	label, err := h.deps.Auth.RenamePasskey(r.Context(), actor.UserID, factorID, body.Label)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, passkeyIDLabelJSON{
		ID:    factorID,
		Label: label,
	})
}

func (h *handler) handlePasskeyWithdraw(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	factorID, err := httpx.ParsePositiveID(r.PathValue("factor_id"), "factor_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(w, r) {
		return
	}
	if err := h.deps.Auth.WithdrawPasskey(r.Context(), authapp.WithdrawPasskeyParams{
		UserID:    actor.UserID,
		UserLogin: actor.UserLogin,
		FactorID:  factorID,
		Code:      body.Code,
		IP:        httpx.ClientIP(r),
		UserAgent: r.UserAgent(),
	}); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, passkeyWithdrawJSON{
		ID:        factorID,
		Withdrawn: true,
	})
}

func (h *handler) handleAuthFactorAlertSeen(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	alertID, err := httpx.ParsePositiveID(r.PathValue("alert_id"), "alert_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(w, r) {
		return
	}
	if err := h.deps.Auth.MarkAuthFactorAlertSeen(r.Context(), actor.UserID, alertID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, passkeyAlertSeenJSON{OK: true, ID: alertID})
}
