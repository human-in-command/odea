package apiv3

import "slices"

type UnusedCredit string

const (
	UnusedCreditLost UnusedCredit = "lost"
	UnusedCreditKept UnusedCredit = "kept"
)

func AllUnusedCredits() []UnusedCredit {
	return []UnusedCredit{UnusedCreditLost, UnusedCreditKept}
}

func (credit UnusedCredit) Valid() bool {
	return slices.Contains(AllUnusedCredits(), credit)
}
