package auth

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
)

type adminAccountStateJSON struct {
	UserID int64                  `json:"user_id"`
	Login  string                 `json:"login"`
	State  domain.OrgAccountState `json:"state"`
}

func (h *handler) handleAdminSetAccountState(writer http.ResponseWriter, request *http.Request) {
	actor, err := h.requireAdminConsoleOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	userID, err := httpx.ParsePositiveID(request.PathValue("user_id"), "user_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body accountStateBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	account, err := h.deps.Auth.SetAccountState(request.Context(), domain.AccountStateRequest{
		ActorUserID:  actor.UserID,
		TargetUserID: userID,
		Next:         body.State,
		Confirmed:    body.Confirm,
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, adminAccountStateJSON{
		UserID: account.UserID,
		Login:  account.Login,
		State:  account.State,
	})
}

type adminAdministratorJSON struct {
	UserID        int64  `json:"user_id"`
	Login         string `json:"login"`
	PlatformAdmin bool   `json:"platform_admin"`
}

func (h *handler) handleAdminWithdrawAdministrator(writer http.ResponseWriter, request *http.Request) {
	actor, err := h.requireAdminConsoleOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	userID, err := httpx.ParsePositiveID(request.PathValue("user_id"), "user_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body administratorWithdrawalBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	account, err := h.deps.Auth.WithdrawAdministrator(request.Context(), authapp.AdministratorWithdrawalRequest{
		Withdrawal:  domain.AdministratorWithdrawal{ActorUserID: actor.UserID, ActorKind: actor.AccountKind, TargetUserID: userID},
		ActorLogin:  actor.UserLogin,
		CurrentCode: body.CurrentCode,
		RemoteIP:    httpx.ClientIP(request),
		UserAgent:   request.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, adminAdministratorJSON{
		UserID: account.UserID, Login: account.Login, PlatformAdmin: account.PlatformAdmin,
	})
}
