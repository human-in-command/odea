package domain

import (
	"net/http"

	"odea/shared/apiv3"
)

const (
	JournalDefaultLimit = 100
	JournalMaxLimit     = 200
)

type JournalSelection struct {
	AllOrganizations bool
	OrganizationIDs  []int64
	SignIns          bool
	Actions          []AuditAction
}

func PlanJournalSelection(reader JournalReader, filter JournalKind) (JournalSelection, error) {
	if filter != "" && !filter.Valid() {
		return JournalSelection{}, NewRefusal(http.StatusBadRequest, apiv3.CodeInvalidField,
			"kind is not a kind of journal entry.", "Send one of the journal kinds, or leave kind out.").
			WithFields(apiv3.FieldProblem{Name: "kind", Problem: "unknown kind"})
	}
	if !reader.PlatformAdmin && len(reader.OwnedOrganizationIDs) == 0 {
		return JournalSelection{}, Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"The journal is open to the platform administrator and to organization owners.",
			"Authenticate as one of them and retry.",
		)
	}
	selection := JournalSelection{
		AllOrganizations: reader.PlatformAdmin,
		OrganizationIDs:  reader.OwnedOrganizationIDs,
		SignIns:          reader.PlatformAdmin && (filter == "" || filter == JournalKindSignIn),
		Actions:          []AuditAction{},
	}
	for _, kind := range AllAdministrationKinds() {
		if filter == "" || filter == kind {
			selection.Actions = append(selection.Actions, kind.AuditActions()...)
		}
	}
	return selection, nil
}
