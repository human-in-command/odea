package orchestration

import (
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type LaunchResultJSON struct {
	ID             int64                       `json:"id"`
	State          apiv3.ActionState           `json:"state"`
	Action         apiv3.Action                `json:"action"`
	ActionID       int64                       `json:"action_id"`
	Tool           string                      `json:"tool"`
	Model          string                      `json:"model"`
	Rank           int                         `json:"rank"`
	ThreadID       *int64                      `json:"thread_id,omitempty"`
	BriefMessageID *int64                      `json:"brief_message_id,omitempty"`
	AttachedDocs   []domain.AttachedDocSummary `json:"attached_docs,omitempty"`
	Effort         *string                     `json:"effort,omitempty"`
	LevelFallback  *LevelFallbackJSON          `json:"level_fallback,omitempty"`
	Provider       *string                     `json:"provider,omitempty"`
	AccountLabel   *string                     `json:"account_label,omitempty"`
	TaskContract   *domain.TaskContract        `json:"task_contract,omitempty"`
	// What the data marks say of the thread the session joins.
	Warning *string `json:"warning,omitempty"`
}

// Present when the requested level could not be served.
type LevelFallbackJSON struct {
	Requested string `json:"requested"`
	Obtained  string `json:"obtained"`
	Reason    string `json:"reason"`
	Line      string `json:"line"`
}

type handoffFeedbackJSON struct {
	State      domain.HandoffReturnState `json:"state"`
	ReturnedAt *string                   `json:"returned_at,omitempty"`
	Deadline   *string                   `json:"deadline,omitempty"`
}

type HandoffJSON struct {
	ID                 int64                 `json:"id"`
	SessionID          int64                 `json:"session_id"`
	AgentID            int64                 `json:"agent_id"`
	State              domain.HandoffState   `json:"state"`
	RequesterKind      domain.RequesterKind  `json:"requester_kind"`
	RequesterHandle    string                `json:"requester_handle"`
	Reason             *string               `json:"reason"`
	HandoffNote        *string               `json:"handoff_note"`
	ActionID           *int64                `json:"action_id"`
	SuccessorSessionID *int64                `json:"successor_session_id"`
	TriggerKind        domain.HandoffTrigger `json:"trigger_kind"`
	RequestedAt        string                `json:"requested_at"`
	DueAt              *string               `json:"due_at"`
	DepositedAt        *string               `json:"deposited_at"`
	DoneAt             *string               `json:"done_at"`
	AbandonedAt        *string               `json:"abandoned_at"`
	SeenAt             *string               `json:"seen_at"`
	Feedback           *handoffFeedbackJSON  `json:"feedback,omitempty"`
}

// installationAccountStatusPtr converts an installation account status string to a typed pointer,
// returning nil for empty values.
func installationAccountStatusPtr(s string) *apiv3.InstallationAccountStatus {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	status := apiv3.InstallationAccountStatus(s)
	return &status
}

type toolAccountScopeJSON struct {
	Filling   *float64 `json:"filling"`
	Saturated bool     `json:"saturated"`
}

type ToolAccountViewJSON struct {
	ID                    int64                           `json:"id"`
	Provider              string                          `json:"provider"`
	Label                 string                          `json:"label"`
	Type                  string                          `json:"type"`
	BillingTier           domain.BillingTier              `json:"billing_tier"`
	DetectedBillingTier   domain.BillingTier              `json:"detected_billing_tier"`
	BillingTierOverride   *domain.BillingTier             `json:"billing_tier_override"`
	EffectiveBillingTier  domain.BillingTier              `json:"effective_billing_tier"`
	BillingTierOverrideAt *string                         `json:"billing_tier_override_at"`
	PreferredTool         *string                         `json:"preferred_tool"`
	Key                   string                          `json:"key"`
	ManualOnly            bool                            `json:"manual_only"`
	Suspended             bool                            `json:"suspended"`
	AutoPick              bool                            `json:"auto_pick"`
	Filling               *float64                        `json:"filling"`
	Saturated             bool                            `json:"saturated"`
	ActiveSessions        int                             `json:"active_sessions"`
	IdleSessions          int                             `json:"idle_sessions"`
	Scopes                map[string]toolAccountScopeJSON `json:"scopes"`
	State                 domain.AccountCreditState       `json:"state"`
	Windows               []apiv3.QuotaWindow             `json:"windows"`
	Quotas                []apiv3.QuotaWindow             `json:"quotas"`
	Installations         []apiv3.Installation            `json:"installations"`
}

func rawJSONValue(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	var probe any
	if err := json.Unmarshal(b, &probe); err != nil {
		return nil
	}
	return json.RawMessage(b)
}

func decodeJSONObjectMap(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

func rawMapString(m map[string]json.RawMessage, key string) string {
	var s string
	if raw, ok := m[key]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func rawMapFloat64(m map[string]json.RawMessage, key string) (float64, bool) {
	var f float64
	if raw, ok := m[key]; ok && json.Unmarshal(raw, &f) == nil {
		return f, true
	}
	return 0, false
}

func rawMapBool(m map[string]json.RawMessage, key string) bool {
	var b bool
	if raw, ok := m[key]; ok {
		_ = json.Unmarshal(raw, &b)
	}
	return b
}

func setRawMapString(m map[string]json.RawMessage, key, value string) {
	b, _ := json.Marshal(value)
	m[key] = b
}

// copyLaunchAccountMeta copies provider and account_label from an action's
// parameters to the top-level launch response when present.
func copyLaunchAccountMeta(out *LaunchResultJSON, actObj *apiv3.Action) {
	if out == nil || actObj == nil {
		return
	}
	params, ok := decodeJSONObjectMap(actObj.Parameters)
	if !ok {
		return
	}
	if p := rawMapString(params, "provider"); strings.TrimSpace(p) != "" {
		provider := strings.TrimSpace(p)
		out.Provider = &provider
	}
	if l := rawMapString(params, "account_label"); strings.TrimSpace(l) != "" {
		label := strings.TrimSpace(l)
		out.AccountLabel = &label
	}
}

func LaunchResultToJSON(res orchestrationapp.LaunchSessionResult) LaunchResultJSON {
	actObj := ActionToJSON(res.Action)
	if res.ThreadID > 0 {
		tid := res.ThreadID
		actObj.ThreadID = &tid
	}
	if res.BriefMessageID != nil {
		actObj.BriefMessageID = res.BriefMessageID
	}
	if res.ChosenTool != "" {
		tool := res.ChosenTool
		actObj.Tool = &tool
	}
	if len(res.AttachedDocs) > 0 {
		actObj.AttachedDocs = res.AttachedDocs
	}
	if res.TaskContract != nil {
		actObj.TaskContract = res.TaskContract
	}
	out := LaunchResultJSON{
		ID:       res.Action.ID,
		State:    domain.ActionState(res.Action.State),
		Action:   actObj,
		ActionID: res.Action.ID,
		Tool:     res.ChosenTool,
		Model:    res.ChosenModel,
		Rank:     res.Rank,
	}
	if res.ThreadID > 0 {
		tid := res.ThreadID
		out.ThreadID = &tid
	}
	if res.BriefMessageID != nil {
		out.BriefMessageID = res.BriefMessageID
	}
	if len(res.AttachedDocs) > 0 {
		out.AttachedDocs = res.AttachedDocs
	}
	if res.ChosenEffort != "" {
		effort := res.ChosenEffort
		out.Effort = &effort
	}
	if res.LevelFallback != nil {
		fb := LevelFallbackToJSON(res.LevelFallback)
		out.LevelFallback = &fb
	}
	copyLaunchAccountMeta(&out, &actObj)
	if res.TaskContract != nil {
		out.TaskContract = res.TaskContract
	}
	if res.Warning != "" {
		warning := res.Warning
		out.Warning = &warning
	}
	return out
}

func LevelFallbackToJSON(f *domain.LevelFallback) LevelFallbackJSON {
	return LevelFallbackJSON{
		Requested: f.Requested,
		Obtained:  f.Obtained,
		Reason:    f.Reason,
		Line:      f.Line(),
	}
}

func ActionToJSON(a domain.Action) apiv3.Action {
	out := apiv3.Action{
		ID:                   a.ID,
		Type:                 a.Type,
		TargetSessionID:      a.TargetSessionID,
		TargetInstallationID: a.TargetInstallationID,
		TargetToolAccountID:  a.TargetToolAccountID,
		RequesterKind:        a.RequesterKind,
		RequesterHandle:      a.RequesterHandle,
		OriginThreadID:       a.OriginThreadID,
		Depth:                a.Depth,
		State:                apiv3.ActionState(a.State),
		Parameters:           rawJSONValue(a.Parameters),
		Result:               rawJSONValue(a.Result),
		RequestedAt:          a.RequestedAt.UTC().Format(time.RFC3339Nano),
		FinishedAt:           httpx.NullableTimeStr(a.FinishedAt),
	}
	if a.OriginThreadID != nil {
		out.ThreadID = a.OriginThreadID
	}
	return out
}

func HandoffToJSON(h domain.Handoff, ret ...*domain.HandoffReturnStatus) HandoffJSON {
	out := HandoffJSON{
		ID:                 h.ID,
		SessionID:          h.SessionID,
		AgentID:            h.AgentID,
		State:              domain.HandoffState(h.State),
		RequesterKind:      h.RequesterKind,
		RequesterHandle:    h.RequesterHandle,
		Reason:             httpx.NullableStrPtr(h.Reason),
		HandoffNote:        httpx.NullableStrPtr(h.HandoffNote),
		ActionID:           h.ActionID,
		SuccessorSessionID: h.SuccessorSessionID,
		TriggerKind:        domain.HandoffTrigger(h.TriggerKind),
		RequestedAt:        h.RequestedAt.UTC().Format(time.RFC3339Nano),
		DueAt:              httpx.NullableTimeStr(h.DueAt),
		DepositedAt:        httpx.NullableTimeStr(h.DepositedAt),
		DoneAt:             httpx.NullableTimeStr(h.DoneAt),
		AbandonedAt:        httpx.NullableTimeStr(h.AbandonedAt),
		SeenAt:             httpx.NullableTimeStr(h.SeenAt),
	}
	if len(ret) > 0 && ret[0] != nil {
		fb := handoffFeedbackJSON{
			State: domain.HandoffReturnState(ret[0].State),
		}
		if ret[0].ReturnedAt != nil {
			returned := ret[0].ReturnedAt.UTC().Format(time.RFC3339Nano)
			fb.ReturnedAt = &returned
		}
		if ret[0].Deadline != nil {
			deadline := ret[0].Deadline.UTC().Format(time.RFC3339Nano)
			fb.Deadline = &deadline
		}
		out.Feedback = &fb
	}
	return out
}

func InstallationToJSON(inst domain.Installation) apiv3.Installation {
	out := apiv3.Installation{
		ID:               inst.ID,
		MachineID:        inst.MachineID,
		Machine:          inst.MachineName,
		Tool:             inst.Tool,
		Version:          httpx.NullableStrPtr(inst.Version),
		ToolAccountID:    inst.ToolAccountID,
		Capabilities:     rawJSONValue(inst.Capabilities),
		MeasuredAt:       httpx.NullableTimeStr(inst.MeasuredAt),
		TestedMinVersion: httpx.NullableStrPtr(inst.TestedMinVersion),
		TestedMaxVersion: httpx.NullableStrPtr(inst.TestedMaxVersion),
		CompatStatus:     apiv3.CompatStatus(inst.CompatStatus),
	}
	if len(inst.Accounts) > 0 {
		accs := make([]apiv3.InstallationAccount, 0, len(inst.Accounts))
		for _, ia := range inst.Accounts {
			accs = append(accs, apiv3.InstallationAccount{
				ToolAccountID:  ia.ToolAccountID,
				Models:         rawJSONValue(ia.Models),
				MaxSlots:       ia.MaxSlots,
				AvailableSlots: ia.AvailableSlots,
				Available:      ia.Available,
				Status:         installationAccountStatusPtr(ia.Status),
				Warm:           ia.Warm,
				MeasuredAt:     httpx.NullableTimeStr(ia.MeasuredAt),
			})
		}
		out.Accounts = &accs
	}
	return out
}

func QuotaWindowToJSON(q domain.QuotaWindow) apiv3.QuotaWindow {
	return apiv3.QuotaWindow{
		ID:            q.ID,
		ToolAccountID: q.ToolAccountID,
		Scope:         q.Scope,
		Window:        q.WindowName,
		WindowName:    q.WindowName,
		Utilization:   q.Utilization,
		ResetsAt:      httpx.NullableTimeStr(q.ResetsAt),
		MeasuredAt:    q.MeasuredAt.UTC().Format(time.RFC3339Nano),
		Source:        q.Source,
		Reliability:   apiv3.QuotaReliability(q.Reliability),
		Machine:       httpx.NullableStrPtr(q.Machine),
	}
}

func invalidRawJSONBodyError(err error) error {
	return domain.InvalidInput(
		apiv3.CodeInvalidField,
		"Request body is not valid JSON.",
		"Send a valid JSON object matching the API contract.",
	).WithCause(err)
}

func ToolAccountViewToJSON(v orchestrationapp.ToolAccountView) ToolAccountViewJSON {
	quotas := make([]apiv3.QuotaWindow, 0, len(v.Quotas))
	for _, q := range v.Quotas {
		quotas = append(quotas, QuotaWindowToJSON(q))
	}
	insts := make([]apiv3.Installation, 0, len(v.Installations))
	for _, inst := range v.Installations {
		insts = append(insts, InstallationToJSON(inst))
	}
	scopes := make(map[string]toolAccountScopeJSON, len(v.Scopes))
	for sc, sv := range v.Scopes {
		scopes[sc] = toolAccountScopeJSON{
			Filling:   sv.Filling,
			Saturated: sv.Saturated,
		}
	}
	detectedTier := domain.NormalizeBillingTier(v.Account.BillingTier, v.Account.Type)
	effectiveTier := domain.EffectiveBillingTier(detectedTier, v.Account.BillingTierOverride)
	var tierOverride *domain.BillingTier
	if v.Account.BillingTierOverride != "" {
		t := v.Account.BillingTierOverride
		tierOverride = &t
	}
	return ToolAccountViewJSON{
		ID:                    v.Account.ID,
		Provider:              v.Account.Provider,
		Label:                 v.Account.Label,
		Type:                  v.Account.Type,
		BillingTier:           effectiveTier,
		DetectedBillingTier:   detectedTier,
		BillingTierOverride:   tierOverride,
		EffectiveBillingTier:  effectiveTier,
		BillingTierOverrideAt: httpx.NullableTimeStr(v.Account.BillingTierOverrideAt),
		PreferredTool:         httpx.NullableStrPtr(v.Account.PreferredTool),
		Key:                   v.Account.Key,
		ManualOnly:            v.Account.ManualOnly,
		Suspended:             v.Account.Suspended,
		AutoPick:              v.Account.AutoPick,
		Filling:               v.Filling,
		Saturated:             v.Saturated,
		ActiveSessions:        v.ActiveSessions,
		IdleSessions:          v.IdleSessions,
		Scopes:                scopes,
		State:                 v.State,
		Windows:               quotas,
		Quotas:                quotas,
		Installations:         insts,
	}
}
