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

// UnknownEventName stands for a name no one could give: a typed line always
// names who it speaks of, and a write never fails for want of a name.
const UnknownEventName = "unknown"

// EventName is name trimmed, or UnknownEventName when it is blank.
func EventName(name string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	return UnknownEventName
}

// AgentEventActor is an agent or session named by its handle.
func AgentEventActor(name string) EventActor {
	return EventActor{Kind: EventActorAgent, Name: EventName(name)}
}

// HumanEventActor is a person named by their display name.
func HumanEventActor(name string) EventActor {
	return EventActor{Kind: EventActorHuman, Name: EventName(name)}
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

// ReopenedNoReason is the reason a reopened line carries when nobody gave one:
// the line always names a reason.
const ReopenedNoReason = "no reason given"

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
	return EventActor{Kind: k, Name: EventName(name)}
}

// ChainRefusalsOf is the refusals of a launch chain as a thread line carries them.
func ChainRefusalsOf(refusals []RefusalEntry) []ChainRefusal {
	out := make([]ChainRefusal, 0, len(refusals))
	for _, r := range refusals {
		out = append(out, ChainRefusal{Cause: r.Cause, Label: r.Label, Provider: r.Provider})
	}
	return out
}
