package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

type CredentialLeaseFacts struct {
	Request         apiv3.CredentialLeaseRequest
	Account         ToolAccount
	MachineID       int64
	MachineAllowed  bool
	Installations   []Installation
	Action          *Action
	ActionMachineID int64
	Session         *SessionDetail
	ReadingSlot     bool
}

func CheckCredentialLeaseRequest(request apiv3.CredentialLeaseRequest) *Refusal {
	problem := func(name, text string) *Refusal {
		return InvalidInput(apiv3.CodeInvalidField, "The credential lease request is incomplete.",
			"Send the purpose, with the action of a launch or a probe, or the session of a wake-up.",
			apiv3.FieldProblem{Name: name, Problem: text})
	}
	runsTool := request.Purpose == apiv3.CredentialLeaseLaunch || request.Purpose == apiv3.CredentialLeaseWake
	switch {
	case !request.Purpose.Valid():
		return problem("purpose", "must be launch, wake, quota_read or probe")
	case runsTool && strings.TrimSpace(request.Tool) == "":
		return problem("tool", "required to launch or wake")
	case request.Purpose == apiv3.CredentialLeaseWake && request.SessionID <= 0:
		return problem("session_id", "required to wake")
	case (request.Purpose == apiv3.CredentialLeaseLaunch || request.Purpose == apiv3.CredentialLeaseProbe) && request.ActionID <= 0:
		return problem("action_id", "required to launch or probe")
	}
	return nil
}

func CheckCredentialLease(facts CredentialLeaseFacts) *Refusal {
	acc := WithSubscriptionAccess(facts.Account)
	runsTool := facts.Request.Purpose == apiv3.CredentialLeaseLaunch || facts.Request.Purpose == apiv3.CredentialLeaseWake
	switch {
	case acc.EndedAt != nil:
		return ExplicitAccountNotFoundRefusal(acc.ID)
	case acc.Suspended:
		return SuspendedRefusal(acc.Provider, facts.Request.Tool)
	case acc.AccessMode != AccessModeAPIKey || acc.CredentialCustody != CredentialCustodyOdeaManaged:
		return leaseRefusal(acc, "Odea keeps no key for it", "Use the key kept on the machine.")
	case acc.CredentialState == CredentialStateAbsent:
		return leaseRefusal(acc, "it has no key", "Add its key in Subscriptions.")
	case runsTool && acc.CredentialState == CredentialStateRevokedByProvider:
		return leaseRefusal(acc, "the provider refuses its key", "Replace the key in Subscriptions.")
	case !facts.MachineAllowed:
		return leaseRefusal(acc, "it is not allowed on this machine", "Allow the machine for this subscription.")
	case !leaseMatchesNeed(facts, acc):
		return leaseRefusal(acc, "no open launch, session, probe or reading slot of this machine needs its key",
			"Ask for the key only for work Odea gave to this machine on this subscription.")
	case runsTool && !toolReceivesKey(facts, acc):
		return leaseRefusal(acc, "the tool cannot receive its key for one process", "Choose a tool that takes this provider's key.")
	}
	return nil
}

func leaseRefusal(acc ToolAccount, cause, whatToDo string) *Refusal {
	return Conflict(apiv3.CodeAccountCredentialUnavailable,
		fmt.Sprintf("Subscription %q (%s) cannot be used: %s.", acc.Label, acc.Provider, cause), whatToDo)
}

func UnreadableCredentialRefusal(acc ToolAccount) *Refusal {
	return leaseRefusal(acc, "the server can no longer read its key", "Store the key again in Subscriptions.")
}

func leaseMatchesNeed(facts CredentialLeaseFacts, acc ToolAccount) bool {
	switch facts.Request.Purpose {
	case apiv3.CredentialLeaseLaunch:
		return leaseActionRuns(facts, ActionTypeSessionSpawn, acc.ID) && sameTool(launchedTool(facts.Action), facts.Request.Tool)
	case apiv3.CredentialLeaseProbe:
		return leaseActionRuns(facts, apiv3.ActionAccountCredentialProbe, acc.ID)
	case apiv3.CredentialLeaseWake:
		sess := facts.Session
		return sess != nil && sess.EndedAt == nil && sess.MachineID == facts.MachineID &&
			sess.ToolAccountID != nil && *sess.ToolAccountID == acc.ID &&
			sameTool(InferSessionTool(sess.Adapter, sess.AgentType), facts.Request.Tool)
	case apiv3.CredentialLeaseQuotaRead:
		return facts.ReadingSlot
	default:
		return false
	}
}

func leaseActionRuns(facts CredentialLeaseFacts, actionType string, accountID int64) bool {
	act := facts.Action
	return act != nil && act.Type == actionType && act.State == ActionStateInProgress &&
		facts.ActionMachineID == facts.MachineID && act.TargetToolAccountID != nil && *act.TargetToolAccountID == accountID
}

func launchedTool(act *Action) string {
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](act.Parameters)
	return params.Tool
}

func sameTool(left, right string) bool {
	return NormalizeToolAlias(left) != "" && NormalizeToolAlias(left) == NormalizeToolAlias(right)
}

func toolReceivesKey(facts CredentialLeaseFacts, acc ToolAccount) bool {
	for _, inst := range facts.Installations {
		if !sameTool(inst.Tool, facts.Request.Tool) {
			continue
		}
		if takes, _ := installationTakesAccount(inst, acc); takes {
			return true
		}
	}
	return false
}
