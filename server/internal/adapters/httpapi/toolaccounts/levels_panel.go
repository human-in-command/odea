package toolaccounts

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// handleGetUILevelsPanel serves GET /api/v3/ui/model-selection/panel: what each
// cognitive level gives right now and what it gave lately. Its sessions,
// launches and handoffs obey the context filter; the levels and subscriptions
// are the same whatever the filter. project_marks reads the levels and the next
// launch as a launch in that kind of project would.
func (h *Handler) handleGetUILevelsPanel(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rawKind := r.URL.Query().Get("project_marks")
	kind, ok := domain.ParseProjectKind(rawKind)
	if !ok {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Unknown project marks %q.", rawKind),
			"Use project_marks=open, no_supervised or client_zdr, or leave it out.",
			apiv3.FieldProblem{Name: "project_marks", Problem: "must be open, no_supervised or client_zdr"},
		))
		return
	}
	view, err := h.deps.ToolAccounts.GetLevelsPanel(r.Context(), actor, kind)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	visible := func(*int64) bool { return true }
	var unread []apiv3.UnreadPart
	if contextMode != domain.SpaceKeyAll {
		spaces, spacesUnread := h.deps.LoadSessionSpaces(r.Context(), actor.UserID, levelsPanelSessionIDs(view))
		unread = spacesUnread
		visible = func(id *int64) bool { return id == nil || domain.SpaceSetVisible(spaces[*id], contextMode) }
	}
	httpx.WriteJSON(w, http.StatusOK, levelsPanelToJSON(view, visible, unread))
}

func levelsPanelSessionIDs(view toolaccountsapp.LevelsPanelView) []int64 {
	var ids []int64
	for _, s := range view.Sessions {
		ids = append(ids, s.ID)
	}
	for _, l := range view.Launches {
		if l.SessionID != nil {
			ids = append(ids, *l.SessionID)
		}
	}
	for _, h := range view.Handoffs {
		if h.SessionID != nil {
			ids = append(ids, *h.SessionID)
		}
	}
	return ids
}

