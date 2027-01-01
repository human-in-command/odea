package domain

import "odea/shared/apiv3"

type OwnerThreadEntrant struct {
	AccountID int64
	IsPerson  bool
	IsGuest   bool
}

func RefuseOutsideInOwnerThread(reservedTo int64, entrant OwnerThreadEntrant) *Refusal {
	if reservedTo == 0 || (!entrant.IsGuest && (entrant.IsPerson || entrant.AccountID == reservedTo)) {
		return nil
	}
	return Forbidden(apiv3.CodeOutOfScope,
		"This thread is reserved for its owner: neither a guest nor an agent of someone else can enter it.",
		"Use another thread for this exchange.")
}
