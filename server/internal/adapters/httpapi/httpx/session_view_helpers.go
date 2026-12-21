package httpx

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var DefaultSessionCapabilityKeys = []string{
	"odea/session.wake.push",
	"odea/session.context.read",
	"odea/session.model.read",
	"odea/session.busy.read",
	"odea/session.activity.read",
	"odea/session.tokens.read",
	"odea/session.permission.answer",
	"odea/session.compact.trigger",
	"odea/host.session.spawn",
	"odea/session.terminate",
	"odea/session.effort.set",
	"odea/host.sessions.list",
	"odea/host.models.list",
	"odea/host.fs.browse",
	"odea/account.quota.read",
}

func EngineFromAgentType(agentType string) string {
	t := strings.ToLower(strings.TrimSpace(agentType))
	switch {
	case strings.HasPrefix(t, "claude"):
		return "claude"
	case strings.HasPrefix(t, "gemini"):
		return "gemini"
	case strings.HasPrefix(t, "codex"):
		return "gpt"
	case strings.HasPrefix(t, "zcode"):
		return "glm"
	case strings.HasPrefix(t, "cursor"):
		return "cursor"
	case strings.HasPrefix(t, "opencode"):
		return "openrouter"
	case strings.HasPrefix(t, "pi"):
		return "openrouter"
	case strings.HasPrefix(t, "dsh"):
		return "openrouter"
	case strings.HasPrefix(t, "vibe"):
		return "mistral"
	case strings.HasPrefix(t, "grok"):
		return "xai"
	default:
		if t == "" {
			return "?"
		}
		return t
	}
}

const (
	ActivityStaleWindow  = domain.ActivityStaleWindow
	InTurnBusyWindow     = domain.InTurnBusyWindow
	connectorPulseWindow = domain.ConnectorPulseWindow
)

// ConnectorAlive reports whether a host connector has been seen recently enough
// (via either machine_tokens.last_used_at or installation telemetry) to be
// considered online, even when the host has zero active sessions.
func ConnectorAlive(maxMeasuredAt *time.Time, now time.Time) bool {
	return maxMeasuredAt != nil && now.Sub(*maxMeasuredAt) <= connectorPulseWindow
}

// NewestTime returns a copy of the more recent non-nil timestamp between
// current and candidate, used to fold machine_tokens.last_used_at and
// installation measured_at into the connector's latest activity timestamp.
func NewestTime(current, candidate *time.Time) *time.Time {
	if candidate == nil {
		return current
	}
	if current == nil || candidate.After(*current) {
		cp := *candidate
		return &cp
	}
	return current
}

type SessionLiveStateInput struct {
	EndedAt          *time.Time
	Deliverer        *string
	HeartbeatAt      *time.Time
	LastSeenAt       *time.Time
	Presence         *ports.SessionPresence
	HasDisconnection bool
	DeliveryBlocked  string
	InactiveAfterMin int
	// Hibernated: the session sleeps in a handoff, waiting to be woken.
	Hibernated bool
	// The subscription it draws on: what the answer rule needs to say a session
	// will not answer for now (#895).
	Suspended         bool
	CreditPaused      bool
	CreditPausedUntil *time.Time
}

// SessionAnswer applies the one answer rule (#895) to the state the runtime
// gives, so every surface — the pulse, the session sheet, the interface — shows
// the same answer and the same reason. The rule itself lives in the domain.
func SessionAnswer(now time.Time, in SessionLiveStateInput) domain.SessionAnswer {
	return domain.DecideSessionAnswer(domain.SessionAnswerInput{
		Now:               now,
		State:             StructuralSessionLiveState(now, in),
		Suspended:         in.Suspended,
		CreditPaused:      in.CreditPaused,
		CreditPausedUntil: in.CreditPausedUntil,
	})
}

// SessionAnswerView is why a session will not answer for now (#895): one state,
// one reason, and the end of it or its start when the readings carry one.
// until is null when no pause end time was recorded.
type SessionAnswerView struct {
	Reason string `json:"reason"`
	// end of the pause that stops the subscription, when a reading carries one
	Until *string `json:"until"`
}

