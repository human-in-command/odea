package connector

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func acceptedAccessDeclared(tool contract.Tool) *[]apiv3.AcceptedAccess {
	declared, ok := tool.(contract.AccessCapabilities)
	if !ok {
		return nil
	}
	rules := declared.AcceptedAccess()
	return &rules
}
