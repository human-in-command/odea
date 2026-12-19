package domain

import "strings"

// EncodeEventFields is the (event, event_data) pair a system message is written
// with: the canonical event name and the typed JSON of ev.
func EncodeEventFields(ev ThreadEvent) (event string, data []byte, err error) {
	kind, raw, err := EncodeThreadEvent(ev)
	if err != nil {
		return "", nil, err
	}
	return string(kind), raw, nil
}

// AgentEventActor is an agent or session named by its handle.
func AgentEventActor(name string) EventActor {
	return EventActor{Kind: EventActorAgent, Name: strings.TrimSpace(name)}
}

// HumanEventActor is a person named by their display name.
func HumanEventActor(name string) EventActor {
	return EventActor{Kind: EventActorHuman, Name: strings.TrimSpace(name)}
}

// SystemEventActor is Odea itself acting without a person or an agent.
func SystemEventActor() EventActor {
	return EventActor{Kind: EventActorSystem}
}

// EventActorOf names who an actor is on a thread event: a person signed in to the
// interface is human, anything else is an agent.
func EventActorOf(actor Actor, name string) EventActor {
	if actor.Kind == ActorOperator {
		return HumanEventActor(name)
	}
	return AgentEventActor(name)
}
