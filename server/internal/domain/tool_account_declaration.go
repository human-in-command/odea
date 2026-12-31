package domain

import (
	"encoding/json"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// ToolAccountDeclaration holds the machine-side declaration fields pushed for
// one tool account by PUT /api/v3/connector/tool-accounts.
type ToolAccountDeclaration struct {
	Machine       string
	Key           string
	ProviderLabel string
	Plan          string
	Tools         []string
	State         string
	Error         string
	ErrorCode     string
	Deferred      bool
	Contract      json.RawMessage
	Present       map[string]json.RawMessage
	Missing       map[string]json.RawMessage
	MissingCodes  map[string]string
	EntrustsKey   bool
}

type storedDeclaringMachine struct {
	Key         string   `json:"key"`
	Tools       []string `json:"tools"`
	State       string   `json:"state"`
	SeenAt      string   `json:"seen_at"`
	Error       string   `json:"error,omitempty"`
	ErrorCode   string   `json:"error_code,omitempty"`
	EntrustsKey bool     `json:"entrusts_key,omitempty"`
}

// storedValue encodes a value of a declaration. Text, maps of raw values and
// the machine entry always encode.
func storedValue(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// declaresContract reports whether a declaration names a contract: null and a
// blank text do not.
func declaresContract(raw json.RawMessage) bool {
	var text *string
	if json.Unmarshal(raw, &text) != nil {
		return len(raw) > 0
	}
	return text != nil && strings.TrimSpace(*text) != ""
}

// MergeToolAccountDeclaration merges a connector's declaration for one machine
// into the account's existing capabilities JSON. It updates the declaring
// machine entry and preserves other machines, read back-off and unrelated keys.
func MergeToolAccountDeclaration(existing []byte, decl ToolAccountDeclaration, now time.Time) []byte {
	// The document is rewritten whole: its other keys stay as they are.
	root := make(map[string]json.RawMessage)
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &root)
		if root == nil {
			root = make(map[string]json.RawMessage)
		}
	}

	if pl := strings.TrimSpace(decl.ProviderLabel); pl != "" {
		root["provider_label"] = storedValue(pl)
	}
	if plan := strings.TrimSpace(decl.Plan); plan != "" {
		root["plan"] = storedValue(plan)
	}
	if declaresContract(decl.Contract) {
		root["contract"] = decl.Contract
	}
	if decl.Present != nil {
		root["present"] = storedValue(decl.Present)
	}
	if decl.Missing != nil {
		root["missing"] = storedValue(decl.Missing)
		if len(decl.Missing) == 0 && len(decl.MissingCodes) == 0 {
			delete(root, "missing_codes")
		}
	}
	if len(decl.MissingCodes) > 0 {
		normCodes := make(map[string]string, len(decl.MissingCodes))
		for k, v := range decl.MissingCodes {
			if code := apiv3.NormalizeQuotaReadCode(v); code != "" {
				normCodes[k] = string(code)
			}
		}
		if len(normCodes) > 0 {
			root["missing_codes"] = storedValue(normCodes)
		} else {
			delete(root, "missing_codes")
		}
	}

	stored := ReadCapabilities(existing).Machines
	machines := make(map[string]json.RawMessage, len(stored)+1)
	for k, v := range stored {
		machines[k] = v
	}

	machineName := strings.TrimSpace(decl.Machine)
	if machineName != "" {
		var prevError string
		var prevErrorCode apiv3.QuotaReadCode
		if m, ok := ReadAccountMachine(stored[machineName]); ok {
			prevError = machineErrorText(m)
			prevErrorCode = apiv3.NormalizeQuotaReadCode(m.ErrorCode)
		}

		tools := make([]string, 0, len(decl.Tools))
		seenTool := make(map[string]bool, len(decl.Tools))
		for _, t := range decl.Tools {
			t = strings.TrimSpace(t)
			if t == "" || seenTool[t] {
				continue
			}
			seenTool[t] = true
			tools = append(tools, t)
		}

		entry := storedDeclaringMachine{
			EntrustsKey: decl.EntrustsKey,
			Key:         strings.TrimSpace(decl.Key),
			Tools:       tools,
			State:       normalizeAccountDeclarationState(decl.State),
			SeenAt:      now.UTC().Format(time.RFC3339Nano),
		}
		entry.Error = strings.TrimSpace(decl.Error)
		if entry.Error == "" && decl.Deferred {
			entry.Error = prevError
		}
		errCode := apiv3.NormalizeQuotaReadCode(decl.ErrorCode)
		if errCode == "" && decl.Deferred {
			errCode = prevErrorCode
		}
		entry.ErrorCode = string(errCode)
		machines[machineName] = storedValue(entry)
	}
	if len(machines) > 0 {
		root["machines"] = storedValue(machines)
	}

	b, err := json.Marshal(root)
	if err != nil {
		return existing
	}
	return b
}

func normalizeAccountDeclarationState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "confirmed", "confirme":
		return "confirmed"
	case "excluded", "exclu":
		return "excluded"
	default:
		return "detected"
	}
}
