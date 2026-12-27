package apiv3

import "strings"

type AllowancePayer string

const (
	AllowancePayerFree AllowancePayer = "free"
	AllowancePayerPaid AllowancePayer = "paid"
)

func AllAllowancePayers() []AllowancePayer {
	return []AllowancePayer{AllowancePayerFree, AllowancePayerPaid}
}

func (p AllowancePayer) Valid() bool {
	return p == AllowancePayerFree || p == AllowancePayerPaid
}

func ParseAllowancePayer(raw string) (AllowancePayer, bool) {
	payer := AllowancePayer(strings.ToLower(strings.TrimSpace(raw)))
	return payer, payer.Valid()
}
