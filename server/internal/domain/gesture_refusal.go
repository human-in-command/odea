package domain

import "odea/shared/apiv3"

func (answer StructureAnswer) GestureRefusal() *Refusal {
	switch answer.Verdict {
	case StructureVerdictNo:
		return Conflict(apiv3.CodeStructureRefuses, answer.Why, answer.WhatToDo)
	case StructureVerdictAgreement:
		return Conflict(apiv3.CodeStructureAgreement, answer.Why, answer.WhatToDo)
	case StructureVerdictYes:
	}
	return nil
}
