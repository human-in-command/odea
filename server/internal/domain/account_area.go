package domain

// AccountArea is a part of Odea that an account opens or not.
type AccountArea string

const (
	AccountAreaWork           AccountArea = "work"
	AccountAreaAdministration AccountArea = "administration"
	AccountAreaOwnAccount     AccountArea = "own_account"
	AccountAreaOrganizations  AccountArea = "organizations"
)

func AllAccountAreas() []AccountArea {
	return []AccountArea{AccountAreaWork, AccountAreaAdministration, AccountAreaOwnAccount, AccountAreaOrganizations}
}

func (a AccountArea) Valid() bool { return inList(a, AllAccountAreas()) }
