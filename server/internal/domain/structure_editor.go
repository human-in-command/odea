package domain

import "odea/shared/apiv3"

type StructureEditor struct {
	OwnerUserID int64
	SessionID   *int64
	Actor       Actor
}

func StructureEditorOf(actor Actor) (StructureEditor, *Refusal) {
	switch {
	case actor.UserID <= 0:
	case actor.Kind == ActorOperator:
		return StructureEditor{OwnerUserID: actor.UserID, Actor: actor}, nil
	case actor.Kind == ActorSession && actor.SessionID > 0:
		return StructureEditor{OwnerUserID: actor.UserID, SessionID: &actor.SessionID, Actor: actor}, nil
	}
	return StructureEditor{}, Forbidden(apiv3.CodeAccessDenied,
		"Structures are open to their owner and to the agents of their owner.", "Sign in, or work from an agent session.")
}
