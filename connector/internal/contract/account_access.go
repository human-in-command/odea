package contract

import (
	"strings"

	"odea/shared/apiv3"
)

type AccountAccess struct {
	ToolAccountID     int64
	Provider          string
	AccountKey        string
	AccountType       string
	AccessMode        apiv3.AccessMode
	Payer             apiv3.AllowancePayer
	CredentialCustody apiv3.CredentialCustody
}

func (access AccountAccess) OdeaManaged() bool {
	return access.CredentialCustody == apiv3.CredentialCustodyOdeaManaged
}

func (access AccountAccess) HoldsAPIKey() bool {
	return access.OdeaManaged() || strings.EqualFold(strings.TrimSpace(access.AccountType), string(apiv3.ToolAccountTypeAPI))
}

func (access AccountAccess) FreeOnly() bool {
	if access.OdeaManaged() {
		return access.Payer != apiv3.AllowancePayerPaid
	}
	return !access.HoldsAPIKey()
}

func (l Launch) Access() AccountAccess {
	return AccountAccess{
		ToolAccountID: l.ToolAccountID, Provider: l.Provider, AccountKey: l.AccountKey, AccountType: l.AccountType,
		AccessMode: l.AccessMode, Payer: l.Payer, CredentialCustody: l.CredentialCustody,
	}
}
