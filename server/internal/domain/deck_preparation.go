package domain

import (
	"time"

	"odea/shared/apiv3"
)

type DeckPreparation = apiv3.DeckPreparation

func DeckPreparationOf(deck Deck, now time.Time) *DeckPreparation {
	if DeckState(deck.State) != DeckStateDraft || deck.Audience == "agents" || deck.ArchivedAt != nil {
		return nil
	}
	version := deck.Round
	if version < 1 {
		version = 1
	}
	holds := make(map[int64]bool, len(deck.Blocks))
	for _, b := range deck.Blocks {
		if b.PanelID != nil && b.ArchivedAt == nil {
			holds[*b.PanelID] = true
		}
	}
	var totalPanels, writtenPanels int
	for _, b := range deck.Blocks {
		if b.ArchivedAt != nil {
			continue
		}
		b.HasContents = b.HasContents || holds[b.ID]
		if !isPanel(b) {
			continue
		}
		totalPanels++
		if PanelProgressOf(b, now) == apiv3.PanelWritten {
			writtenPanels++
		}
	}
	return &DeckPreparation{
		Version:       version,
		WrittenPanels: writtenPanels,
		TotalPanels:   totalPanels,
		Agents:        deckAgentCount(deck, now),
	}
}

func deckAgentCount(deck Deck, now time.Time) int {
	agents := make(map[int64]struct{})
	count := func(agentID int64, agentType string) {
		if agentID > 0 && !IsHumanAgentType(agentType) {
			agents[agentID] = struct{}{}
		}
	}
	count(deck.OwnerAgent, deck.Owner.AgentType)
	for _, block := range deck.Blocks {
		if block.ArchivedAt != nil {
			continue
		}
		count(block.CreatedBy, block.Author.AgentType)
		count(block.UpdatedBy, block.UpdatedByActor.AgentType)
		if panelHeld(block, now) {
			count(block.Claim.Writer.AgentID, block.Claim.Writer.AgentType)
		}
	}
	return len(agents)
}

func BlockChangedBeforeAnswer(deck Deck, block Block, seenAt *time.Time) *time.Time {
	if DeckState(deck.State) != DeckStateReady || deck.Audience == "agents" || deck.ReadyAt == nil {
		return nil
	}
	if block.ArchivedAt != nil || IsHumanAgentType(block.UpdatedByActor.AgentType) {
		return nil
	}
	if !block.UpdatedAt.After(*deck.ReadyAt) {
		return nil
	}
	if seenAt != nil && !block.UpdatedAt.After(*seenAt) {
		return nil
	}
	changed := block.UpdatedAt.UTC()
	return &changed
}
