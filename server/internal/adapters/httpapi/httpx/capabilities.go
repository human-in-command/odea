package httpx

import (
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// CapabilityEntryJSON aliases apiv3.CapabilityEntry so server and connector
// share the exact wire shape.
type CapabilityEntryJSON = apiv3.CapabilityEntry

// CapabilityDeclarationJSON aliases apiv3.CapabilityDeclaration so server and
// connector share the exact wire shape.
type CapabilityDeclarationJSON = apiv3.CapabilityDeclaration

// EffectiveCapabilitiesInput carries the scoped capability declarations for
// resolving a session's effective capabilities.
type EffectiveCapabilitiesInput struct {
	SessionCaps      []byte
	InstallationCaps []byte
	MachineCaps      []byte
	AccountCaps      []byte
	HasAccount       bool
	EndedAt          *time.Time
	Deliverer        *string
}

func PresentCapabilityEntry(level string) CapabilityEntryJSON {
	return CapabilityEntryJSON{State: domain.CapabilityAnswerYes, Kind: domain.CapabilityEntryKindYes, Level: domain.CapabilityLevel(level)}
}

func AbsentCapabilityEntry(kind, reason, level string) CapabilityEntryJSON {
	return MissingCapabilityEntry(kind, UnescapedJSON(reason), level)
}

func CodedAbsentCapabilityEntry(kind apiv3.CapabilityAbsenceKind, level string, code domain.NoticeCode) CapabilityEntryJSON {
	return CapabilityEntryJSON{State: domain.CapabilityAnswerNo, Kind: domain.CapabilityEntryKind(kind), ReasonCode: PtrOf(string(code)), Level: domain.CapabilityLevel(level)}
}

func BuildPresentCapabilityEntryFromRaw(key string, rawVal json.RawMessage) CapabilityEntryJSON {
	entry := PresentCapabilityEntry(CapabilityLevel(key))
	var vm apiv3.StoredCapability
	if _, ok := apiv3.DecodeObject(rawVal, &vm); !ok {
		return entry
	}
	if via := strings.TrimSpace(vm.Via); via != "" {
		entry.Via = &via
	}
	if rel := NormalizeReliability(strings.TrimSpace(vm.Reliability)); rel != "" {
		r := domain.QuotaReliability(rel)
		entry.Reliability = &r
	}
	if prec := strings.TrimSpace(vm.Precision); prec != "" {
		entry.Precision = &prec
	}
	if len(vm.Modes) > 0 && string(vm.Modes) != "null" {
		entry.Modes = vm.Modes
	}
	return entry
}

// A tool decision code travels alone with reason null; otherwise reason is the connector's free
// text.
func MissingCapabilityEntry(kind string, whyRaw json.RawMessage, level string) CapabilityEntryJSON {
	reason := DecodeJSONStringPtr(whyRaw)
	entry := CapabilityEntryJSON{State: domain.CapabilityAnswerNo, Kind: domain.CapabilityEntryKind(kind), Reason: reason, Level: domain.CapabilityLevel(level)}
	if reason != nil {
		if code := domain.NoticeCodeFromConnectorReason(*reason); code != "" {
			entry.Reason = nil
			entry.ReasonCode = PtrOf(string(code))
		}
	}
	return entry
}

func DeclaredAbsentEntry(caps apiv3.Capabilities, key, level string) CapabilityEntryJSON {
	kind := absenceKind(caps.MissingText(key), string(caps.MissingKinds[key]), string(caps.MissingCodes[key]))
	return MissingCapabilityEntry(string(kind), caps.Missing[key], level)
}

func absenceKind(reason, kind, code string) apiv3.CapabilityAbsenceKind {
	if k := apiv3.NormalizeCapabilityAbsenceKind(kind); k != "" {
		return k
	}
	if c := apiv3.NormalizeQuotaReadCode(code); c != "" {
		if c == apiv3.QuotaReadUnmeasured {
			return apiv3.CapabilityUnsupported
		}
		return apiv3.CapabilityUnavailable
	}
	return InferMissingCapabilityKind(reason)
}

func CapsToRawMap(caps map[string]CapabilityEntryJSON) map[string]json.RawMessage {
	if caps == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(caps))
	for cid, entry := range caps {
		if b, err := json.Marshal(entry); err == nil {
			out[cid] = b
		}
	}
	return out
}

func RewriteCapabilityReasonNotDeclared(caps map[string]CapabilityEntryJSON) map[string]json.RawMessage {
	if caps == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(caps))
	for cid, entry := range caps {
		b, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		if entry.ReasonCode != nil && *entry.ReasonCode == string(domain.NoticeNoActiveConnector) {
			var e map[string]json.RawMessage
			if json.Unmarshal(b, &e) == nil && e != nil {
				e["reason_code"] = json.RawMessage(`"` + string(domain.NoticeNotDeclared) + `"`)
				if nb, err := json.Marshal(e); err == nil {
					out[cid] = nb
					continue
				}
			}
		}
		out[cid] = b
	}
	return out
}

