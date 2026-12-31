package domain

import "odea/shared/apiv3"

type KeyTerms struct {
	UnusedCredit UnusedCredit
	AtZero       AtZero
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
	return nil
}
