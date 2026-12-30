package apiv3

import "slices"

type CredentialCustody string

const (
	CredentialCustodyOdeaManaged  CredentialCustody = "odea_managed"
	CredentialCustodyExternalTool CredentialCustody = "external_tool"
	CredentialCustodyNone         CredentialCustody = "none"
)

func AllCredentialCustodies() []CredentialCustody {
	return []CredentialCustody{
		CredentialCustodyOdeaManaged,
		CredentialCustodyExternalTool,
		CredentialCustodyNone,
	}
}

func (custody CredentialCustody) Valid() bool {
	return slices.Contains(AllCredentialCustodies(), custody)
}
