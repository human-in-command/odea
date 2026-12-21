package httpx

import (
	"encoding/json"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// CapabilityEntryJSON describes one resolved capability entry for a machine,
// installation, or session.
type CapabilityEntryJSON struct {
	State domain.CapabilityAnswerState `json:"state"`
	Kind  domain.CapabilityEntryKind   `json:"kind"`
	// The connector's free text; null when the server decided (see reason_code).
	Reason *string `json:"reason"`
	// The notice code the server decided (no_active_connector, not_declared, no_connector_host, session_ended, no_account_attached, tool_to_confirm, tool_excluded); null otherwise.
	ReasonCode  *string                  `json:"reason_code"`
	Level       domain.CapabilityLevel   `json:"level"`
	Via         *string                  `json:"via,omitempty"`
	Reliability *domain.QuotaReliability `json:"reliability,omitempty"`
	Precision   *string                  `json:"precision,omitempty"`
	Modes       json.RawMessage          `json:"modes,omitempty"`
}

// CapabilityDeclarationJSON is the connector declaration metadata on a session.
// contract, declared_at, tool and version are null when unset.
type CapabilityDeclarationJSON struct {
	Contract   json.RawMessage `json:"contract"`
	DeclaredAt *string         `json:"declared_at"`
	Tool       *string         `json:"tool"`
	Version    *string         `json:"version"`
}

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

// ReasonText is the reason as text; "" when it is null or not a string.
func (e CapabilityEntryJSON) ReasonText() string {
	if e.Reason == nil {
		return ""
	}
	return *e.Reason
}

// BuildPresentCapabilityEntryFromRaw parses a present capability entry from raw declaration JSON.
func BuildPresentCapabilityEntryFromRaw(key string, rawVal json.RawMessage) CapabilityEntryJSON {
	entry := PresentCapabilityEntry(CapabilityLevel(key))
	var vm map[string]json.RawMessage
	if json.Unmarshal(rawVal, &vm) != nil || vm == nil {
		return entry
	}
	if via := StringFromRawMap(vm, "via"); via != "" {
		entry.Via = &via
	}
	if rel := NormalizeReliability(StringFromRawMap(vm, "reliability", "fiabilite")); rel != "" {
		r := domain.QuotaReliability(rel)
		entry.Reliability = &r
	}
	if prec := StringFromRawMap(vm, "precision"); prec != "" {
		entry.Precision = &prec
	}
	if rawModes, ok := vm["modes"]; ok && string(rawModes) != "null" {
		entry.Modes = rawModes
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

// ResolveMissingCapabilityKindFromRaw determines the absence kind of a missing capability.
func ResolveMissingCapabilityKindFromRaw(key, reason string, missingKinds, missingCodes map[string]json.RawMessage) apiv3.CapabilityAbsenceKind {
	if raw, ok := missingKinds[key]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if k := apiv3.NormalizeCapabilityAbsenceKind(s); k != "" {
				return k
			}
		}
	}
	if raw, ok := missingCodes[key]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if code := apiv3.NormalizeQuotaReadCode(s); code != "" {
				if code == apiv3.QuotaReadUnmeasured {
					return apiv3.CapabilityUnsupported
				}
				return apiv3.CapabilityUnavailable
			}
		}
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

// ExtractDeclarationMaps extracts the host, present, and missing maps from raw declaration JSON.
func ExtractDeclarationMaps(raw []byte) (hostMap, presentMap, missingMap map[string]json.RawMessage) {
	hostMap, presentMap, missingMap, _, _ = extractDeclarationParts(raw)
	return hostMap, presentMap, missingMap
}

func extractDeclarationParts(raw []byte) (hostMap, presentMap, missingMap, missingKindsMap, missingCodesMap map[string]json.RawMessage) {
	if len(raw) == 0 {
		return nil, nil, nil, nil, nil
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil || len(root) == 0 {
		return nil, nil, nil, nil, nil
	}
	hostMap = root
	if nested := RawSubMap(root, "poste", "host"); nested != nil {
		hostMap = nested
	}
	presentMap = RawSubMap(hostMap, "present", "presentes")
	missingMap = RawSubMap(hostMap, "missing", "absentes")
	missingKindsMap = RawSubMap(hostMap, "missing_kinds")
	missingCodesMap = RawSubMap(hostMap, "missing_codes")
	return hostMap, presentMap, missingMap, missingKindsMap, missingCodesMap
}

// InferMissingCapabilityKind classifies a free-text absence reason.
func InferMissingCapabilityKind(reason string) apiv3.CapabilityAbsenceKind {
	return domain.InferMissingCapabilityKind(reason)
}

func applyCapabilityScopeDeclaration(caps map[string]CapabilityEntryJSON, scope string, raw []byte, allowAnyScope bool) (declaredKeys map[string]bool) {
	declaredKeys = make(map[string]bool)
	_, presentMap, missingMap, missingKindsMap, missingCodesMap := extractDeclarationParts(raw)
	for k, rawVal := range presentMap {
		if !allowAnyScope && CapabilityLevel(k) != scope {
			continue
		}
		declaredKeys[k] = true
		caps[k] = BuildPresentCapabilityEntryFromRaw(k, rawVal)
	}
	for k, rawVal := range missingMap {
		if !allowAnyScope && CapabilityLevel(k) != scope {
			continue
		}
		declaredKeys[k] = true
		var reason string
		_ = json.Unmarshal(rawVal, &reason)
		kind := ResolveMissingCapabilityKindFromRaw(k, reason, missingKindsMap, missingCodesMap)
		caps[k] = AbsentCapabilityEntry(string(kind), reason, CapabilityLevel(k))
	}
	return declaredKeys
}

func rawKeyNonNull(m map[string]json.RawMessage, keys ...string) bool {
	for _, k := range keys {
		if raw, ok := m[k]; ok && len(raw) > 0 && string(raw) != "null" {
			return true
		}
	}
	return false
}

// ExtractCapabilitiesDeclarationMeta extracts connector declaration metadata from session capabilities JSON.
func ExtractCapabilitiesDeclarationMeta(sessionCaps []byte) (*CapabilityDeclarationJSON, *string) {
	hostMap, presentMap, missingMap := ExtractDeclarationMaps(sessionCaps)
	if hostMap == nil {
		return nil, nil
	}
	toolVal := StringFromRawMap(hostMap, "tool", "outil")
	verVal := StringFromRawMap(hostMap, "version")
	declAt := StringFromRawMap(hostMap, "declared_at", "declare_le")
	contractVal := hostMap["contract"]
	if len(contractVal) == 0 || string(contractVal) == "null" {
		contractVal = hostMap["contrat"]
	}
	if toolVal != "" || verVal != "" || declAt != "" || presentMap != nil || missingMap != nil || rawKeyNonNull(hostMap, "missing", "absentes") {
		return &CapabilityDeclarationJSON{
			Contract:   contractVal,
			DeclaredAt: NullableStrPtr(declAt),
			Tool:       NullableStrPtr(toolVal),
			Version:    NullableStrPtr(verVal),
		}, PtrOf("connector")
	}
	return nil, nil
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
	case "odea/host.session.spawn", "odea/session.terminate", "odea/session.effort.set", "odea/host.sessions.list", "odea/host.models.list":
		return "installation"
	case "odea/host.fs.browse":
		return "machine"
	case "odea/account.quota.read":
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
