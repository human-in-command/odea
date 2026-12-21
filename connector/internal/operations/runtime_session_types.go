package operations

import (
	"encoding/json"
)

// -- session --

type sessionCapabilitiesResponse struct {
	Metrics      *sessionMetric                `json:"metrics"`
	Effort       json.RawMessage               `json:"effort"`
	Usage        *sessionUsage                 `json:"usage"`
	Quota        *sessionQuota                 `json:"quota"`
	Capabilities *orderedMap[*capabilityEntry] `json:"capabilities"`
	Source       laxString                     `json:"source"`
	Launched     json.RawMessage               `json:"launched"`
}

type sessionMetric struct {
	absent      bool
	State       laxString `json:"state"`
	Reason      laxString `json:"reason"`
	Model       laxString `json:"model"`
	ContextUsed strictInt `json:"context_used"`
	ContextMax  strictInt `json:"context_max"`
	Percent     *laxFloat `json:"percent"`
	Nature      laxString `json:"nature"`
	InTurn      *laxBool  `json:"in_turn"`
	AgeS        strictInt `json:"age_s"`
	Stale       laxBool   `json:"stale"`
}

func (m *sessionMetric) UnmarshalJSON(data []byte) error {
	type rawMetric sessionMetric
	return unmarshalObjectOrAbsent(data, (*rawMetric)(m), &m.absent)
}

type sessionMetricRaw struct {
	State       string `json:"state,omitempty"`
	Reason      string `json:"reason,omitempty"`
	ContextUsed *int64 `json:"context_used,omitempty"`
	Nature      string `json:"nature,omitempty"`
	Model       string `json:"model,omitempty"`
	ContextMax  *int64 `json:"context_max,omitempty"`
	Percent     *int64 `json:"percent,omitempty"`
}

type sessionEffort struct {
	absent bool
	Source laxString `json:"source"`
	Level  laxString `json:"level"`
}

func (e *sessionEffort) UnmarshalJSON(data []byte) error {
	type rawEffort sessionEffort
	return unmarshalObjectOrAbsent(data, (*rawEffort)(e), &e.absent)
}

type sessionUsage struct {
	absent     bool
	Input      strictInt `json:"input"`
	Output     strictInt `json:"output"`
	CacheRead  strictInt `json:"cache_read"`
	CacheWrite strictInt `json:"cache_write"`
	Requests   strictInt `json:"requests"`
	At         laxString `json:"at"`
}

func (u *sessionUsage) UnmarshalJSON(data []byte) error {
	type rawUsage sessionUsage
	return unmarshalObjectOrAbsent(data, (*rawUsage)(u), &u.absent)
}

type sessionQuota struct {
	absent      bool
	ToolAccount laxString             `json:"tool_account"`
	Windows     laxSlice[quotaWindow] `json:"windows"`
}

func (q *sessionQuota) UnmarshalJSON(data []byte) error {
	type rawQuota sessionQuota
	return unmarshalObjectOrAbsent(data, (*rawQuota)(q), &q.absent)
}

type quotaWindow struct {
	absent      bool
	Window      laxString `json:"window"`
	Utilization laxFloat  `json:"utilization"`
	Unit        laxString `json:"unit"`
	ResetsAt    laxString `json:"resets_at"`
}

func (w *quotaWindow) UnmarshalJSON(data []byte) error {
	type rawWin quotaWindow
	return unmarshalObjectOrAbsent(data, (*rawWin)(w), &w.absent)
}

func (w *quotaWindow) present() bool { return !w.absent }

type launchedSessionInfo struct {
	absent    bool
	ActionID  strictInt       `json:"action_id"`
	Role      json.RawMessage `json:"role"`
	Code      laxString       `json:"code"`
	Thread    *launchedThread `json:"thread"`
	SinceS    strictInt       `json:"depuis_s"`
	Declared  laxBool         `json:"declaree"`
	ActivityS strictInt       `json:"activite_s"`
}

func (l *launchedSessionInfo) UnmarshalJSON(data []byte) error {
	type rawLaunched launchedSessionInfo
	if err := unmarshalObjectOrAbsent(data, (*rawLaunched)(l), &l.absent); err != nil {
		return err
	}
	if !l.absent {
		var alt struct {
			Declared  laxBool   `json:"declared"`
			ActivityS strictInt `json:"activite_s"`
		}
		if json.Unmarshal(data, &alt) == nil {
			if !l.Declared && alt.Declared {
				l.Declared = alt.Declared
			}
			if _, ok := l.ActivityS.Int64(); !ok {
				l.ActivityS = alt.ActivityS
			}
		}
	}
	return nil
}

func (l *launchedSessionInfo) present() bool { return !l.absent }

