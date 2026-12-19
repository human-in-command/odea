package domain

import (
	"fmt"
	"strings"
)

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

// SystemEventActorName is how a line names Odea itself.
const SystemEventActorName = "Odea"

// SystemEventActor is Odea itself acting without a person or an agent.
func SystemEventActor() EventActor {
	return EventActor{Kind: EventActorSystem, Name: SystemEventActorName}
}

// EventActorOf names who an actor is on a thread event: a person signed in to the
// interface is human, anything else is an agent; with no name it is Odea itself.
func EventActorOf(actor Actor, name string) EventActor {
	if strings.TrimSpace(name) == "" {
		return SystemEventActor()
	}
	if actor.Kind == ActorOperator {
		return HumanEventActor(name)
	}
	return AgentEventActor(name)
}

// ReopenedLine is the (event, event_data) pair of a reopened line. A reopening
// nobody gave a reason for keeps no event data, as it always did: the screen then
// shows the line's own text.
func ReopenedLine(actor EventActor, reason string) (string, []byte, error) {
	if strings.TrimSpace(reason) == "" {
		return string(EventKindReopened), nil, nil
	}
	return EncodeEventFields(ReopenedEvent{Actor: actor, Reason: reason})
}

// WakeCadenceLabel describes how often a wake-up fires, for its thread line.
func WakeCadenceLabel(intervalSeconds *int, days string) string {
	if intervalSeconds != nil && *intervalSeconds > 0 {
		if *intervalSeconds%3600 == 0 {
			return fmt.Sprintf("every %dh", *intervalSeconds/3600)
		}
		return fmt.Sprintf("every %dm", *intervalSeconds/60)
	}
	if days = strings.TrimSpace(days); days != "" {
		return "days " + days
	}
	return "once"
}

// NamedEventActor names who acted from the "by" tag a writer holds (agent, human,
// gateway or system) and a display name; an unknown tag is read as an agent.
func NamedEventActor(kind, name string) EventActor {
	k, ok := ParseEventActorKind(kind)
	if !ok {
		k = EventActorAgent
	}
	return EventActor{Kind: k, Name: strings.TrimSpace(name)}
}

// ChainRefusalsOf is the refusals of a launch chain as a thread line carries them.
func ChainRefusalsOf(refusals []RefusalEntry) []ChainRefusal {
	out := make([]ChainRefusal, 0, len(refusals))
	for _, r := range refusals {
		out = append(out, ChainRefusal{Cause: r.Cause, Label: r.Label, Provider: r.Provider})
	}
	return out
}
