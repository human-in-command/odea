package session

import (
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type pulseResponseJSON = apiv3.PulseResponse
type pulseSessionsByTypeJSON = apiv3.PulseSessionsByType
type pulseZCodeSessionLimitsJSON = apiv3.PulseZCodeSessionLimits
type pulseMachineJSON = apiv3.PulseMachine
type pulseAgentItemJSON = apiv3.PulseAgentItem
type pulseWakeupJSON = apiv3.PulseWakeup
type pulseDisconnectionJSON = apiv3.PulseDisconnection
type pulseDeliveryBlockedJSON = apiv3.PulseDeliveryBlocked
type pulseHandoffStateJSON = apiv3.PulseHandoffState
type pulseAnswerJSON = apiv3.PulseAnswer
type pulseSessionJSON = apiv3.PulseSession

// pulseAnswerFrom: the answer to send, or nil when the session will answer.
func pulseAnswerFrom(a domain.SessionAnswer) *pulseAnswerJSON {
	if a.WillAnswer() || strings.TrimSpace(a.Reason) == "" {
		return nil
	}
	return &pulseAnswerJSON{Reason: a.Reason, Until: httpx.NullableTimeStr(a.Until)}
}

// applyPulseOwnedQuadruplet attaches the quadruplet metadata of a pulse
// session entry only when the viewer owns the session.
func applyPulseOwnedQuadruplet(
	dst *pulseSessionJSON,
	isOwned bool,
	machine string,
	toolAccountID *int64,
	provider string,
	accountLabel string,
	model *string,
) {
	if dst == nil || !isOwned {
		return
	}
	if m := strings.TrimSpace(machine); m != "" {
		dst.Machine = &m
	}
	if toolAccountID != nil && *toolAccountID > 0 {
		dst.ToolAccountID = toolAccountID
	}
	if p := strings.TrimSpace(provider); p != "" {
		dst.Provider = &p
	}
	if l := strings.TrimSpace(accountLabel); l != "" {
		dst.AccountLabel = &l
	}
	if model != nil {
		if mv := strings.TrimSpace(*model); mv != "" {
			dst.Model = &mv
		}
	}
}
