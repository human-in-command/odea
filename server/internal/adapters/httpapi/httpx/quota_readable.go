package httpx

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ExtractAccountMachinesJSON lists the machines that declared an account.
func ExtractAccountMachinesJSON(caps apiv3.Capabilities) []UiQuotaMachineItem {
	out := make([]UiQuotaMachineItem, 0, len(caps.Machines))
	names := make([]string, 0, len(caps.Machines))
	for k := range caps.Machines {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		if machine, ok := domain.ReadAccountMachine(caps.Machines[name]); ok {
			out = append(out, AccountMachineToJSON(name, machine, caps))
		}
	}
	return out
}

// AccountMachineToJSON writes one declared machine of an account.
func AccountMachineToJSON(name string, machine apiv3.AccountMachine, caps apiv3.Capabilities) UiQuotaMachineItem {
	tools := machine.Tools
	if len(tools) == 0 || string(tools) == "null" {
		tools = json.RawMessage("[]")
	}
	var errCodeVal *apiv3.QuotaReadCode
	if ec := domain.ExtractMachineErrorCode(machine, caps); ec != "" {
		v := ec
		errCodeVal = &v
	}
	return UiQuotaMachineItem{
		Machine:   name,
		Tools:     tools,
		SeenAt:    rawOrNull(machine.SeenAt),
		Error:     rawOrNull(machine.Error),
		ErrorCode: errCodeVal,
		State:     domain.ToolAccountState(normalizeAccountMachineState(machine.State)),
	}
}

func rawOrNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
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

// AnyToRawMap round-trips a decoded value into a raw-message object map for
// the raw quota readers. A marshal error or a non-object value yields nil.
func AnyToRawMap(v any) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if b, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func BuildQuotaReadableJSON(caps apiv3.Capabilities, latestMeasured *time.Time, now time.Time) UiQuotaReadable {
	qr := domain.EvaluateQuotaReadable(caps, latestMeasured, now)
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

// UiQuotaReadable aliases apiv3.QuotaReadable so server and connector share
// the exact wire shape.
type UiQuotaReadable = apiv3.QuotaReadable
