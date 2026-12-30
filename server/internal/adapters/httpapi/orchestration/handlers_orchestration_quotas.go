package orchestration

import (
	"cmp"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type connectorQuotasResponseJSON struct {
	Quotas []apiv3.QuotaWindow `json:"quotas"`
	Items  []apiv3.QuotaWindow `json:"items"`
}

func (h *Handler) handlePutConnectorQuotas(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body quotasBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]orchestrationapp.QuotaItemInput, 0, len(body.Quotas))
	for _, q := range body.Quotas {
		win := strings.TrimSpace(q.WindowName)
		if win == "" {
			win = strings.TrimSpace(q.Window)
		}
		resetsAt, err := parseOptionalTimestamp(q.ResetsAt, "resets_at")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		measuredAt, err := parseOptionalTimestamp(q.MeasuredAt, "measured_at")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		items = append(items, orchestrationapp.QuotaItemInput{
			Provider:     q.Provider,
			AccountKey:   q.AccountKey,
			AccountLabel: q.AccountLabel,
			Scope:        q.Scope,
			WindowName:   win,
			Utilization:  q.Utilization,
			ResetsAt:     resetsAt,
			MeasuredAt:   measuredAt,
			Source:       q.Source,
			Reliability:  q.Reliability,
		})
	}
	saved, err := h.deps.Orchestration.UpsertConnectorQuotas(r.Context(), actor, items)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := make([]apiv3.QuotaWindow, 0, len(saved))
	for _, qw := range saved {
		out = append(out, QuotaWindowToJSON(qw))
	}
	httpx.WriteJSON(w, http.StatusOK, connectorQuotasResponseJSON{Quotas: out, Items: out})
}

