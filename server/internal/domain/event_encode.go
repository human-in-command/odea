package domain

import (
	"fmt"
	"strings"
)

func EncodeEventFields(ev ThreadEvent) (event string, data []byte, err error) {
	kind, raw, err := EncodeThreadEvent(ev)
	if err != nil {
		return "", nil, err
	}
	return string(kind), raw, nil
}

func AgentEventActor(name string) EventActor {
	return EventActor{Kind: EventActorAgent, Name: strings.TrimSpace(name)}
}

func HumanEventActor(name string) EventActor {
	return EventActor{Kind: EventActorHuman, Name: strings.TrimSpace(name)}
}

const SystemEventActorName = "Odea"

func SystemEventActor() EventActor {
	return EventActor{Kind: EventActorSystem, Name: SystemEventActorName}
}

func EventActorOf(actor Actor, name string) EventActor {
	if strings.TrimSpace(name) == "" {
		return SystemEventActor()
	}
	if actor.Kind == ActorOperator {
		return HumanEventActor(name)
	}
	return AgentEventActor(name)
}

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

func NamedEventActor(kind, name string) EventActor {
	k, ok := ParseEventActorKind(kind)
	if !ok {
		k = EventActorAgent
	}
	return EventActor{Kind: k, Name: strings.TrimSpace(name)}
}

func ChainRefusalsOf(refusals []RefusalEntry) []ChainRefusal {
	out := make([]ChainRefusal, 0, len(refusals))
	for _, r := range refusals {
		out = append(out, ChainRefusal{Cause: r.Cause, Label: r.Label, Provider: r.Provider})
	}
	return out
}
