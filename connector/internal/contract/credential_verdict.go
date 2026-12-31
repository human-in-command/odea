package contract

import (
	"net/http"

	"odea/shared/apiv3"
)

type CredentialVerdict struct {
	Refused   bool
	Exhausted bool
	Certain   bool
}

func JudgeCredential(status int, cause string) CredentialVerdict {
	kind := ClassifyFailure(cause)
	switch {
	case kind == apiv3.TurnFailureModelGone:
		return CredentialVerdict{}
	case status == http.StatusPaymentRequired:
		return CredentialVerdict{Exhausted: true, Certain: true}
	case status == http.StatusUnauthorized || kind == apiv3.TurnFailureSignIn:
		return CredentialVerdict{Refused: true, Certain: true}
	case status == http.StatusForbidden && kind != apiv3.TurnFailureQuota:
		return CredentialVerdict{Refused: true}
	}
	return CredentialVerdict{}
}
