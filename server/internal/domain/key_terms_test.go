package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestCheckKeyTerms(t *testing.T) {
	key := ToolAccount{Type: AccountTypeAPI}
	for _, unused := range append(apiv3.AllUnusedCredits(), "") {
		for _, atZero := range append(apiv3.AllAtZeros(), "") {
			terms := KeyTerms{UnusedCredit: unused, AtZero: atZero}
			if ref := CheckKeyTerms(key, terms); ref != nil {
				t.Errorf("a key refuses %+v: %v", terms, ref)
			}
			for _, accType := range []string{AccountTypeSubscription, AccountTypeLocal} {
				if CheckKeyTerms(ToolAccount{Type: accType}, terms) == nil {
					t.Errorf("a %s account accepts %+v", accType, terms)
				}
			}
		}
	}
	for _, terms := range []KeyTerms{{UnusedCredit: "other"}, {AtZero: "other"}} {
		if CheckKeyTerms(key, terms) == nil {
			t.Errorf("a key accepts %+v", terms)
		}
	}
}

func TestASentCreditAmountIsAboveZeroOrNull(t *testing.T) {
	zero, some := 0.0, 20.0
	if CheckSentCreditAmount(&zero) == nil {
		t.Error("0 is accepted")
	}
	for _, amount := range []*float64{nil, &some} {
		if ref := CheckSentCreditAmount(amount); ref != nil {
			t.Errorf("%v: %s", amount, ref.Why)
		}
	}
}
