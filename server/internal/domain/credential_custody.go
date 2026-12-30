package domain

import "odea/shared/apiv3"

type CredentialCustody = apiv3.CredentialCustody

const (
	CredentialCustodyOdeaManaged  = apiv3.CredentialCustodyOdeaManaged
	CredentialCustodyExternalTool = apiv3.CredentialCustodyExternalTool
	CredentialCustodyNone         = apiv3.CredentialCustodyNone
)

func AllCredentialCustodies() []CredentialCustody { return apiv3.AllCredentialCustodies() }