func DefaultSessionCapabilities() map[string]CapabilityEntryJSON {
	out := make(map[string]CapabilityEntryJSON, len(DefaultSessionCapabilityKeys))
	for _, k := range DefaultSessionCapabilityKeys {
		out[k] = CodedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, CapabilityLevel(k), domain.NoticeNoActiveConnector)
	}
	return out
}

func declarationBlock(raw []byte) apiv3.Capabilities {
	caps := domain.ReadCapabilities(raw)
	if caps.Host != nil {
		return *caps.Host
	}
	return caps
}

func ExtractDeclarationMaps(raw []byte) (present map[string]json.RawMessage, missing map[string]string) {
	block := declarationBlock(raw)
	return block.Present, block.MissingReasons()
}

func InferMissingCapabilityKind(reason string) apiv3.CapabilityAbsenceKind {
	return domain.InferMissingCapabilityKind(reason)
}

func applyCapabilityScopeDeclaration(caps map[string]CapabilityEntryJSON, scope string, raw []byte, allowAnyScope bool) (declaredKeys map[string]bool) {
	declaredKeys = make(map[string]bool)
	block := declarationBlock(raw)
	for k, rawVal := range block.Present {
		if !allowAnyScope && CapabilityLevel(k) != scope {
			continue
		}
		declaredKeys[k] = true
		caps[k] = BuildPresentCapabilityEntryFromRaw(k, rawVal)
	}
	for k, reason := range block.MissingReasons() {
		if !allowAnyScope && CapabilityLevel(k) != scope {
			continue
		}
		declaredKeys[k] = true
		kind := absenceKind(reason, string(block.MissingKinds[k]), string(block.MissingCodes[k]))
		caps[k] = AbsentCapabilityEntry(string(kind), reason, CapabilityLevel(k))
	}
	return declaredKeys
}

func ExtractCapabilitiesDeclarationMeta(sessionCaps []byte) (*CapabilityDeclarationJSON, *string) {
	block := declarationBlock(sessionCaps)
	declaredAt := ""
	if block.DeclaredAt != nil {
		declaredAt = *block.DeclaredAt
	}
	if block.Tool == "" && block.Version == "" && declaredAt == "" && block.Present == nil && block.Missing == nil {
		return nil, nil
	}
	return &CapabilityDeclarationJSON{
		Contract:   block.Contract,
		DeclaredAt: NullableStrPtr(declaredAt),
		Tool:       NullableStrPtr(block.Tool),
		Version:    NullableStrPtr(block.Version),
	}, PtrOf("connector")
}

func BuildSessionEffectiveCapabilitiesFull(in EffectiveCapabilitiesInput) (map[string]CapabilityEntryJSON, *CapabilityDeclarationJSON, *string) {
	caps := DefaultSessionCapabilities()
	declObj, sourceVal := ExtractCapabilitiesDeclarationMeta(in.SessionCaps)

	if in.EndedAt != nil {
		for k := range caps {
			caps[k] = CodedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, "session", domain.NoticeSessionEnded)
		}
		return caps, declObj, sourceVal
	}

	applyCapabilityScopeDeclaration(caps, "installation", in.InstallationCaps, false)
	applyCapabilityScopeDeclaration(caps, "machine", in.MachineCaps, false)
	if !in.HasAccount {
		for k := range caps {
			if CapabilityLevel(k) == "tool_account" {
				caps[k] = CodedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, "tool_account", domain.NoticeNoAccountAttached)
			}
		}
	} else {
		applyCapabilityScopeDeclaration(caps, "tool_account", in.AccountCaps, false)
	}

	sessionDeclared := applyCapabilityScopeDeclaration(caps, "session", in.SessionCaps, true)

	// Connector-inferred push wake applies only when the declaration did not settle
	// odea/session.wake.push, so explicit refusals such as IDE_TURN stay.
	if !sessionDeclared["odea/session.wake.push"] && in.Deliverer != nil && *in.Deliverer == "connector" {
		caps["odea/session.wake.push"] = PresentCapabilityEntry("session")
	}
	return caps, declObj, sourceVal
}

func CapabilityLevel(key string) string {
	switch key {
	case "odea/host.session.spawn", "odea/session.terminate", "odea/session.effort.set", "odea/host.sessions.list", "odea/host.models.list",
		"odea/host.credential.inject", "odea/host.tool.update":
		return "installation"
	case "odea/host.fs.browse":
		return "machine"
	case "odea/account.quota.read", "odea/account.balance.read", "odea/account.slots.read":
		return "tool_account"
	default:
		return "session"
	}
}

func DerefInt64Ptr(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
