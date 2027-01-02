package domain

import "odea/shared/apiv3"

type CrewWakeupAccess struct {
	OwnerUserID int64
	Mode        CrewMode
	Removed     bool
}

func CheckPlanWakeupWithdraw(actor Actor, access CrewWakeupAccess) *Refusal {
	if access.Removed {
		return nil
	}
	if actor.UserID <= 0 || actor.UserID != access.OwnerUserID || actor.Kind == ActorGateway || actor.GatewayID != 0 || IsGatewayAgentType(actor.AgentType) {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"You cannot withdraw this scheduled wake-up.",
			"Ask the owner to withdraw it.",
		)
	}
	if actor.Kind != ActorOperator && access.Mode == CrewBlocks {
		return Conflict(
			apiv3.CodeStructureRefuses,
			"This crew blocks withdrawing a wake-up scheduled by its structure.",
			"Propose a change to the structure, or ask the owner to withdraw it.",
		)
	}
	return nil
}