type levelsPanelJSON struct {
	// The cognitive levels, ascending, as a launch would be arbitrated now.
	Levels []levelsPanelLevelJSON `json:"levels"`
	// The models the machines offer, with the level each serves.
	Models []levelsPanelModelJSON `json:"models"`
	// Choices are the owner's stored per-level model choices (#838).
	Choices []modelSelectionChoiceItemJSON `json:"choices"`
	// Declared models newer than the one a level uses, not turned down.
	NewerModels []levelsPanelNewerModelJSON `json:"newer_models"`
	// The subscriptions, in the order they are picked.
	Accounts   []levelsPanelAccountJSON `json:"accounts"`
	LevelSlots []levelsPanelSlotJSON    `json:"level_slots"`
	// The subscription the next launch goes to when it names no tool, no model and no level and is tied to no project (or to a project of project_marks, when given); null when nothing can be started.
	NextLaunch *levelsPanelNextLaunchJSON `json:"next_launch"`
	Launches   []levelsPanelLaunchJSON    `json:"launches"`
	Handoffs   []levelsPanelHandoffJSON   `json:"handoffs"`
	// The open sessions, with the level of the model each runs.
	Sessions    []levelsPanelSessionJSON `json:"sessions"`
	EvaluatedAt string                   `json:"evaluated_at"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

type levelsPanelSlotJSON struct {
	AccountID int64                  `json:"account_id"`
	QuotaKey  string                 `json:"quota_key"`
	Rank      int                    `json:"rank"`
	Tool      *string                `json:"tool"`
	Model     *string                `json:"model"`
	Effort    *string                `json:"effort"`
	Source    domain.LevelSlotSource `json:"source"`
}

func levelsPanelSlotsJSON(view toolaccountsapp.LevelsPanelView) []levelsPanelSlotJSON {
	out := make([]levelsPanelSlotJSON, 0, len(view.Slots))
	for _, s := range view.Slots {
		item := levelsPanelSlotJSON{AccountID: s.AccountID, QuotaKey: s.QuotaKey, Rank: s.Rank, Source: s.Source}
		if s.Model != "" {
			item.Tool, item.Model, item.Effort = &s.Tool, &s.Model, &s.Effort
		}
		out = append(out, item)
	}
	return out
}

type levelsPanelNewerModelJSON struct {
	Tool     string `json:"tool"`
	Provider string `json:"provider"`
	Rank     int    `json:"rank"`
	// The independent quota of the newer model; "" when its provider has a single one (#2740).
	QuotaKey string `json:"quota_key"`
	// The newer model, and the one the level uses.
	Model string `json:"model"`
	Used  string `json:"used"`
	// The model_id to send to PUT /ui/model-selection/levels to use it.
	ChoiceID string `json:"choice_id"`
	// Machines declaring the newer model, out of those declaring it or the used one.
	Machines      int `json:"machines"`
	MachinesTotal int `json:"machines_total"`
	// All three are null unless the catalog gives a price and a context window for this model.
	PriceInputPerM  *float64 `json:"price_input_per_m"`
	PriceOutputPerM *float64 `json:"price_output_per_m"`
	ContextWindow   *int     `json:"context_window"`
}

func levelsPanelNewerModelsJSON(view toolaccountsapp.LevelsPanelView) []levelsPanelNewerModelJSON {
	out := make([]levelsPanelNewerModelJSON, 0, len(view.NewerModels))
	for _, m := range view.NewerModels {
		item := levelsPanelNewerModelJSON{
			Tool: m.Tool, Provider: m.Provider, Rank: m.Rank, QuotaKey: m.QuotaKey, Model: m.Model, Used: m.Used,
			ChoiceID: m.ChoiceID, Machines: m.Machines, MachinesTotal: m.MachinesTotal,
		}
		if p := m.Price; p != nil {
			item.PriceInputPerM, item.PriceOutputPerM, item.ContextWindow = &p.InputPerM, &p.OutputPerM, &p.ContextWindow
		}
		out = append(out, item)
	}
	return out
}

// handlePostUIHiddenNewerModel serves POST /api/v3/ui/model-selection/hidden-newer-models:
// the owner keeps the current model of a level over that newer one.
func (h *Handler) handlePostUIHiddenNewerModel(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body hiddenNewerModelBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	err := h.deps.ToolAccounts.HideNewerModel(r.Context(), actor, domain.HiddenNewerModel{
		Tool: body.Tool, Provider: body.Provider, Rank: body.Rank, Model: body.Model,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type levelsPanelLevelJSON struct {
	Rank   int                    `json:"rank"`
	Slug   string                 `json:"slug"`
	Chosen *levelsPanelChoiceJSON `json:"chosen"`
	// best_quota, fallback, saturated_best_quota, or empty when nothing can serve the level.
	Reason     string                     `json:"reason"`
	Candidates []levelsPanelCandidateJSON `json:"candidates"`
}

type levelsPanelChoiceJSON struct {
	Tool      string `json:"tool"`
	Model     string `json:"model"`
	Effort    string `json:"effort"`
	Provider  string `json:"provider"`
	AccountID int64  `json:"account_id,omitempty"`
	Rank      int    `json:"rank"`
	QuotaKey  string `json:"quota_key"`
}

type levelsPanelCandidateJSON struct {
	QuotaKey     string             `json:"quota_key"`
	Sublimit     string             `json:"sublimit"`
	Tool         string             `json:"tool"`
	Model        string             `json:"model"`
	Effort       string             `json:"effort"`
	Provider     string             `json:"provider"`
	AccountID    int64              `json:"account_id,omitempty"`
	BillingTier  domain.BillingTier `json:"billing_tier"`
	Selected     bool               `json:"selected"`
	Eligible     bool               `json:"eligible"`
	Saturated    bool               `json:"saturated"`
	Overridden   bool               `json:"overridden"`
	Reason       string             `json:"reason"`
	Filling      *float64           `json:"filling"`
	Pace         *float64           `json:"pace"`
	RetryAt      *string            `json:"retry_at"`
	RetryAttempt int                `json:"retry_attempt"`
	RetryReason  *string            `json:"retry_reason"`
}

type levelsPanelAccountJSON struct {
	// The subscription's tool account ID.
	ID          int64                  `json:"id"`
	Provider    string                 `json:"provider"`
	Label       string                 `json:"label"`
	Order       *int                   `json:"order"`
	State       domain.ToolAccountMode `json:"state"`
	BillingTier domain.BillingTier     `json:"billing_tier"`
	// How full its fullest window is, 0 to 100; null without a reading.
	Filling *float64 `json:"filling"`
	// Credit left to spend relative to time left before reset on its longest window (1 = on pace, >1 = room to spend, <1 = going too fast); null without a reading.
	Pace     *float64 `json:"pace"`
	Trend24h *float64 `json:"trend_24h"`
	// Filling over the last 7 days, oldest first; null where nothing was measured.
	History      []*float64 `json:"history"`
	Used         *float64   `json:"used"`
	ResetsAt     *string    `json:"resets_at"`
	RetryAt      *string    `json:"retry_at"`
	RetryAttempt int        `json:"retry_attempt"`
	RetryReason  *string    `json:"retry_reason"`

	Properties domain.SubscriptionProperties `json:"properties"`
}

type levelsPanelLaunchJSON struct {
	ID   int64  `json:"id"`
	At   string `json:"at"`
	Name string `json:"name"`
	// Empty when a model was imposed.
	Level domain.CognitiveLevel `json:"level"`
	// Cognitive level explicitly requested when this session was spawned.
	RequestedLevel string `json:"requested_level"`
	Model          string `json:"model"`
	Effort         string `json:"effort"`
	Fallback       bool   `json:"fallback"`
	ThreadID       *int64 `json:"thread_id"`
	SessionID      *int64 `json:"session_id"`
}

type levelsPanelModelEffortJSON struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type levelsPanelHandoffJSON struct {
	ID        int64                      `json:"id"`
	At        string                     `json:"at"`
	Name      string                     `json:"name"`
	Trigger   domain.HandoffTrigger      `json:"trigger"`
	From      levelsPanelModelEffortJSON `json:"from"`
	To        levelsPanelModelEffortJSON `json:"to"`
	ThreadID  *int64                     `json:"thread_id"`
	SessionID *int64                     `json:"session_id"`
}

type levelsPanelSessionJSON struct {
	ID     int64                  `json:"id"`
	Code   string                 `json:"code"`
	Name   string                 `json:"name"`
	Model  string                 `json:"model"`
	Effort string                 `json:"effort"`
	Level  *domain.CognitiveLevel `json:"level"`
	// Cognitive level explicitly requested when this session was spawned.
	RequestedLevel *string `json:"requested_level"`
}

type levelsPanelModelJSON struct {
	Provider string `json:"provider"`
	Tool     string `json:"tool"`
	// The identifier of PUT /ui/model-selection/levels.
	Model  string `json:"model"`
	Effort string `json:"effort"`
	// 0: it only runs when named.
	Rank int `json:"rank"`
	// The level the grid gives it; 0 when it gives none.
	DefaultRank int `json:"default_rank"`
	// The inclusive highest level served by an up_to range; 0 when there is none.
	UpToRank int `json:"up_to_rank"`
	// The levels the model serves under the owner's per-level choices (#838).
	ServesRanks []int `json:"serves_ranks"`
	// At its level, the one its subscription gives now.
	Current  bool   `json:"current"`
	QuotaKey string `json:"quota_key"`
}

type levelsPanelNextLaunchJSON struct {
	Level     domain.CognitiveLevel `json:"level"`
	Provider  string                `json:"provider"`
	AccountID int64                 `json:"account_id,omitempty"`
	QuotaKey  string                `json:"quota_key"`
}

func levelsPanelLevelsJSON(view toolaccountsapp.LevelsPanelView) []levelsPanelLevelJSON {
	levels := make([]levelsPanelLevelJSON, 0, len(view.Levels))
	for _, lv := range view.Levels {
		var chosen *levelsPanelChoiceJSON
		if c := lv.Chosen; c != nil {
			chosen = &levelsPanelChoiceJSON{
				Tool:      c.Tool,
				Model:     c.Model,
				Effort:    c.Effort,
				Provider:  c.Provider,
				AccountID: c.AccountID,
				Rank:      c.Rank,
				QuotaKey:  c.QuotaKey,
			}
		}
		candidates := make([]levelsPanelCandidateJSON, 0, len(lv.Candidates))
		for _, c := range lv.Candidates {
			candidates = append(candidates, levelsPanelCandidateJSON{
				QuotaKey:     c.QuotaKey,
				Sublimit:     c.Sublimit,
				Tool:         c.Tool,
				Model:        c.ModelID,
				Effort:       c.Effort,
				Provider:     c.Provider,
				AccountID:    c.ToolAccountID,
				BillingTier:  c.BillingTier,
				Selected:     c.Selected,
				Eligible:     c.Eligible,
				Saturated:    c.Saturated,
				Overridden:   c.Overridden,
				Reason:       c.Reason,
				Filling:      c.Filling,
				Pace:         c.Pace,
				RetryAt:      httpx.NullableTimeStr(c.RetryAt),
				RetryAttempt: c.RetryAttempt,
				RetryReason:  httpx.NullableStrPtr(c.RetryReason),
			})
		}
		levels = append(levels, levelsPanelLevelJSON{
			Rank:       lv.Rank,
			Slug:       domain.LevelRoles[lv.Rank],
			Chosen:     chosen,
			Reason:     lv.Reason,
			Candidates: candidates,
		})
	}
	return levels
}

func levelsPanelAccountsJSON(view toolaccountsapp.LevelsPanelView) []levelsPanelAccountJSON {
	accounts := make([]levelsPanelAccountJSON, 0, len(view.Accounts))
	for _, a := range view.Accounts {
		var order *int
		if a.Order > 0 {
			v := a.Order
			order = &v
		}
		accounts = append(accounts, levelsPanelAccountJSON{
			ID:           a.ID,
			Provider:     a.Provider,
			Label:        a.Label,
			Order:        order,
			State:        domain.ToolAccountMode(a.State),
			Properties:   a.Properties,
			BillingTier:  a.BillingTier,
			Filling:      a.Filling,
			Pace:         a.Pace,
			Trend24h:     a.Trend24h,
			History:      a.History,
			Used:         a.Used,
			ResetsAt:     httpx.NullableTimeStr(a.ResetsAt),
			RetryAt:      httpx.NullableTimeStr(a.RetryAt),
			RetryAttempt: a.RetryAttempt,
			RetryReason:  httpx.NullableStrPtr(a.RetryReason),
		})
	}
	return accounts
}

func levelsPanelLaunchesJSON(view toolaccountsapp.LevelsPanelView, visible func(sessionID *int64) bool) []levelsPanelLaunchJSON {
	launches := make([]levelsPanelLaunchJSON, 0, len(view.Launches))
	for _, l := range view.Launches {
		if !visible(l.SessionID) {
			continue
		}
		launches = append(launches, levelsPanelLaunchJSON{
			ID:             l.ActionID,
			At:             l.At.UTC().Format(time.RFC3339Nano),
			Name:           l.Name,
			Level:          domain.CognitiveLevel(l.Level),
			RequestedLevel: l.RequestedLevel,
			Model:          l.Model,
			Effort:         l.Effort,
			Fallback:       l.Fallback,
			ThreadID:       l.ThreadID,
			SessionID:      l.SessionID,
		})
	}
	return launches
}

func levelsPanelHandoffsJSON(view toolaccountsapp.LevelsPanelView, visible func(sessionID *int64) bool) []levelsPanelHandoffJSON {
	handoffs := make([]levelsPanelHandoffJSON, 0, len(view.Handoffs))
	for _, h := range view.Handoffs {
		if !visible(h.SessionID) {
			continue
		}
		handoffs = append(handoffs, levelsPanelHandoffJSON{
			ID:        h.HandoffID,
			At:        h.At.UTC().Format(time.RFC3339Nano),
			Name:      h.Name,
			Trigger:   domain.HandoffTrigger(h.Trigger),
			From:      levelsPanelModelEffortJSON{Model: h.FromModel, Effort: h.FromEffort},
			To:        levelsPanelModelEffortJSON{Model: h.ToModel, Effort: h.ToEffort},
			ThreadID:  h.ThreadID,
			SessionID: h.SessionID,
		})
	}
	return handoffs
}

func levelsPanelSessionsJSON(view toolaccountsapp.LevelsPanelView, visible func(sessionID *int64) bool) []levelsPanelSessionJSON {
	sessions := make([]levelsPanelSessionJSON, 0, len(view.Sessions))
	for _, s := range view.Sessions {
		if !visible(&s.ID) {
			continue
		}
		levelVal := httpx.ResolvedSessionLevelPtr(s.Tool, &s.Model, s.Effort, view.Choices, view.Overrides)
		var levelPtr *domain.CognitiveLevel
		if levelVal != nil {
			lvl := domain.CognitiveLevel(*levelVal)
			levelPtr = &lvl
		}
		sessions = append(sessions, levelsPanelSessionJSON{
			ID:             s.ID,
			Code:           s.Code,
			Name:           s.Name,
			Model:          s.Model,
			Effort:         s.Effort,
			Level:          levelPtr,
			RequestedLevel: httpx.NullableStrPtr(s.RequestedLevel),
		})
	}
	return sessions
}

func levelsPanelModelsJSON(view toolaccountsapp.LevelsPanelView) []levelsPanelModelJSON {
	models := make([]levelsPanelModelJSON, 0, len(view.Models))
	for _, m := range view.Models {
		models = append(models, levelsPanelModelJSON{
			Provider:    m.Provider,
			Tool:        m.Tool,
			Model:       m.Model,
			Effort:      m.Effort,
			Rank:        m.Rank,
			DefaultRank: m.DefaultRank,
			UpToRank:    m.UpToRank,
			ServesRanks: m.ServesRanks,
			Current:     m.Current,
			QuotaKey:    m.QuotaKey,
		})
	}
	return models
}

func levelsPanelToJSON(view toolaccountsapp.LevelsPanelView, visible func(sessionID *int64) bool, unread []apiv3.UnreadPart) levelsPanelJSON {
	var nextLaunch *levelsPanelNextLaunchJSON
	if n := view.NextLaunch; n != nil {
		nextLaunch = &levelsPanelNextLaunchJSON{
			Level:     domain.CognitiveLevel(n.Level),
			Provider:  n.Provider,
			AccountID: n.AccountID,
			QuotaKey:  n.QuotaKey,
		}
	}

	return levelsPanelJSON{
		Levels:      levelsPanelLevelsJSON(view),
		Models:      levelsPanelModelsJSON(view),
		Choices:     choiceItemsJSON(view.Choices),
		NewerModels: levelsPanelNewerModelsJSON(view),
		Accounts:    levelsPanelAccountsJSON(view),
		LevelSlots:  levelsPanelSlotsJSON(view),
		NextLaunch:  nextLaunch,
		Launches:    levelsPanelLaunchesJSON(view, visible),
		Handoffs:    levelsPanelHandoffsJSON(view, visible),
		Sessions:    levelsPanelSessionsJSON(view, visible),
		EvaluatedAt: view.EvaluatedAt.UTC().Format(time.RFC3339Nano),
		Unread:      unread,
	}
}
