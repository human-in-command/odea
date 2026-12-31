package ui

import (
	"time"

	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type quotaKeyEntrustment struct {
	State     apiv3.CredentialEntrustmentState    `json:"state"`
	Failure   *apiv3.CredentialEntrustmentFailure `json:"failure"`
	Machine   string                              `json:"machine"`
	ExpiresAt time.Time                           `json:"expires_at"`
}

func quotaKeyEntrustmentJSON(row *uiports.UIQuotaKeyEntrustment) *quotaKeyEntrustment {
	if row == nil {
		return nil
	}
	out := &quotaKeyEntrustment{
		State: apiv3.CredentialEntrustmentState(row.State), Machine: row.Machine, ExpiresAt: row.ExpiresAt.UTC(),
	}
	if row.Failure != "" {
		out.Failure = new(apiv3.CredentialEntrustmentFailure(row.Failure))
	}
	return out
}
