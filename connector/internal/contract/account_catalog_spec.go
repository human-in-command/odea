package contract

import "odea/shared/apiv3"

type AccountCatalogSpec struct {
	ToolAccountID int64
	Provider      string
	AccountKey    string
	AccountType   string
	AccessMode    apiv3.AccessMode
	Payer         apiv3.AllowancePayer
}

func (spec AccountCatalogSpec) FreeOnly() bool {
	return spec.Payer != apiv3.AllowancePayerPaid || spec.AccessMode == apiv3.AccessModeKeyless
}
