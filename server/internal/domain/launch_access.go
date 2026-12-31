package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

type LaunchAccessRequest struct {
	Installation Installation
	Account      ToolAccount
	Access       MachineAccountAccess
	MachineName  string
	Automatic    bool
}

func InstallationBindsAccount(inst Installation, accountID int64) bool {
	if inst.ToolAccountID != nil && *inst.ToolAccountID == accountID {
		return true
	}
	for _, link := range inst.Accounts {
		if link.ToolAccountID == accountID {
			return true
		}
	}
	return false
}

func installationTakesAccount(inst Installation, acc ToolAccount) (takes, declared bool) {
	rules := ReadCapabilities(inst.Capabilities).AcceptedAccess
	managed := acc.CredentialCustody == CredentialCustodyOdeaManaged
	for _, rule := range apiv3.NormalizeAcceptedAccess(rules) {
		if !strings.EqualFold(rule.Provider, strings.TrimSpace(acc.Provider)) || rule.AccessMode != acc.AccessMode {
			continue
		}
		if rule.Delivery == KeyDeliveryPerProcessEnv || !managed && rule.Usable() {
			return true, true
		}
	}
	return false, rules != nil
}

func toolAcceptsAccount(inst Installation, acc ToolAccount) bool {
	takes, declared := installationTakesAccount(inst, acc)
	return takes || !declared && acc.CredentialCustody != CredentialCustodyOdeaManaged
}

// Only the owner's marks keep a subscription out of the automatic choice, never its
// access mode nor who pays (#3248).
func EvaluateLaunchAccess(req LaunchAccessRequest) *Refusal {
	acc := WithSubscriptionAccess(req.Account)
	tool := req.Installation.Tool
	if acc.EndedAt != nil {
		return ExplicitAccountNotFoundRefusal(acc.ID)
	}
	if acc.Suspended {
		return SuspendedRefusal(acc.Provider, tool)
	}
	if req.Automatic && BillsAtZero(acc) {
		return BillsAtZeroRefusal(acc, req.MachineName, tool)
	}
	if req.Automatic && acc.ManualOnly {
		return Conflict(
			apiv3.CodeExplicitAccountRequired,
			fmt.Sprintf("Subscription %q (%s) is kept out of Odea's automatic choice by its owner.", acc.Label, acc.Provider),
			"Name the subscription in the launch, or allow the automatic choice in Subscriptions.",
		).WithLaunchDetails(launchAccessDetails(req))
	}
	if ref := checkToolAcceptsAccount(req, acc); ref != nil {
		return ref
	}
	if req.Access.State == AccessStateReady {
		return nil
	}
	return machineAccessRefusal(req)
}

func checkToolAcceptsAccount(req LaunchAccessRequest, acc ToolAccount) *Refusal {
	if toolAcceptsAccount(req.Installation, acc) {
		return nil
	}
	return Conflict(
		apiv3.CodeInvalidAccount,
		fmt.Sprintf("%s cannot run on subscription %q: it declares no usable %s access to %s.", req.Installation.Tool, acc.Label, acc.AccessMode, acc.Provider),
		"Choose another tool for this subscription, or another subscription for this tool.",
	).WithLaunchDetails(launchAccessDetails(req))
}

func launchAccessDetails(req LaunchAccessRequest) apiv3.LaunchRefusalDetails {
	return apiv3.LaunchRefusalDetails{
		AccountID: new(req.Account.ID),
		Provider:  new(strings.ToLower(strings.TrimSpace(req.Account.Provider))),
		Label:     new(strings.TrimSpace(req.Account.Label)),
		Machine:   new(strings.TrimSpace(req.MachineName)),
		Tool:      new(strings.TrimSpace(req.Installation.Tool)),
	}
}

func machineAccessRefusal(req LaunchAccessRequest) *Refusal {
	code := apiv3.CodeAccountCredentialUnavailable
	if req.Access.State == AccessStateExhausted {
		code = apiv3.CodeAccountExhausted
	}
	cause, whatToDo := accessCause(req.Access.ReasonCode)
	return Conflict(
		code,
		fmt.Sprintf("Subscription %q (%s) cannot be used on machine %q: %s.", req.Account.Label, req.Account.Provider, req.MachineName, cause),
		whatToDo,
	).WithLaunchDetails(launchAccessDetails(req))
}

func accessCause(reason AccessReasonCode) (cause, whatToDo string) {
	switch reason {
	case AccessReasonCredentialMissing:
		return "it has no key", "Add its key in Subscriptions, or choose another subscription."
	case AccessReasonKeyRefusedByProvider:
		return "the provider refuses its key", "Replace the key, or choose another subscription."
	case AccessReasonCreditExhausted:
		return "its credit is used up", "Wait for the credit to return or top it up, or choose another subscription."
	case AccessReasonMachineNotAllowed:
		return "it is not allowed there", "Allow the machine for this subscription, or choose another machine."
	case AccessReasonMachineOffline:
		return "the machine is offline", "Wait until the machine is back, or choose another one."
	case AccessReasonNoInjectableTool:
		return "no tool there can receive its key", "Install a tool that takes this provider's key, or choose another machine."
	case AccessReasonLocalCredentialConflict:
		return "a credential kept on the machine would be used in its place", "Remove that credential from the machine, or choose another machine."
	case AccessReasonLoginMissing, AccessReasonLoginExpired, AccessReasonLoginRefused:
		return "the tool is not signed in", "Sign the tool in again on that machine, or choose another subscription."
	case AccessReasonLocalEndpointOffline:
		return "its local server does not answer", "Start the local server, or choose another subscription."
	case AccessReasonLocalSlotsFull:
		return "its local server has no free slot", "Wait for a session to end, or choose another subscription."
	default:
		return "its state there is not known", "Wait for the machine's next report, or choose another subscription."
	}
}
