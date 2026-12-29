package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const PanelWritingTTL = 2 * time.Hour

type PanelClaim struct {
	SessionID    *int64
	Writer       ActorIdentity
	SessionEnded bool
	Since        *time.Time
	AnnouncedAt  *time.Time
}

func PanelProgressOf(block Block, now time.Time) PanelProgress {
	switch {
	case panelHeld(block, now):
		return apiv3.PanelWriting
	case block.Claim.AnnouncedAt != nil:
		return apiv3.PanelToWrite
	default:
		return apiv3.PanelWritten
	}
}

func panelHeld(block Block, now time.Time) bool {
	claim := block.Claim
	if claim.SessionID == nil || claim.SessionEnded || claim.Since == nil {
		return false
	}
	return now.Sub(*claim.Since) < PanelWritingTTL
}

func PanelHeldByOther(block Block, sessionID int64, now time.Time) bool {
	return panelHeld(block, now) && *block.Claim.SessionID != sessionID
}

func PanelTakenRefusal(writer string, since time.Time) *Refusal {
	takenAt := since.UTC().Format(time.RFC3339)
	return PreFlightRequired(
		apiv3.CodePanelTaken,
		fmt.Sprintf("This panel is being written by %s since %s.", writer, takenAt),
		"Work on another panel, or send the same call with confirm=true to take it from them.",
	).WithDetails(openDetails{"writer": writer, "writing_since": takenAt})
}

func PanelWriterWarning(writer string, position int, blockType string) DeckWarning {
	return DeckWarning{
		Code:    DeckWarningPanelBeingWritten,
		Message: fmt.Sprintf("Your change is saved, but %s is writing this panel: tell them, their next edit needs the new version.", writer),
		Panels:  []apiv3.DeckWarningPanel{{Position: position, Type: BlockType(blockType)}},
	}
}

func CheckTakeable(block Block) *Refusal {
	if block.PanelID != nil {
		return InvalidInput(apiv3.CodeInvalidField,
			"This block is a content of a panel: a panel is taken and released whole.",
			"Name the block that opens the panel.",
			apiv3.FieldProblem{Name: "block_id", Problem: "is not the block that opens its panel"})
	}
	if block.Type == "section" {
		return InvalidInput(apiv3.CodeInvalidField,
			"A section heading is not a panel to write.",
			"Name a text or file block.",
			apiv3.FieldProblem{Name: "block_id", Problem: "is a section"})
	}
	return nil
}

func CheckToWrite(blockType, content string, hasFile, hasChoices, joinsPanel bool) *Refusal {
	title := strings.TrimSpace(content)
	if blockType == "text" && !hasFile && !hasChoices && !joinsPanel &&
		!strings.ContainsAny(title, "\r\n") && headerHeadingPattern.MatchString(title) {
		return nil
	}
	return InvalidInput(apiv3.CodeInvalidField,
		"A panel to write is announced by its title alone.",
		"Send a text block whose content is one heading line such as \"## Costs\", without file, choices nor panel.",
		apiv3.FieldProblem{Name: "to_write", Problem: "accepted only with a title"})
}
