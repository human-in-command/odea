package domain

import "odea/shared/apiv3"

const codeGatewayClosed apiv3.RefusalCode = "gateway_closed"

func RefuseGatewayClosed() *Refusal {
	return Unauthorized(
		codeGatewayClosed,
		"This guest code or token is invalid (already used, expired, revoked, or unknown).",
		"Ask the person who invited you for a new code; they can find or recreate it from the thread.",
	)
}
