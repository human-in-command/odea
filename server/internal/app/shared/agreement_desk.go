package shared

import (
	"context"

	"odea/server/internal/domain"
)

type AgreementDesk interface {
	AskAgreement(ctx context.Context, needed domain.NeededAgreement, kept domain.KeptGesture) error
}
