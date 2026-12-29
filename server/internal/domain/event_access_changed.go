package domain

import "strings"

type AccessChangedEvent struct {
	Actor EventActor   `json:"actor"`
	From  ThreadAccess `json:"from"`
	To    ThreadAccess `json:"to"`
}

func (AccessChangedEvent) Kind() EventKind { return EventKindAccessChanged }
func (AccessChangedEvent) threadEvent()    {}

func (e AccessChangedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || !e.From.Valid() || !e.To.Valid() || e.From == e.To {
		return ErrIncompleteEvent
	}
	return nil
}
