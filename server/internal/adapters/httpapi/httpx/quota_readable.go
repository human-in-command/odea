package httpx

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The `caps map[string]any` inputs below decode arbitrary connector JSONB
// (per-machine keys and values the server never defines); they are the strict
// minimum of untyped maps kept for that decoding. Their outputs are typed.
func ExtractAccountMachinesJSON(caps map[string]any) []UiQuotaMachineItem {
	out := make([]UiQuotaMachineItem, 0)
	hosts := firstAnyMap(caps, "postes", "machines")
	if len(hosts) == 0 {
		return out
	}
	names := make([]string, 0, len(hosts))
	for k := range hosts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, m := range names {
		if p, ok := hosts[m].(map[string]any); ok {
			out = append(out, AccountMachineToJSON(m, p, caps))
		}
	}
	return out
}

func AccountMachineToJSON(name string, p, caps map[string]any) UiQuotaMachineItem {
	tools := firstNonNil(p, "tools", "outils")
	if tools == nil {
		tools = []any{}
	}
	var errCodeVal *apiv3.QuotaReadCode
	if ec := domain.ExtractMachineErrorCode(p, caps); ec != "" {
		v := ec
		errCodeVal = &v
	}
	return UiQuotaMachineItem{
		Machine:   name,
		Tools:     RawJSONOrNull(tools),
		SeenAt:    RawJSONOrNull(firstNonNil(p, "seen_at", "vu_le")),
		Error:     RawJSONOrNull(firstNonNil(p, "error", "erreur")),
		ErrorCode: errCodeVal,
		State:     domain.ToolAccountState(normalizeAccountMachineState(firstMapString(p, "state", "etat"))),
	}
}

func firstAnyMap(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		if sub, ok := m[k].(map[string]any); ok {
			return sub
		}
	}
	return nil
}

func firstNonNil(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v := m[k]; v != nil {
			return v
		}
	}
	return nil
}

func firstMapString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func normalizeAccountMachineState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "confirme", "confirmed":
		return "confirmed"
	case "exclu", "excluded":
		return "excluded"
	default:
		return "detected"
	}
}

// DecodeDeclarationObject decodes a raw declaration object into the document the
// domain quota readers (EvaluateQuotaReadable, ExtractMachineErrorCode) take:
// connector JSONB whose keys and values the server never defines. It is the one
// place that bridge is made, and it feeds no response. A nil or non-object input
// yields a nil map, exactly as decoding it directly would.
func DecodeDeclarationObject(m map[string]json.RawMessage) (out map[string]any) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// AnyToRawMap round-trips a decoded value into a raw-message object map for
// the raw quota readers. A marshal error or a non-object value yields nil.
func AnyToRawMap(v any) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if b, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func BuildQuotaReadableJSON(caps map[string]json.RawMessage, latestMeasured *time.Time, now time.Time) UiQuotaReadable {
	qr := domain.EvaluateQuotaReadable(DecodeDeclarationObject(caps), latestMeasured, now)
	out := UiQuotaReadable{State: domain.CapabilityAnswerState(qr.State)}
	if qr.Code != "" {
		v := qr.Code
		out.Code = &v
	}
	if qr.Reason != "" {
		v := qr.Reason
		out.Reason = &v
	}
	return out
}

// UiQuotaMachineItem is one declared machine of an account's capabilities.
type UiQuotaMachineItem struct {
	Machine string `json:"machine"`
	// Forwarded from the connector declaration.
	Tools json.RawMessage `json:"tools"`
	// Forwarded from the connector declaration.
	SeenAt json.RawMessage `json:"seen_at"`
	// Forwarded from the connector declaration.
	Error     json.RawMessage         `json:"error"`
	ErrorCode *apiv3.QuotaReadCode    `json:"error_code"`
	State     domain.ToolAccountState `json:"state"`
	Attached  bool                    `json:"attached"`
}

// UiQuotaReadable is the structured "quota_readable" verdict of an account.
type UiQuotaReadable struct {
	State  domain.CapabilityAnswerState `json:"state"`
	Code   *apiv3.QuotaReadCode         `json:"code"`
	Reason *string                      `json:"reason"`
}
