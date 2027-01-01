package domain

import "odea/shared/apiv3"

type StructureEditor struct {
	OwnerUserID int64
	SessionID   *int64
}

func StructureEditorOf(actor Actor) (StructureEditor, *Refusal) {
	switch {
	case actor.UserID <= 0:
	case actor.Kind == ActorOperator:
		return StructureEditor{OwnerUserID: actor.UserID}, nil
	case actor.Kind == ActorSession && actor.SessionID > 0:
		return StructureEditor{OwnerUserID: actor.UserID, SessionID: &actor.SessionID}, nil
	}
	return StructureEditor{}, Forbidden(apiv3.CodeAccessDenied,
		"Structures are open to their owner and to the agents of their owner.", "Sign in, or work from an agent session.")
}

func (editor StructureEditor) CheckMayValidate() *Refusal {
	if editor.SessionID == nil {
		return nil
	}
	return Forbidden(apiv3.CodeNotOwner, "Only the owner of a structure validates one of its versions.",
		"Tell the owner which version is ready.")
}
