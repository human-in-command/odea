package domain

import (
	"time"

	"odea/shared/apiv3"
)

type AccountKind string

const (
	AccountKindPerson         AccountKind = "person"
	AccountKindAdministration AccountKind = "administration"
)

const AdministrationSessionTTL = 12 * time.Hour

func AllAccountKinds() []AccountKind {
	return []AccountKind{AccountKindPerson, AccountKindAdministration}
}

func (k AccountKind) Valid() bool { return inList(k, AllAccountKinds()) }

func (k AccountKind) Opens(area AccountArea) bool {
	if k != AccountKindAdministration {
		return true
	}
	switch area {
	case AccountAreaAdministration, AccountAreaOwnAccount, AccountAreaOrganizations:
		return true
	default:
		return false
	}
}

func (k AccountKind) AreaRefusal(area AccountArea) *Refusal {
	if k.Opens(area) {
		return nil
	}
	return Forbidden(
		apiv3.CodeAdministrationAccount,
		"An administration account only opens the administration, its own account and the organizations.",
		"Sign in with your personal account.",
	)
}

func (k AccountKind) EmailRefusal() *Refusal {
	if k != AccountKindAdministration {
		return nil
	}
	return Forbidden(
		apiv3.CodeAdministrationAccount,
		"An administration account has no e-mail address.",
		"Change only the display name on an administration account.",
	)
}

func (k AccountKind) KnownToOthers() bool { return k != AccountKindAdministration }

func (k AccountKind) SessionTTL() time.Duration {
	if k == AccountKindAdministration {
		return AdministrationSessionTTL
	}
	return BrowserSessionTTL
}
