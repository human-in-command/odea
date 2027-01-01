package ui

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) requireToolAccountUI(w http.ResponseWriter, r *http.Request) (domain.Actor, int64, bool) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, 0, false
	}
	accountID, err := httpx.ParsePositiveID(r.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return domain.Actor{}, 0, false
	}
	return actor, accountID, true
}

func (h *Handler) handleUIAttachToolAccount(w http.ResponseWriter, r *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(w, r)
	if !ok {
		return
	}
	var body attachBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.AttachToolAccount(r.Context(), actor, accountID, body.To)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, AttachToolAccountResponse{
		OK:            true,
		Attached:      true,
		Machine:       res.Machine,
		ToolAccountID: res.TargetAccountID,
		AccountID:     res.AccountID,
		AttachedTo:    res.TargetAccountID,
	})
}

func (h *Handler) handleUIDetachToolAccount(w http.ResponseWriter, r *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(w, r)
	if !ok {
		return
	}
	var body detachBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	mach, err := h.deps.UI.DetachToolAccount(r.Context(), actor, accountID, body.Machine)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, DetachToolAccountResponse{
		OK:        true,
		AccountID: accountID,
		Machine:   mach,
		Detached:  true,
	})
}

func (h *Handler) handleUISetToolAccountMode(resp http.ResponseWriter, req *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(resp, req)
	if !ok {
		return
	}
	var body subscriptionModeBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(resp, req) {
		return
	}
	if err := h.deps.UI.SetToolAccountMode(req.Context(), actor, accountID, body.Mode); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	h.WakeOwnerDeliveries(req.Context(), actor.UserID)
	httpx.WriteJSON(resp, http.StatusOK, setModeResponse{AccountID: accountID, Mode: body.Mode})
}

func (h *Handler) handleUISetToolAccountPreferredTool(w http.ResponseWriter, r *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(w, r)
	if !ok {
		return
	}
	var body setToolAccountPreferredToolBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rawTool := strings.TrimSpace(body.PreferredTool)
	if !h.EnsureUIService(w, r) {
		return
	}
	normTool, err := h.deps.UI.SetToolAccountPreferredTool(r.Context(), actor, accountID, rawTool)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, SetPreferredToolResponse{
		AccountID:     accountID,
		PreferredTool: httpx.NullableStrPtr(normTool),
	})
}

func (h *Handler) handleUISetToolAccountPromptCacheTTL(resp http.ResponseWriter, req *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(resp, req)
	if !ok {
		return
	}
	var body promptCacheTTLBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(resp, req) {
		return
	}
	rawTTL := ""
	if body.PromptCacheTTL != nil {
		rawTTL = strings.TrimSpace(*body.PromptCacheTTL)
	}
	ttl, err := h.deps.UI.SetToolAccountPromptCacheTTL(req.Context(), actor, accountID, rawTTL)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, setPromptCacheTTLResponse{
		AccountID:      accountID,
		PromptCacheTTL: httpx.PromptCacheChoicePtr(ttl),
	})
}

func (h *Handler) handleUISetToolAccountKeyTerms(resp http.ResponseWriter, req *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(resp, req)
	if !ok {
		return
	}
	var body keyTermsBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(resp, req) {
		return
	}
	var terms domain.KeyTerms
	if body.UnusedCredit != nil {
		terms.UnusedCredit = *body.UnusedCredit
	}
	if body.AtZero != nil {
		terms.AtZero = *body.AtZero
	}
	if ref := domain.CheckSentCreditAmount(body.CreditPerMonthUSD.Ptr()); ref != nil {
		httpx.WriteError(resp, req, h.deps.Logger, ref)
		return
	}
	if body.CreditPerMonthUSD.IsSet() {
		terms.CreditPerMonthUSD = new(float64)
		if amount := body.CreditPerMonthUSD.Ptr(); amount != nil {
			*terms.CreditPerMonthUSD = *amount
		}
	}
	if body.CreditRenewsOn.IsSet() {
		terms.CreditRenewsOn = new(string)
		if date := body.CreditRenewsOn.Ptr(); date != nil {
			*terms.CreditRenewsOn = *date
		}
	}
	if err := h.deps.UI.SetToolAccountKeyTerms(req.Context(), actor, accountID, terms); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, setKeyTermsResponse{
		AccountID:    accountID,
		UnusedCredit: body.UnusedCredit,
		AtZero:       body.AtZero,
	})
}

func (h *Handler) handleUISetToolAccountBillingTier(w http.ResponseWriter, r *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSONKeys(w, r, &raw, httpx.DefaultMaxJSONBytes, "billing_tier_override"); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rawVal, hasKey := raw["billing_tier_override"]
	if !hasKey {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"billing_tier_override is required.",
			"Send {\"billing_tier_override\": \"free\"} or {\"billing_tier_override\": \"paid\"}.",
		))
		return
	}
	var s string
	if err := json.Unmarshal(rawVal, &s); err != nil || strings.TrimSpace(s) == "" {
		// A null or empty override used to restore automatic detection; the strict
		// 2-state choice replaces it.
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"billing_tier_override must be \"free\" or \"paid\".",
			"Send {\"billing_tier_override\": \"free\"} or {\"billing_tier_override\": \"paid\"}.",
		))
		return
	}
	nextOverride := domain.BillingTier(strings.ToLower(strings.TrimSpace(s)))
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.SetToolAccountBillingTier(r.Context(), actor, accountID, nextOverride)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, SetBillingTierResponse{
		AccountID:             res.AccountID,
		BillingTier:           res.EffectiveTier,
		DetectedBillingTier:   res.DetectedTier,
		BillingTierOverride:   httpx.SessionBillingTierPtr(res.Override),
		EffectiveBillingTier:  res.EffectiveTier,
		BillingTierOverrideAt: httpx.NullableTimeStr(res.OverrideAt),
	})
}

func (h *Handler) handleUIEndToolAccount(writer http.ResponseWriter, req *http.Request) {
	actor, accountID, ok := h.requireToolAccountUI(writer, req)
	if !ok {
		return
	}
	if !h.EnsureUIService(writer, req) {
		return
	}
	res, err := h.deps.UI.EndToolAccount(req.Context(), actor, accountID)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, endToolAccountResponse{
		AccountID: res.AccountID,
		Ended:     true,
		EndedAt:   res.EndedAt.UTC().Format(time.RFC3339Nano),
	})
}
