package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

// MissingSubscriptionRefusal refuses a launch whose tool has no subscription
// connected on the machine: it names the missing subscription and where to
// connect one. Same code and field as the generic "not served" refusal.
func MissingSubscriptionRefusal(tool, machine string) *Refusal {
	why := fmt.Sprintf("Tool %q on machine %q has no subscription connected, so it cannot be launched.", tool, machine)
	whatToDo := "Only the human owner can connect a subscription for this tool, on the Subscriptions screen; then launch again."
	return InvalidInput(apiv3.CodeInvalidField, why, whatToDo,
		apiv3.FieldProblem{Name: "tool", Problem: "not served by target machine"},
	)
}