func (h *Handler) handlePostConnectorOutOfCredit(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body outOfCreditBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rawReset := strings.TrimSpace(body.ResetsAt)
	if rawReset == "" {
		rawReset = strings.TrimSpace(body.ResumesAt)
	}
	resetsAt, err := parseOptionalTimestamp(rawReset, "resets_at")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Orchestration.ReportOutOfCredit(r.Context(), actor, orchestrationapp.OutOfCreditInput{
		Provider:  body.Provider,
		Tool:      body.Tool,
		Scope:     body.Scope,
		Window:    body.Window,
		SessionID: body.SessionID,
		ResetsAt:  resetsAt,
		Detail:    body.Detail,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.OutOfCreditResponse{
		Recorded:         res.Recorded,
		Provider:         res.Provider,
		Scope:            res.Scope,
		Window:           res.Window,
		SessionID:        res.SessionID,
		AutoSwitch:       res.AutoSwitchEnabled,
		FailoverEligible: res.FailoverEligible,
	})
}

func (h *Handler) handlePostConnectorTurnFailure(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body turnFailureBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Orchestration.RecordTurnCredential(r.Context(), actor, orchestrationapp.TurnCredentialReport{
		SessionKey: body.SessionKey, Fingerprint: body.CredentialFingerprint, Failure: cmp.Or(body.Kind, string(apiv3.TurnFailureOther)),
	}); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Orchestration.ReportTurnFailure(r.Context(), actor, orchestrationapp.TurnFailureInput{
		SessionKey: body.SessionKey, Cause: body.Cause, Kind: body.Kind, SignIn: body.SignIn, FirstTurn: body.FirstTurn, GaveUp: body.GaveUp,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.TurnFailureResponse{Said: res.Said, Wait: res.Wait})
}

// handlePostConnectorTurnSuccess: a turn really succeeded — the only report
// that clears a 'turn' failure state on the session.
func (h *Handler) handlePostConnectorTurnSuccess(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body turnSuccessBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Orchestration.RecordTurnCredential(r.Context(), actor, orchestrationapp.TurnCredentialReport{
		SessionKey: body.SessionKey, Fingerprint: body.CredentialFingerprint,
	}); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Orchestration.ReportTurnSuccess(r.Context(), actor, body.SessionKey); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.TurnSuccessResponse{OK: true})
}

type modelSelectionCandidateJSON struct {
	Tool        string   `json:"tool"`
	ModelID     string   `json:"model_id"`
	Provider    string   `json:"provider"`
	AccountID   int64    `json:"account_id,omitempty"`
	Rank        int      `json:"rank"`
	DefaultRank int      `json:"default_rank"`
	ServesRanks []int    `json:"serves_ranks"`
	Filling     *float64 `json:"filling"`
	Saturated   bool     `json:"saturated"`
	Selected    bool     `json:"selected"`
	Eligible    bool     `json:"eligible"`
	Overridden  bool     `json:"overridden"`
	Reason      string   `json:"reason"`
}

type modelSelectionChoiceJSON struct {
	Model     string   `json:"model"`
	Effort    string   `json:"effort"`
	Tool      string   `json:"tool"`
	Provider  string   `json:"provider"`
	AccountID int64    `json:"account_id,omitempty"`
	Rank      int      `json:"rank"`
	Filling   *float64 `json:"filling"`
}

type modelSelectionFallbackJSON struct {
	Model       string                `json:"model"`
	Effort      string                `json:"effort"`
	Tool        string                `json:"tool"`
	ToolAccount string                `json:"tool_account"`
	Provider    string                `json:"provider"`
	AccountID   int64                 `json:"account_id,omitempty"`
	Rank        int                   `json:"rank"`
	Slug        string                `json:"slug"`
	Role        domain.CognitiveLevel `json:"role"`
	Filling     *float64              `json:"filling"`
}

type modelSelectionLevelEntryJSON struct {
	Rank        int                           `json:"rank"`
	Slug        string                        `json:"slug"`
	Role        domain.CognitiveLevel         `json:"role"`
	Saturated   bool                          `json:"saturated"`
	Explanation string                        `json:"explanation"`
	Candidates  []modelSelectionCandidateJSON `json:"candidates"`
	Model       *string                       `json:"model,omitempty"`
	Effort      *string                       `json:"effort,omitempty"`
	Tool        *string                       `json:"tool,omitempty"`
	ToolAccount *string                       `json:"tool_account,omitempty"`
	// Filling is present (possibly null) only when a choice exists: the
	// raw form keeps a nil reading as an explicit JSON null.
	Filling  httpx.OptionalNull[float64] `json:"filling,omitzero"`
	Choice   *modelSelectionChoiceJSON   `json:"choice,omitempty"`
	Fallback *modelSelectionFallbackJSON `json:"fallback,omitempty"`
}

func renderModelSelectionLevelEntry(lv orchestrationapp.ModelSelectionLevelView) modelSelectionLevelEntryJSON {
	candidates := make([]modelSelectionCandidateJSON, 0, len(lv.Candidates))
	for _, c := range lv.Candidates {
		candidates = append(candidates, modelSelectionCandidateJSON{
			Tool:        c.Tool,
			ModelID:     c.ModelID,
			Provider:    c.Provider,
			AccountID:   c.ToolAccountID,
			Rank:        c.Rank,
			DefaultRank: c.DefaultRank,
			ServesRanks: c.ServesRanks,
			Filling:     c.Filling,
			Saturated:   c.Saturated,
			Selected:    c.Selected,
			Eligible:    c.Eligible,
			Overridden:  c.Overridden,
			Reason:      c.Reason,
		})
	}
	entry := modelSelectionLevelEntryJSON{
		Rank:        lv.Rank,
		Slug:        lv.Slug,
		Role:        domain.CognitiveLevel(lv.Role),
		Saturated:   lv.Saturated,
		Explanation: lv.Explanation,
		Candidates:  candidates,
	}
	if lv.Choice != nil {
		model := lv.Choice.Model.LevelID()
		effort := lv.Choice.Model.Effort
		tool := lv.Choice.Model.Tool
		account := lv.Choice.Model.Account
		entry.Model = &model
		entry.Effort = &effort
		entry.Tool = &tool
		entry.ToolAccount = &account
		entry.Filling = httpx.OptPtr(lv.Choice.Filling)
		entry.Choice = &modelSelectionChoiceJSON{
			Model:     model,
			Effort:    effort,
			Tool:      tool,
			Provider:  account,
			AccountID: lv.Choice.Model.ToolAccountID,
			Rank:      lv.Choice.Model.Rank,
			Filling:   lv.Choice.Filling,
		}
	}
	if lv.Fallback != nil {
		fbRole := domain.LevelRoles[domain.LevelOfRank(lv.Fallback.Model.Rank)]
		entry.Fallback = &modelSelectionFallbackJSON{
			Model:       lv.Fallback.Model.LevelID(),
			Effort:      lv.Fallback.Model.Effort,
			Tool:        lv.Fallback.Model.Tool,
			ToolAccount: lv.Fallback.Model.Account,
			Provider:    lv.Fallback.Model.Account,
			AccountID:   lv.Fallback.Model.ToolAccountID,
			Rank:        lv.Fallback.Model.Rank,
			Slug:        fbRole,
			Role:        domain.CognitiveLevel(fbRole),
			Filling:     lv.Fallback.Filling,
		}
	}
	return entry
}

// modelSelectionChoiceItemJSON: a stored choice (#838); ModelID "" is "no model" unless Default.
type modelSelectionChoiceItemJSON struct {
	Tool     string `json:"tool"`
	Provider string `json:"provider"`
	QuotaKey string `json:"quota_key"`
	Rank     int    `json:"rank"`
	ModelID  string `json:"model_id"`
	// True when this quota was restored to Odea's default, over the provider-wide choice (#2740).
	Default bool `json:"default"`
}

func choiceItemsJSON(choices []domain.LevelModelChoice) []modelSelectionChoiceItemJSON {
	items := make([]modelSelectionChoiceItemJSON, 0, len(choices))
	for _, c := range choices {
		items = append(items, modelSelectionChoiceItemJSON{
			Tool:     c.Tool,
			Provider: c.Provider,
			QuotaKey: c.QuotaKey,
			Rank:     c.LevelRank,
			ModelID:  c.ModelID,
			Default:  c.Default,
		})
	}
	return items
}

type modelSelectionViewJSON struct {
	ToolAccounts []ToolAccountViewJSON                   `json:"tool_accounts"`
	Levels       map[string]modelSelectionLevelEntryJSON `json:"levels"`
	// The cognitive levels with their candidates, the same entries as levels.
	Tiers []modelSelectionLevelEntryJSON `json:"tiers"`
	// The owner's per-level model choices (#838); model_id "" means "no model at this level".
	Choices []modelSelectionChoiceItemJSON `json:"choices"`
}

func renderModelSelectionView(view orchestrationapp.ModelSelectionView) modelSelectionViewJSON {
	accounts := make([]ToolAccountViewJSON, 0, len(view.Accounts))
	for _, a := range view.Accounts {
		accounts = append(accounts, ToolAccountViewToJSON(a))
	}
	levels := make(map[string]modelSelectionLevelEntryJSON)
	tiers := make([]modelSelectionLevelEntryJSON, 0, len(view.Levels))
	for _, lv := range view.Levels {
		entry := renderModelSelectionLevelEntry(lv)
		tiers = append(tiers, entry)
		if len(accounts) > 0 {
			levels[strconv.Itoa(lv.Rank)] = entry
		}
	}
	return modelSelectionViewJSON{
		ToolAccounts: accounts,
		Levels:       levels,
		Tiers:        tiers,
		Choices:      choiceItemsJSON(view.Choices),
	}
}

func (h *Handler) handleGetUIModelSelection(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	actor, _ := httpx.ActorFromContext(r.Context())
	view, err := h.deps.Orchestration.GetUIModelSelection(r.Context(), actor)
	timer.Mark("get_model_selection")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, renderModelSelectionView(view))
	timer.Mark("write_json")
}

