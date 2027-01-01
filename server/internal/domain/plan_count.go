package domain

import (
	"encoding/json"
	"fmt"
)

const planCountUnlimited = "unlimited"

type PlanCount struct {
	AtMost    int
	Unlimited bool
}

func (count PlanCount) Valid() bool {
	if count.Unlimited {
		return count.AtMost == 0
	}
	return count.AtMost >= 0
}

func (count PlanCount) AllowsSeveral() bool { return count.Unlimited || count.AtMost > 1 }

func (PlanCount) WebContractType() string { return "number | 'unlimited'" }

func (*PlanCount) OpenAPIRequestType() string { return "integer|string" }

func (count PlanCount) MarshalJSON() ([]byte, error) {
	if count.Unlimited {
		return json.Marshal(planCountUnlimited)
	}
	return json.Marshal(count.AtMost)
}

func (count *PlanCount) UnmarshalJSON(raw []byte) error {
	if string(raw) == `"`+planCountUnlimited+`"` {
		*count = PlanCount{Unlimited: true}
		return nil
	}
	var atMost int
	if err := json.Unmarshal(raw, &atMost); err != nil {
		return fmt.Errorf("a count is a whole number or %q, not %s", planCountUnlimited, raw)
	}
	*count = PlanCount{AtMost: atMost}
	return nil
}
