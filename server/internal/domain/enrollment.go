package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// EnrollmentRequest is a validated device-flow enrollment request.
type EnrollmentRequest struct {
	Machine string
	Account string
	Kind    string
}

// NewEnrollmentRequest validates what an enrolling machine asks for: its name,
// then the target account, then the kind.
func NewEnrollmentRequest(machine, account, kind string) (EnrollmentRequest, *Refusal) {
	name, refusal := ValidateMachineName(machine)
	if refusal != nil {
		return EnrollmentRequest{}, refusal
	}
	account = strings.ToLower(strings.TrimSpace(account))
	if len(account) < 1 || len(account) > 63 {
		return EnrollmentRequest{}, InvalidInput(
			apiv3.CodeInvalidAccount,
			"Account login is required for enrollment.",
			"Specify the target account login in the enrollment request.",
			apiv3.FieldProblem{Name: "account", Problem: "must be between 1 and 63 characters"},
		)
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "machine"
	}
	if kind != "machine" && kind != "application" {
		return EnrollmentRequest{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Enrollment kind must be 'machine' or 'application'.",
			"Use kind='machine' or kind='application'.",
			apiv3.FieldProblem{Name: "kind", Problem: "must be machine or application"},
		)
	}
	return EnrollmentRequest{Machine: name, Account: account, Kind: kind}, nil
}

// EnrollmentApprovalRefusal refuses to decide an expired or already decided enrollment.
func EnrollmentApprovalRefusal(enr Enrollment, now time.Time) *Refusal {
	if !enr.ExpiresAt.After(now) {
		return NewRefusal(410, apiv3.CodeExpired,
			"This enrollment request has expired.",
			"Start a new enrollment from the machine.",
		)
	}
	if enr.State != "pending" {
		return Conflict(
			apiv3.CodeAlreadyDecided,
			fmt.Sprintf("Enrollment is already in state %q.", enr.State),
			"No further approval is needed.",
		)
	}
	return nil
}

// EnrollmentTargetAccount returns the account the enrollment names.
func EnrollmentTargetAccount(enr Enrollment) (string, *Refusal) {
	account := strings.ToLower(strings.TrimSpace(enr.Account))
	if account == "" {
		return "", Conflict(
			apiv3.CodeInvalidAccount,
			"This enrollment request does not name the target account.",
			"Deny this code and enroll again with an explicit account login.",
		)
	}
	return account, nil
}

// EnrollmentApproverRefusal keeps an approval to the account the enrollment
// targets. Both logins are already lower-cased.
func EnrollmentApproverRefusal(enr Enrollment, requested, approver string, approverID int64) *Refusal {
	if approver == "" || requested != approver {
		return Conflict(
			apiv3.CodeNotSameAccount,
			fmt.Sprintf("This enrollment request targets account %q, not %q.", requested, approver),
			"Deny this code; the target account must install its own machine.",
		)
	}
	if enr.OwnerUserID != nil && approverID > 0 && *enr.OwnerUserID != approverID {
		return Conflict(
			apiv3.CodeNotSameAccount,
			"This enrollment request belongs to another account.",
			"Deny this code; only the named account owner may approve it.",
		)
	}
	return nil
}

// EnrollmentApprovalMachineRefusal refuses an approval onto a known machine that
// cannot take this enrollment.
func EnrollmentApprovalMachineRefusal(existing Machine, target, kind string) *Refusal {
	if existing.IsOperator {
		return OperatorEntryNotEnrollable()
	}
	if existing.Kind != kind {
		return Conflict(
			apiv3.CodeMachineMismatch,
			fmt.Sprintf("Machine %q already exists as %q, whereas this request is for %q.", target, existing.Kind, kind),
			"Approve under a different machine name or deny the request.",
		)
	}
	return nil
}

// EnrollmentExchangeRefusal refuses a token exchange unless the enrollment is
// approved and still valid.
func EnrollmentExchangeRefusal(enr Enrollment, now time.Time) *Refusal {
	if !enr.ExpiresAt.After(now) {
		return NewRefusal(410, apiv3.CodeExpired,
			"This enrollment request has expired.",
			"Start a new enrollment via POST /api/v3/enroll.",
		)
	}
	switch enr.State {
	case "approved":
		return nil
	case "pending":
		return NewRefusal(400, apiv3.CodeAuthorizationPend,
			"Enrollment is still awaiting operator approval.",
			"Wait for an operator to approve the user_code, then poll again.",
		)
	case "rejected":
		return Forbidden(
			apiv3.CodeAccessDenied,
			"This enrollment request was rejected.",
			"Contact an operator if this was unexpected.",
		)
	case "delivered":
		return EnrollmentDeliveredRefusal()
	default:
		return Conflict(
			apiv3.CodeInvalidGrant,
			fmt.Sprintf("Enrollment cannot be exchanged in state %q.", enr.State),
			"Start a new enrollment.",
		)
	}
}

// EnrollmentDeliveredRefusal refuses a second delivery of the same enrollment.
func EnrollmentDeliveredRefusal() *Refusal {
	return Conflict(
		apiv3.CodeCodeUsed,
		"This enrollment token has already been delivered.",
		"Use the previously issued token or start a new enrollment.",
	)
}

// EnrollmentExchangeMachineRefusal refuses to deliver a token to a known machine
// that cannot take this enrollment.
func EnrollmentExchangeMachineRefusal(existing Machine, kind string) *Refusal {
	if existing.IsOperator {
		return OperatorEntryNotEnrollable()
	}
	if existing.Kind != kind {
		return Conflict(
			apiv3.CodeMachineMismatch,
			fmt.Sprintf("Machine %q already exists as %q, whereas this enrollment is for %q.", existing.Name, existing.Kind, kind),
			"Start a new enrollment with a distinct machine name.",
		)
	}
	return nil
}