func (h *Handler) handlePutUIModelSelectionLevels(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body levelChoicesBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	inputs := make([]orchestrationapp.LevelChoiceInput, 0, len(body.Choices))
	for _, c := range body.Choices {
		inputs = append(inputs, orchestrationapp.LevelChoiceInput{
			Tool:     c.Tool,
			Provider: c.Provider,
			QuotaKey: c.QuotaKey,
			Rank:     c.Rank,
			ModelID:  c.ModelID,
		})
	}
	view, err := h.deps.Orchestration.SetUIModelSelectionLevels(r.Context(), actor, inputs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, renderModelSelectionView(view))
}

type listUIToolAccountsResponseJSON struct {
	ToolAccounts []ToolAccountViewJSON `json:"tool_accounts"`
	Items        []ToolAccountViewJSON `json:"items"`
}

func (h *Handler) handleListUIToolAccounts(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := h.deps.Orchestration.ListUIToolAccounts(r.Context(), actor)
	timer.Mark("list_tool_accounts")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]ToolAccountViewJSON, 0, len(list))
	for _, a := range list {
		items = append(items, ToolAccountViewToJSON(a))
	}
	httpx.WriteJSON(w, http.StatusOK, listUIToolAccountsResponseJSON{ToolAccounts: items, Items: items})
	timer.Mark("write_json")
}

type quotaWindowBody struct {
	_           struct{} `api:"name=WindowIn"`
	Scope       string   `json:"scope" api:"null,max=40"`
	Window      string   `json:"window" api:"required,max=40,min=1"`
	WindowName  string   `json:"window_name" api:"hidden"`
	Utilization *float64 `json:"utilization" api:"required,nonnull,max=1000000000.0,min=0.0"`
	ResetsAt    string   `json:"resets_at" api:"null,max=40"`
	StartsAt    string   `json:"starts_at" api:"hidden"`
	Used        *float64 `json:"used" api:"null,max=1000000000000.0,min=0.0"`
	Limit       *float64 `json:"limit" api:"null,max=1000000000000.0,min=0.0"`
}