// SessionAnswerJSON: the reason to show, or nil when the session will answer. The
// reason vocabulary is the domain's own.
func SessionAnswerJSON(a domain.SessionAnswer) *SessionAnswerView {
	if a.WillAnswer() || strings.TrimSpace(a.Reason) == "" {
		return nil
	}
	return &SessionAnswerView{Reason: a.Reason, Until: NullableTimeStr(a.Until)}
}

// AnswerInputFor fills the answer rule's inputs from the grouped readings of a
// screen: the subscription the session draws on (#895).
func AnswerInputFor(base SessionLiveStateInput, subscription domain.DeliverySessionState) SessionLiveStateInput {
	base.Suspended = subscription.Suspended
	base.CreditPaused = subscription.CreditPaused
	base.CreditPausedUntil = subscription.CreditPausedUntil
	return base
}

// LoadAnswerReadings reads, for a whole screen at once, the subscription each
// session draws on: one grouped read, never one query per session (#895).
func (rd *ReadModel) LoadAnswerReadings(ctx context.Context, sessionIDs []int64) map[int64]domain.DeliverySessionState {
	if rd.Orchestration == nil || len(sessionIDs) == 0 {
		return nil
	}
	states, err := rd.Orchestration.GetDeliverySessionStates(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	return states
}

// deriveSessionLiveStateFull: the state to show, answer rule included.
func deriveSessionLiveStateFull(now time.Time, in SessionLiveStateInput) domain.SessionState {
	return SessionAnswer(now, in).State
}

// StructuralSessionLiveState: what the runtime alone says — a deliverer, a
// heartbeat, a presence, a disconnection — before the answer rule looks at the
// subscription and the measured progress.
func StructuralSessionLiveState(now time.Time, in SessionLiveStateInput) domain.SessionState {
	d := domain.StructuralLiveStateInput{
		EndedAt:          in.EndedAt,
		Deliverer:        in.Deliverer,
		HeartbeatAt:      in.HeartbeatAt,
		LastSeenAt:       in.LastSeenAt,
		HasDisconnection: in.HasDisconnection,
		DeliveryBlocked:  in.DeliveryBlocked,
		InactiveAfterMin: in.InactiveAfterMin,
		Hibernated:       in.Hibernated,
	}
	if in.Presence != nil {
		d.HasPresence = true
		d.InTurn = in.Presence.InTurn
		d.ActivityState = in.Presence.ActivityState
		d.PulseState = in.Presence.PulseState
		d.WaitingUntil = in.Presence.WaitingUntil
		d.LastPulseAt = in.Presence.LastPulseAt
	}
	return domain.StructuralSessionLiveState(now, d)
}

func DeriveSessionLiveState(now time.Time, endedAt *time.Time, deliverer *string, heartbeatAt *time.Time, pres *ports.SessionPresence) domain.SessionState {
	return deriveSessionLiveStateFull(now, SessionLiveStateInput{
		EndedAt:     endedAt,
		Deliverer:   deliverer,
		HeartbeatAt: heartbeatAt,
		Presence:    pres,
	})
}

func SessionHasActivePushDeliverer(now time.Time, endedAt *time.Time, deliverer *string, delivererAt, heartbeatAt *time.Time, pres *ports.SessionPresence) bool {
	if endedAt != nil {
		return false
	}
	if deliverer == nil || *deliverer != "connector" {
		return false
	}
	if heartbeatAt != nil && now.Sub(*heartbeatAt) <= 5*time.Minute {
		return true
	}
	if pres != nil && !pres.LastSeenAt.IsZero() && now.Sub(pres.LastSeenAt) <= 5*time.Minute {
		return true
	}
	if delivererAt != nil && now.Sub(*delivererAt) <= 10*time.Minute {
		return true
	}
	return false
}

func SessionWarningCodePtr(in domain.SessionWarningInput) *string {
	if code := domain.SessionWarningCode(in); code != "" {
		return PtrOf(string(code))
	}
	return nil
}

func ParseSessionCapabilitiesRaw(raw []byte) (present map[string]json.RawMessage, missing map[string]string) {
	present = make(map[string]json.RawMessage)
	missing = make(map[string]string)
	if len(raw) == 0 {
		return present, missing
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return present, missing
	}
	// Support both canonical {present, missing} and nested host {poste: {presentes, absentes}}.
	mergeRawEntriesIfAbsent(present, root["present"])
	mergeStringEntriesIfAbsent(missing, root["missing"])
	if host := RawSubMap(root, "poste"); host != nil {
		mergeRawEntriesIfAbsent(present, host["presentes"])
		mergeStringEntriesIfAbsent(missing, host["absentes"])
	}
	return present, missing
}

func mergeRawEntriesIfAbsent(dst map[string]json.RawMessage, rawSrc json.RawMessage) {
	if len(rawSrc) == 0 {
		return
	}
	var src map[string]json.RawMessage
	if json.Unmarshal(rawSrc, &src) != nil {
		return
	}
	for k, v := range src {
		if _, exists := dst[k]; !exists {
			dst[k] = v
		}
	}
}

func mergeStringEntriesIfAbsent(dst map[string]string, rawSrc json.RawMessage) {
	if len(rawSrc) == 0 {
		return
	}
	var src map[string]json.RawMessage
	if json.Unmarshal(rawSrc, &src) != nil {
		return
	}
	for k, v := range src {
		var s string
		if json.Unmarshal(v, &s) != nil {
			continue
		}
		if _, exists := dst[k]; !exists {
			dst[k] = s
		}
	}
}

func extractCapabilityReliability(raw []byte, key string) *string {
	present, _ := ParseSessionCapabilitiesRaw(raw)
	entry, ok := present[key]
	if !ok || len(entry) == 0 || string(entry) == "null" {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(entry, &m) == nil && m != nil {
		if r := StringFromRawMap(m, "reliability", "fiabilite"); r != "" {
			return &r
		}
	}
	return nil
}

func ExtractCapabilityMissingReason(raw []byte, key string) string {
	_, missing := ParseSessionCapabilitiesRaw(raw)
	return missing[key]
}

func computeActivityAgeAndStale(now time.Time, endedAt *time.Time, pres *ports.SessionPresence) (*int, bool) {
	refAt := pres.ActivityAt
	if refAt == nil && !pres.LastSeenAt.IsZero() {
		t := pres.LastSeenAt
		refAt = &t
	}
	if refAt == nil {
		return nil, false
	}
	d := int(now.Sub(*refAt).Seconds())
	if d < 0 {
		d = 0
	}
	ageSec := &d
	stale := endedAt == nil && now.Sub(*refAt) > ActivityStaleWindow
	return ageSec, stale
}

// SessionActivityView is the measured activity state of a session.
// age_s, detail, reliability and since are null when unset.
type SessionActivityView struct {
	AgeS        *int                 `json:"age_s"`
	Detail      *string              `json:"detail"`
	Reliability *string              `json:"reliability"`
	Since       *string              `json:"since"`
	Stale       bool                 `json:"stale"`
	State       domain.ActivityState `json:"state"`
}

func BuildSessionActivityView(now time.Time, endedAt *time.Time, pres *ports.SessionPresence, rawCaps []byte) (*SessionActivityView, bool) {
	var actObj *SessionActivityView
	if pres != nil && pres.ActivityState != "" {
		outState := domain.ActivityState(domain.NormalizeActivityState(pres.ActivityState))
		ageSec, stale := computeActivityAgeAndStale(now, endedAt, pres)
		detail := NullableStrPtr(pres.ActivityDetail)
		if stale {
			outState = domain.ActivityStateUnknown
			detail = nil
		}
		actObj = &SessionActivityView{
			AgeS:        ageSec,
			Detail:      detail,
			Reliability: extractCapabilityReliability(rawCaps, "odea/session.activity.read"),
			Since:       NullableTimeStr(pres.ActivitySince),
			Stale:       stale,
			State:       outState,
		}
	}
	// Occupancy is the screen's rule, decided by domain.SessionBusy.
	inTurn := false
	if pres != nil {
		inTurn = domain.SessionBusy(domain.PresenceFacts{
			InTurn:        pres.InTurn,
			ActivityState: pres.ActivityState,
			ActivityAt:    pres.ActivityAt,
			LastSeenAt:    pres.LastSeenAt,
			Ended:         endedAt != nil,
		}, now)
	}
	return actObj, inTurn
}

func (rd *ReadModel) LoadUserLevelOverridesByOwners(ctx context.Context, ownerUserIDs []int64) map[int64][]domain.UserLevelOverride {
	if rd.Orchestration == nil || len(ownerUserIDs) == 0 {
		return nil
	}
	out, err := rd.Orchestration.ListUserLevelOverridesByOwners(ctx, ownerUserIDs)
	if err != nil {
		return nil
	}
	return out
}

func (rd *ReadModel) LoadUserLevelModelChoicesByOwners(ctx context.Context, ownerUserIDs []int64) map[int64][]domain.LevelModelChoice {
	if rd.Orchestration == nil || len(ownerUserIDs) == 0 {
		return nil
	}
	out, err := rd.Orchestration.ListUserLevelModelChoicesByOwners(ctx, ownerUserIDs)
	if err != nil {
		return nil
	}
	return out
}

func EffortStringFromVal(v *string) string {
	if v != nil {
		return strings.TrimSpace(*v)
	}
	return ""
}

func ParseActionLaunchLevel(paramsRaw []byte) string {
	return domain.ParseActionLaunchLevel(paramsRaw)
}

// ResolvedSessionLevelPtr is the typed core: the resolved level, or nil when
// the session has no model or no level resolves.
func ResolvedSessionLevelPtr(tool string, model *string, effort string, choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride) *string {
	if model == nil || strings.TrimSpace(*model) == "" {
		return nil
	}
	if lvl := domain.ResolveSessionLevel(tool, *model, effort, choices, legacy); lvl != "" {
		return &lvl
	}
	return nil
}

func NormalizeInventoryKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "outil", "tool":
		return "tool"
	case "racine", "root":
		return "root"
	case "compte", "tool_account":
		return "tool_account"
	case "depot", "repository":
		return "repository"
	case "racine_confiance", "trusted_root":
		return "trusted_root"
	default:
		return strings.ToLower(strings.TrimSpace(kind))
	}
}

