package domain

import (
	"math"
	"strconv"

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
		return creditAmountRefusal()
	}
	if date := terms.CreditRenewsOn; date != nil && *date != "" && !validRenewalDate(*date) {
		return InvalidInput(apiv3.CodeInvalidField, "credit_renews_on is not a date.", "Send YYYY-MM-DD or null.")
	}
	return nil
}

func CheckSentCreditAmount(amount *float64) *Refusal {
	if amount != nil && !(*amount > 0) {
		return creditAmountRefusal()
	}
	return nil
}

func creditAmountRefusal() *Refusal {
	return InvalidInput(apiv3.CodeInvalidField, "credit_per_month_usd is not valid.", "Send an amount above 0 or null.")
}

func ProposedKeyCredit(acc ToolAccount, setting apiv3.SubscriptionSetting, value string) (current, asked string, terms KeyTerms, refusal *Refusal) {
	terms = KeyTerms{UnusedCredit: acc.UnusedCredit, AtZero: acc.AtZero}
	current, asked = SettingNoValue, value
	if setting == apiv3.SubscriptionSettingCreditRenewsOn {
		date := ""
		if acc.CreditRenewsOn != "" {
			current = acc.CreditRenewsOn
		}
		if value != SettingNoValue {
			date = value
		}
		terms.CreditRenewsOn = &date
		return current, asked, terms, CheckKeyTerms(acc, terms)
	}
	amount := 0.0
	if acc.CreditPerMonthUSD > 0 {
		current = strconv.FormatFloat(acc.CreditPerMonthUSD, 'f', -1, 64)
	}
	if value != SettingNoValue {
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || !(parsed > 0) {
			return current, asked, terms, InvalidInput(apiv3.CodeInvalidField, "credit_per_month_usd is not valid.", "Send an amount above 0 or none.")
		}
		amount, asked = parsed, strconv.FormatFloat(parsed, 'f', -1, 64)
	}
	terms.CreditPerMonthUSD = &amount
	return current, asked, terms, CheckKeyTerms(acc, terms)
}