type connectorToolAccountBody struct {
	_             struct{}          `api:"name=AccountIn"`
	Provider      string            `json:"provider" api:"required,max=40,min=1"`
	ProviderLabel string            `json:"provider_label" api:"null,max=60"`
	Label         string            `json:"label" api:"required,max=100,min=1"`
	Type          string            `json:"type" api:"required,enum=subscription|api"`
	BillingTier   string            `json:"billing_tier" api:"hidden"`
	Tools         []string          `json:"tools" api:"max=20"`
	Identifier    string            `json:"identifier" api:"null,max=200"`
	State         string            `json:"state" api:"null,enum=detected|confirmed|excluded"`
	Plan          string            `json:"plan" api:"null,max=40"`
	Reliability   string            `json:"reliability" api:"null,enum=official|observed|assumed"`
	Error         string            `json:"error" api:"null,max=300"`
	ErrorCode     string            `json:"error_code" api:"type=@quotaReadCode,null"`
	Deferred      bool              `json:"deferred" api:"default=false"`
	Request       bool              `json:"request" api:"default=false"`
	Contract      json.RawMessage   `json:"contract" api:"type=integer,null"`
	Present       json.RawMessage   `json:"present" api:"type=@capabilityMap"`
	Missing       json.RawMessage   `json:"missing" api:"type=@stringMap"`
	MissingCodes  map[string]string `json:"missing_codes" api:"items=@quotaReadCode"`
	Quotas        []quotaWindowBody `json:"quotas" api:"max=20"`
}

func decodeConnectorToolAccount(ta connectorToolAccountBody) (orchestrationapp.ConnectorToolAccountInput, error) {
	item := orchestrationapp.ConnectorToolAccountInput{
		Provider:      ta.Provider,
		ProviderLabel: ta.ProviderLabel,
		Label:         ta.Label,
		Type:          ta.Type,
		BillingTier:   domain.BillingTier(ta.BillingTier),
		Tools:         ta.Tools,
		Identifier:    ta.Identifier,
		State:         ta.State,
		Plan:          ta.Plan,
		Reliability:   ta.Reliability,
		Error:         ta.Error,
		ErrorCode:     ta.ErrorCode,
		Deferred:      ta.Deferred,
		Request:       ta.Request,
		MissingCodes:  ta.MissingCodes,
	}
	for _, pair := range []struct {
		raw json.RawMessage
		dst any
	}{
		{ta.Contract, &item.Contract},
		{ta.Present, &item.Present},
		{ta.Missing, &item.Missing},
	} {
		if len(pair.raw) == 0 {
			continue
		}
		if err := json.Unmarshal(pair.raw, pair.dst); err != nil {
			return orchestrationapp.ConnectorToolAccountInput{}, invalidRawJSONBodyError(err)
		}
	}
	qs := make([]orchestrationapp.ConnectorToolAccountQuotaInput, 0, len(ta.Quotas))
	for _, q := range ta.Quotas {
		win := strings.TrimSpace(q.Window)
		if win == "" {
			win = strings.TrimSpace(q.WindowName)
		}
		resetsAt, err := parseOptionalTimestamp(q.ResetsAt, "resets_at")
		if err != nil {
			return orchestrationapp.ConnectorToolAccountInput{}, err
		}
		startsAt, err := parseOptionalTimestamp(q.StartsAt, "starts_at")
		if err != nil {
			return orchestrationapp.ConnectorToolAccountInput{}, err
		}
		qs = append(qs, orchestrationapp.ConnectorToolAccountQuotaInput{
			Scope: q.Scope, Window: win, Utilization: q.Utilization, ResetsAt: resetsAt, StartsAt: startsAt,
			Used: q.Used, Limit: q.Limit,
		})
	}
	item.Quotas = qs
	return item, nil
}

func (h *Handler) handleConnectorToolAccounts(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body accountsBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]orchestrationapp.ConnectorToolAccountInput, 0, len(body.ToolAccounts))
	for _, ta := range body.ToolAccounts {
		item, err := decodeConnectorToolAccount(ta)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		items = append(items, item)
	}
	saved, err := h.deps.Orchestration.PutConnectorToolAccounts(r.Context(), actor, items)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := make([]apiv3.ToolAccountSaved, 0, len(saved))
	for _, s := range saved {
		qs := make([]apiv3.QuotaWindow, 0, len(s.Quotas))
		for _, qw := range s.Quotas {
			qs = append(qs, QuotaWindowToJSON(qw))
		}
		resp = append(resp, apiv3.ToolAccountSaved{
			ID:         s.ID,
			Provider:   s.Provider,
			Label:      s.Label,
			Quotas:     qs,
			NextReadAt: httpx.NullableTimeStr(s.NextReadAt),
			Error:      httpx.NullableStrPtr(s.Error),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PutToolAccountsResponse{ToolAccounts: resp})
}