func NormalizeInventoryState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "confirme", "confirmed":
		return "confirmed"
	case "exclu", "excluded":
		return "excluded"
	case "absent":
		return "absent"
	default:
		return "detected"
	}
}

func NormalizeQuotaReliability(rel string) string {
	switch strings.ToLower(strings.TrimSpace(rel)) {
	case "officiel", "official":
		return "official"
	case "observe", "observed":
		return "observed"
	case "suppose", "assumed":
		return "assumed"
	default:
		if strings.TrimSpace(rel) == "" {
			return "assumed"
		}
		return strings.ToLower(strings.TrimSpace(rel))
	}
}

func ToolFamilyName(tool string) string {
	t := strings.ToLower(strings.TrimSpace(tool))
	switch {
	case strings.HasPrefix(t, "claude"):
		return "claude"
	case strings.HasPrefix(t, "codex"):
		return "codex"
	case strings.HasPrefix(t, "cursor"):
		return "cursor"
	case strings.HasPrefix(t, "gemini"):
		return "gemini"
	case strings.HasPrefix(t, "zcode"):
		return "zcode"
	default:
		return t
	}
}

// ChoiceIndexKey: the lookup key of an inventory choice; path kinds go through
// domain.RepoPathKey so the Machines view never shows one folder twice.
func ChoiceIndexKey(kind, key string) string {
	switch kind {
	case "repository", "root", "trusted_root":
		return domain.RepoPathKey(key)
	}
	return key
}

func RepoBaseName(key string) string {
	key = strings.ReplaceAll(key, "\\", "/")
	key = strings.TrimRight(key, "/")
	if idx := strings.LastIndexByte(key, '/'); idx >= 0 && idx+1 < len(key) {
		return key[idx+1:]
	}
	return key
}

func LocalMachineFromAccountKey(key string) *string {
	idx := strings.Index(key, ":machine:")
	if idx < 0 {
		return nil
	}
	rest := strings.TrimSpace(key[idx+len(":machine:"):])
	if rest == "" {
		return nil
	}
	return &rest
}

// SessionBillingTierPtr exposes a typed billing tier, nil when unset.
func SessionBillingTierPtr(t domain.BillingTier) *domain.BillingTier {
	if t == "" {
		return nil
	}
	v := t
	return &v
}
