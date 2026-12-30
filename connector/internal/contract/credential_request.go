package contract

import "odea/shared/apiv3"

type CredentialRequest struct {
	ToolAccountID int64
	Purpose       apiv3.CredentialLeasePurpose
	ActionID      int64
	SessionID     int64
	Tool          string
}
