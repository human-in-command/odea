package messaging

import (
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func TestWakeupListNamesAgentsLikeTheThreadPage(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const viewer = int64(1)
	cases := []struct {
		label, name, machine, agentType string
		ownerID                         int64
		want                            string
	}{
		{"own agent", "a", "m1", "claude", viewer, "a@m1"},
		{"colleague agent", "x", "m9", "codex", 2, "Pub"},
		{"own human", "h", "m2", "human", viewer, "h@odea"},
		{"human seen by a colleague", "h", "m2", "human", 2, "h@odea"},
		{"guest", "g", "gateway", "guest", 0, "g@gateway"},
	}
	for _, c := range cases {
		agents := map[int64]httpx.AgentIdentityRow{12: {PublicName: "Pub", OwnerUserID: c.ownerID, AgentType: c.agentType}}
		list := wakeupListItem(domain.Wakeup{
			SetByAgent: 12, SetByName: c.name, SetByMachine: c.machine,
			WithdrawnByAgent: 12, WithdrawnByName: c.name, WithdrawnByMachine: c.machine,
			SetByType: c.agentType, WithdrawnByType: c.agentType,
		}, viewer, now, agents, nil)
		page := rawWakeupToJSON(messagingports.RawThreadWakeup{
			SetByAgentID: 12, SetByOwnerID: c.ownerID, SetByType: c.agentType, SetByName: c.name, SetByMachine: c.machine,
		}, viewer, now, agents, nil, nil)
		for field, got := range map[string]*string{"set_by": list.SetBy, "withdrawn_by": list.WithdrawnBy, "page set_by": page.SetBy} {
			if got == nil || *got != c.want {
				t.Errorf("%s: %s = %v, want %q", c.label, field, got, c.want)
			}
		}
	}
}

func TestWakeupListOmitsAnAgentItCannotRead(t *testing.T) {
	t.Parallel()
	got := wakeupListItem(domain.Wakeup{SetByAgent: 12, SetByName: "x", SetByMachine: "m9"}, 1, time.Time{}, nil, nil)
	if got.SetBy != nil || got.WithdrawnBy != nil {
		t.Errorf("set_by = %v, withdrawn_by = %v, want both empty", got.SetBy, got.WithdrawnBy)
	}
}

func TestWakeupOccurrenceLineMasksAColleagueAgent(t *testing.T) {
	t.Parallel()
	_, data, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor: domain.AgentEventActor("x@m9"), HasNumber: true, Number: 3, Text: "b", What: domain.WakeWhatOccurrence,
	})
	if err != nil {
		t.Fatal(err)
	}
	line := domain.Message{Kind: domain.MessageKindSystem, Content: "Wake-up #3 (set by x@m9): b", EventData: data}
	agents := map[int64]httpx.AgentIdentityRow{12: {Name: "x", Machine: "m9", Handle: "x@m9", AgentType: "codex", OwnerUserID: 2, PublicName: "Pub"}}
	masks := httpx.MasksForSystemMessage(line, nil, 1, agents, nil)
	if got := domain.SanitizeSystemText(line.Content, masks); got != "Wake-up #3 (set by Pub): b" {
		t.Errorf("line = %q", got)
	}
}
