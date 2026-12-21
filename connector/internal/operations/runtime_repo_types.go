package operations

import (
	"encoding/json"
)

// -- repositories / projects --

type projectListResponse struct {
	Items                 laxSlice[projectItem] `json:"items"`
	ConfidentialityNotice laxString             `json:"confidentiality_notice"`
}

type projectItem struct {
	absent                bool
	ID                    strictInt                    `json:"id"`
	DisplayName           laxString                    `json:"display_name"`
	Status                laxString                    `json:"status"`
	CurrentVersion        strictInt                    `json:"current_version"`
	Mark                  laxString                    `json:"mark"`
	MarkReason            laxString                    `json:"mark_reason"`
	MarkBy                laxString                    `json:"mark_by"`
	Stale                 laxBool                      `json:"stale"`
	CanonicalKey          laxString                    `json:"canonical_key"`
	ClientZDR             json.RawMessage              `json:"client_zdr"`
	Sheet                 *projectSheet                `json:"sheet"`
	SheetRaw              *orderedMap[json.RawMessage] `json:"-"`
	Mandate               *projectMandate              `json:"mandate"`
	ActiveAgents          laxSlice[projectActiveAgent] `json:"active_agents"`
	Presences             laxSlice[projectPresence]    `json:"presences"`
	ConfidentialityNotice laxString                    `json:"confidentiality_notice"`
}

func (p *projectItem) UnmarshalJSON(data []byte) error {
	type rawProject projectItem
	if err := unmarshalObjectOrAbsent(data, (*rawProject)(p), &p.absent); err != nil {
		return err
	}
	if !p.absent {
		var wrapper struct {
			Sheet json.RawMessage `json:"sheet"`
		}
		if json.Unmarshal(data, &wrapper) == nil && isJSONObjectRaw(wrapper.Sheet) {
			var om orderedMap[json.RawMessage]
			if json.Unmarshal(wrapper.Sheet, &om) == nil {
				p.SheetRaw = &om
			}
		}
	}
	return nil
}

func (p *projectItem) present() bool { return !p.absent }

type projectSheet struct {
	absent           bool
	Title            laxString                  `json:"title"`
	Mission          laxString                  `json:"mission"`
	Purpose          laxString                  `json:"purpose"`
	WhatToAsk        laxSlice[laxString]        `json:"what_to_ask"`
	Responsibilities laxString                  `json:"responsibilities"`
	OutOfScope       laxSlice[laxString]        `json:"out_of_scope"`
	References       laxSlice[projectReference] `json:"references"`
	ProjectKey       laxString                  `json:"project_key"`
	Status           laxString                  `json:"status"`
}

func (s *projectSheet) UnmarshalJSON(data []byte) error {
	type rawSheet projectSheet
	return unmarshalObjectOrAbsent(data, (*rawSheet)(s), &s.absent)
}

type projectReference struct {
	absent            bool
	Topic             laxString `json:"topic"`
	TargetDisplayName laxString `json:"target_display_name"`
}

func (r *projectReference) UnmarshalJSON(data []byte) error {
	type rawRef projectReference
	return unmarshalObjectOrAbsent(data, (*rawRef)(r), &r.absent)
}

func (r *projectReference) present() bool { return !r.absent }

type projectMandate struct {
	absent     bool
	Active     laxBool   `json:"active"`
	Scope      laxString `json:"scope"`
	Exceptions laxString `json:"exceptions"`
	GrantedBy  laxString `json:"granted_by"`
	GrantedAt  laxString `json:"granted_at"`
}

func (m *projectMandate) UnmarshalJSON(data []byte) error {
	type rawMandate projectMandate
	return unmarshalObjectOrAbsent(data, (*rawMandate)(m), &m.absent)
}

type projectActiveAgent struct {
	absent bool
	Handle laxString `json:"handle"`
}

func (a *projectActiveAgent) UnmarshalJSON(data []byte) error {
	type rawAgent projectActiveAgent
	return unmarshalObjectOrAbsent(data, (*rawAgent)(a), &a.absent)
}

func (a *projectActiveAgent) present() bool { return !a.absent }

type projectPresence struct {
	absent        bool
	Machine       laxString       `json:"machine"`
	Path          laxString       `json:"path"`
	Role          laxString       `json:"role"`
	ArchivedAt    laxString       `json:"archived_at"`
	MachineOnline json.RawMessage `json:"machine_online"`
	Online        json.RawMessage `json:"online"`
}

func (p *projectPresence) UnmarshalJSON(data []byte) error {
	type rawPresence projectPresence
	return unmarshalObjectOrAbsent(data, (*rawPresence)(p), &p.absent)
}

func (p *projectPresence) present() bool { return !p.absent }

type sheetCheckResponse struct {
	OK     laxBool                   `json:"ok"`
	Issues laxSlice[sheetCheckIssue] `json:"issues"`
}

type sheetCheckIssue struct {
	absent     bool
	Field      laxString `json:"field"`
	Message    laxString `json:"message"`
	Suggestion laxString `json:"suggestion"`
}

func (i *sheetCheckIssue) UnmarshalJSON(data []byte) error {
	type rawIssue sheetCheckIssue
	return unmarshalObjectOrAbsent(data, (*rawIssue)(i), &i.absent)
}

func (i *sheetCheckIssue) present() bool { return !i.absent }

type projectSameResponse struct {
	AbsorbedID          laxString    `json:"absorbed_id"`
	AbsorbedDisplayName laxString    `json:"absorbed_display_name"`
	Kept                *projectKept `json:"kept"`
}

type projectKept struct {
	absent      bool
	ID          laxString `json:"id"`
	DisplayName laxString `json:"display_name"`
}

func (k *projectKept) UnmarshalJSON(data []byte) error {
	type rawKept projectKept
	return unmarshalObjectOrAbsent(data, (*rawKept)(k), &k.absent)
}

type projectUnmergeResponse struct {
	Restored *projectKept `json:"restored"`
}

type whoHandlesResponse struct {
	Results               laxSlice[whoHandlesHit] `json:"results"`
	ConfidentialityNotice laxString               `json:"confidentiality_notice"`
	Hint                  laxString               `json:"hint"`
}

type whoHandlesHit struct {
	absent      bool
	MatchKind   laxString                 `json:"match_kind"`
	DisplayName laxString                 `json:"display_name"`
	Mission     laxString                 `json:"mission"`
	Machines    laxSlice[projectPresence] `json:"machines"`
}

func (h *whoHandlesHit) UnmarshalJSON(data []byte) error {
	type rawHit whoHandlesHit
	return unmarshalObjectOrAbsent(data, (*rawHit)(h), &h.absent)
}

func (h *whoHandlesHit) present() bool { return !h.absent }

type meResponse struct {
	Machine laxString `json:"machine"`
}

type projectProposeResponse struct {
	Status      laxString `json:"status"`
	MachineID   strictInt `json:"machine_id"`
	Machine     laxString `json:"machine"`
	Key         laxString `json:"key"`
	Path        laxString `json:"path"`
	Name        laxString `json:"name"`
	State       laxString `json:"state"`
	RequestedAt laxString `json:"requested_at"`
}