type launchedThread struct {
	absent bool
	ID     strictInt `json:"id"`
}

func (t *launchedThread) UnmarshalJSON(data []byte) error {
	type rawThread launchedThread
	return unmarshalObjectOrAbsent(data, (*rawThread)(t), &t.absent)
}

type servedWelcomeResponse struct {
	ServedAt      laxString `json:"served_at"`
	Tool          laxString `json:"tool"`
	Characters    laxString `json:"characters"`
	MaxCharacters strictInt `json:"max_characters"`
	Short         laxBool   `json:"short"`
	Body          laxString `json:"body"`
}

type sessionPatchResponse struct {
	Role laxString `json:"role"`
}

type effortResponse struct {
	ID    json.RawMessage `json:"id"`
	State laxString       `json:"state"`
}

// -- misc & feedback --

type pulseResponse struct {
	Trees json.RawMessage      `json:"trees"`
	Items laxSlice[pulseAgent] `json:"items"`
}

type pulseAgent struct {
	absent    bool
	Handle    laxString              `json:"handle"`
	Machine   laxString              `json:"machine"`
	AgentType laxString              `json:"agent_type"`
	Sessions  laxSlice[pulseSession] `json:"sessions"`
}

func (a *pulseAgent) UnmarshalJSON(data []byte) error {
	type rawAgent pulseAgent
	return unmarshalObjectOrAbsent(data, (*rawAgent)(a), &a.absent)
}

func (a *pulseAgent) present() bool { return !a.absent }

type pulseSession struct {
	absent          bool
	Code            laxString             `json:"code"`
	Role            laxString             `json:"role"`
	SessionID       strictInt             `json:"session_id"`
	ID              strictInt             `json:"id"`
	State           laxString             `json:"state"`
	Answer          *pulseAnswer          `json:"answer"`
	AccountLabel    laxString             `json:"account_label"`
	Provider        laxString             `json:"provider"`
	Model           laxString             `json:"model"`
	Disconnection   *pulseDisconnection   `json:"disconnection"`
	DeliveryBlocked *pulseDeliveryBlocked `json:"delivery_blocked"`
	Presence        laxString             `json:"presence"`
	PresenceNote    laxString             `json:"presence_note"`
	End             *pulseEnd             `json:"end"`
}

func (s *pulseSession) UnmarshalJSON(data []byte) error {
	type rawSess pulseSession
	return unmarshalObjectOrAbsent(data, (*rawSess)(s), &s.absent)
}

func (s *pulseSession) present() bool { return !s.absent }

type pulseAnswer struct {
	absent bool
	Reason laxString `json:"reason"`
	Until  laxString `json:"until"`
}

func (a *pulseAnswer) UnmarshalJSON(data []byte) error {
	type rawAns pulseAnswer
	return unmarshalObjectOrAbsent(data, (*rawAns)(a), &a.absent)
}

type pulseDisconnection struct {
	absent bool
	Body   laxString `json:"body"`
}

func (d *pulseDisconnection) UnmarshalJSON(data []byte) error {
	type rawDisc pulseDisconnection
	return unmarshalObjectOrAbsent(data, (*rawDisc)(d), &d.absent)
}

type pulseDeliveryBlocked struct {
	absent bool
	Reason laxString `json:"reason"`
}

func (d *pulseDeliveryBlocked) UnmarshalJSON(data []byte) error {
	type rawBlk pulseDeliveryBlocked
	return unmarshalObjectOrAbsent(data, (*rawBlk)(d), &d.absent)
}

type pulseEnd struct {
	absent bool
	State  laxString `json:"state"`
	Action laxString `json:"action"`
	Reason laxString `json:"reason"`
}

func (e *pulseEnd) UnmarshalJSON(data []byte) error {
	type rawEnd pulseEnd
	return unmarshalObjectOrAbsent(data, (*rawEnd)(e), &e.absent)
}

type breadcrumbsResponse struct {
	Items      laxSlice[breadcrumbItem] `json:"items"`
	HasMore    laxBool                  `json:"has_more"`
	NextCursor laxString                `json:"next_cursor"`
}

type breadcrumbItem struct {
	absent    bool
	ID        strictInt `json:"id"`
	CreatedAt laxString `json:"created_at"`
	Line      laxString `json:"line"`
}

func (b *breadcrumbItem) UnmarshalJSON(data []byte) error {
	type rawItem breadcrumbItem
	return unmarshalObjectOrAbsent(data, (*rawItem)(b), &b.absent)
}

func (b *breadcrumbItem) present() bool { return !b.absent }

type feedbackResponse struct {
	ID       laxString `json:"id"`
	Category laxString `json:"category"`
	Title    laxString `json:"title"`
}
