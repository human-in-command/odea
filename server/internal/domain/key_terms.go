package domain

import (
	"math"

	"odea/shared/apiv3"
)

const maxCreditPerMonthUSD = 1_000_000

type KeyTerms struct {
	UnusedCredit UnusedCredit
	AtZero       AtZero

	CreditPerMonthUSD *float64
	CreditRenewsOn    *string
}

func CheckKeyTerms(acc ToolAccount, terms KeyTerms) *Refusal {
	if !IsAPIAccount(acc) {
		return InvalidInput(apiv3.CodeInvalidField,
			"Only an API key has these two choices.",
			"Pick an API key among the subscriptions.")
	}
	if terms.UnusedCredit != "" && !terms.UnusedCredit.Valid() {
		return InvalidInput(apiv3.CodeInvalidField, "unused_credit is not valid.", "Send lost, kept or null.")
	}
	if terms.AtZero != "" && !terms.AtZero.Valid() {
		return InvalidInput(apiv3.CodeInvalidField, "at_zero is not valid.", "Send stops, bills or null.")
	}
	if amount := terms.CreditPerMonthUSD; amount != nil && (math.IsNaN(*amount) || *amount < 0 || *amount > maxCreditPerMonthUSD) {
		return InvalidInput(apiv3.CodeInvalidField, "credit_per_month_usd is not valid.", "Send an amount above 0 or null.")
	}
	if date := terms.CreditRenewsOn; date != nil && *date != "" && !validRenewalDate(*date) {
		return InvalidInput(apiv3.CodeInvalidField, "credit_renews_on is not a date.", "Send YYYY-MM-DD or null.")
	}
	return nil
}
