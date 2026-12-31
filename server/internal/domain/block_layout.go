package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

const MaxPanelsPerRow = 3

func DeckLaidOut(blocks []Block) bool {
	placed, older := false, false
	for _, b := range blocks {
		if !isPanel(b) {
			continue
		}
		switch {
		case b.Beside == nil:
			older = true
		case *b.Beside:
			return true
		default:
			placed = true
		}
	}
	return placed && !older
}

// CheckBesideType refuses a section beside a panel: a chapter title spans the width.
func CheckBesideType(blockType string) *Refusal {
	if blockType != "section" {
		return nil
	}
	return InvalidInput(
		apiv3.CodeInvalidField,
		"A section spans the width of the deck.",
		"Place panels below it, side by side or not.",
		apiv3.FieldProblem{Name: "beside", Problem: "not supported on sections"},
	)
}

func CheckBeside(before []Block) *Refusal {
	row := 0
	for i := len(before) - 1; i >= 0; i-- {
		b := before[i]
		if b.ArchivedAt != nil || b.PanelID != nil {
			continue
		}
		if !isPanel(b) {
			break
		}
		row++
		if b.Beside == nil || !*b.Beside {
			break
		}
	}
	if row == 0 {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"There is no panel to stand beside: this one opens the deck or a chapter.",
			"Place it below (without --beside), then the next one beside it.",
			apiv3.FieldProblem{Name: "beside", Problem: "no panel before this one"},
		)
	}
	if row >= MaxPanelsPerRow {
		return InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("A row holds %d panels at most.", MaxPanelsPerRow),
			"Place this panel below (without --beside): it opens the next row.",
			apiv3.FieldProblem{Name: "beside", Problem: "the row is full"},
		)
	}
	return nil
}

func BlocksBeforeInsertion(blocks []Block, after *int64) []Block {
	if after == nil {
		return blocks
	}
	for i, b := range blocks {
		if b.ID == *after {
			return blocks[:i+1]
		}
	}
	return nil
}

func BlocksBefore(blocks []Block, blockID int64) []Block {
	for i, b := range blocks {
		if b.ID == blockID {
			return blocks[:i]
		}
	}
	return nil
}

func isPanel(b Block) bool {
	return b.ArchivedAt == nil && b.Type != "section" && b.PanelID == nil &&
		!HeadingOnly(b)
}

func HeadingOnly(b Block) bool {
	if b.Claim.AnnouncedAt != nil || len(b.Choices) > 0 || b.PanelID != nil || b.HasContents || !IsBlockHeader(b.Type, b.Content) {
		return false
	}
	return b.Beside == nil || !strings.Contains(strings.TrimSpace(*b.Content), "\n")
}
