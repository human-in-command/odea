package contract

import "odea/shared/apiv3"

type AccountCatalogSpec struct {
	ToolAccountID int64
	Provider      string
	AccountKey    string
	AccountType   string
	AccessMode    apiv3.AccessMode
	Payer         apiv3.AllowancePayer

	CredentialCustody apiv3.CredentialCustody
}

func (spec AccountCatalogSpec) OdeaManaged() bool {
	return spec.CredentialCustody == apiv3.CredentialCustodyOdeaManaged
}

func (spec AccountCatalogSpec) FreeOnly() bool {
	return spec.Payer != apiv3.AllowancePayerPaid || spec.AccessMode == apiv3.AccessModeKeyless
}
