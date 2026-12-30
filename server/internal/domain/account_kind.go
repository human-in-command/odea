package domain

import (
	"time"

	"odea/shared/apiv3"
)

// AccountKind says what an account is for. It is fixed at creation (ADR 0004).
type AccountKind string

const (
	AccountKindPerson         AccountKind = "person"
	AccountKindAdministration AccountKind = "administration"
)

// AdministrationSessionTTL is how long an administration account stays signed in.
const AdministrationSessionTTL = 12 * time.Hour

func AllAccountKinds() []AccountKind {
	return []AccountKind{AccountKindPerson, AccountKindAdministration}
}

func (k AccountKind) Valid() bool { return inList(k, AllAccountKinds()) }

// Opens reports whether an account of this kind may enter area. For an
// administration account, an area that is not named here is closed.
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

// AreaRefusal returns why an account of this kind may not enter area, or nil.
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

// KnownToOthers is false when others are answered as if the account did not exist.
func (k AccountKind) KnownToOthers() bool { return k != AccountKindAdministration }

// SessionTTL is how long a browser stays signed in to an account of this kind.
func (k AccountKind) SessionTTL() time.Duration {
	if k == AccountKindAdministration {
		return AdministrationSessionTTL
	}
	return BrowserSessionTTL
}
