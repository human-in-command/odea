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

// PresentCapabilityEntry is a declared capability: reason null, at its level.
func PresentCapabilityEntry(level string) CapabilityEntryJSON {
	return CapabilityEntryJSON{State: domain.CapabilityAnswerYes, Kind: domain.CapabilityEntryKindYes, Level: domain.CapabilityLevel(level)}
}

// AbsentCapabilityEntry is an absent capability with its reason as text.
func AbsentCapabilityEntry(kind, reason, level string) CapabilityEntryJSON {
	return MissingCapabilityEntry(kind, UnescapedJSON(reason), level)
}

// CodedAbsentCapabilityEntry is an absent capability the server decided: the code travels
// alone and reason is null.
func CodedAbsentCapabilityEntry(kind apiv3.CapabilityAbsenceKind, level string, code domain.NoticeCode) CapabilityEntryJSON {
	return CapabilityEntryJSON{State: domain.CapabilityAnswerNo, Kind: domain.CapabilityEntryKind(kind), ReasonCode: PtrOf(string(code)), Level: domain.CapabilityLevel(level)}
}

// BuildPresentCapabilityEntryFromRaw parses a present capability entry from raw declaration JSON.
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

// MissingCapabilityEntry is the entry of an absent capability: when the connector's reason
// is a tool decision code, the code travels alone and reason is null; otherwise reason is the
// connector's free text.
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

// DeclaredAbsentEntry is the entry of a capability a stored document says is
// absent.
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

// CapsToRawMap serializes resolved capability entries to raw JSON messages.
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

// RewriteCapabilityReasonNotDeclared rewrites no_active_connector codes to not_declared.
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

// DefaultSessionCapabilities is the capability table of a session before any
// declaration: every known capability absent, at its own level.
func DefaultSessionCapabilities() map[string]CapabilityEntryJSON {
	out := make(map[string]CapabilityEntryJSON, len(DefaultSessionCapabilityKeys))
	for _, k := range DefaultSessionCapabilityKeys {
		out[k] = CodedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, CapabilityLevel(k), domain.NoticeNoActiveConnector)
	}
	return out
}

// declarationBlock reads a column's declaration: its nested host block when
// there is one.
func declarationBlock(raw []byte) apiv3.Capabilities {
	caps := domain.ReadCapabilities(raw)
	if caps.Host != nil {
		return *caps.Host
	}
	return caps
}

// ExtractDeclarationMaps extracts the present and missing maps from raw declaration JSON.
func ExtractDeclarationMaps(raw []byte) (present map[string]json.RawMessage, missing map[string]string) {
	block := declarationBlock(raw)
	return block.Present, block.MissingReasons()
}

// InferMissingCapabilityKind classifies a free-text absence reason.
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

// ExtractCapabilitiesDeclarationMeta extracts connector declaration metadata from session capabilities JSON.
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

// BuildSessionEffectiveCapabilitiesFull resolves effective capabilities across
// installation, machine, tool_account, and session scopes.
func BuildSessionEffectiveCapabilitiesFull(in EffectiveCapabilitiesInput) (map[string]CapabilityEntryJSON, *CapabilityDeclarationJSON, *string) {
	caps := DefaultSessionCapabilities()
	declObj, sourceVal := ExtractCapabilitiesDeclarationMeta(in.SessionCaps)

	// Ended sessions have zero effective capabilities.
	if in.EndedAt != nil {
		for k := range caps {
			caps[k] = CodedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, "session", domain.NoticeSessionEnded)
		}
		return caps, declObj, sourceVal
	}

	// Apply the 3 parent scopes first: installation, machine, tool_account.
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

	// Apply session-level declaration (also honors any keys explicitly declared on the session row).
	sessionDeclared := applyCapabilityScopeDeclaration(caps, "session", in.SessionCaps, true)

	// Only fall back to connector-inferred push wake when the connector's session
	// declaration did not already settle odea/session.wake.push (preserving
	// explicit wake refusals such as IDE_TURN "receives on the next IDE turn").
	if !sessionDeclared["odea/session.wake.push"] && in.Deliverer != nil && *in.Deliverer == "connector" {
		caps["odea/session.wake.push"] = PresentCapabilityEntry("session")
	}
	return caps, declObj, sourceVal
}

// CapabilityLevel returns the owning scope level of a capability key.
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

// DerefInt64Ptr returns the dereferenced value of p or 0 when nil.
func DerefInt64Ptr(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
