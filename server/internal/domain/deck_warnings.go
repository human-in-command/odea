package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

// DeckWarningPanelThreshold is the number of decision panels from which a deck is
// expected to recommend a choice on each of them.
const DeckWarningPanelThreshold = 5

const DeckWarningQuestionsThreshold = 4

// DeckWarnings lists what a deck still lacks, to attach to a write response. A
// warning never refuses a call. The human's screen does not show the deck's question:
// each decision panel asks its own in its title. A deck with at least
// DeckWarningPanelThreshold decision panels also recommends a choice on each. Each
// warning comes once and counts the panels it is about. A panel already decided is asked
// for nothing: editing it would erase its answer.
func DeckWarnings(d Deck) []DeckWarning {
	warnings := []DeckWarning{}
	panels, open, untitled, unrecommended, files := 0, 0, 0, 0, 0
	var untitledPanels []apiv3.DeckWarningPanel
	var unrecommendedPanels []apiv3.DeckWarningPanel
	for i, b := range d.Blocks {
		if b.Type == "attachment" && b.ArchivedAt == nil {
			files++
		}
		if !BlockAsksDecision(b) || b.PanelID != nil {
			continue
		}
		panels++
		if IsBlockDecided(b.Status) {
			continue
		}
		open++
		pos := b.Position
		if pos <= 0 {
			pos = i + 1
		}
		panel := apiv3.DeckWarningPanel{Position: pos, Type: BlockType(b.Type)}
		if !panelHasTitle(b) {
			untitled++
			untitledPanels = append(untitledPanels, panel)
		}
		if b.Recommended == nil {
			unrecommended++
			unrecommendedPanels = append(unrecommendedPanels, panel)
		}
	}
	if d.Question != nil && *d.Question != "" {
		warnings = append(warnings, DeckWarning{
			Code:    DeckWarningQuestionNotShown,
			Message: "The human's screen no longer shows the deck's question. It is kept; put it in the title of a panel still to decide.",
		})
	}
	if untitled > 0 {
		warnings = append(warnings, DeckWarning{
			Code: DeckWarningNoPanelTitle,
			Message: fmt.Sprintf("%d of the %d decision panels still to decide have no title. Give each one a title that asks its question.",
				untitled, open),
			Panels: untitledPanels,
		})
	}
	if panels >= DeckWarningPanelThreshold && unrecommended > 0 {
		warnings = append(warnings, DeckWarning{
			Code: DeckWarningNoRecommendation,
			Message: fmt.Sprintf("%d of the %d decision panels still to decide recommend no choice. Recommend one on each panel where you have a view.",
				unrecommended, open),
			Panels: unrecommendedPanels,
		})
	}
	if d.Audience != DeckAudienceAgents && d.Nature != string(DeckNatureRead) &&
		open >= DeckWarningQuestionsThreshold && files == 0 {
		warnings = append(warnings, DeckWarning{
			Code: DeckWarningQuestionsWithoutFile,
			Message: fmt.Sprintf("%d questions and no file: the human answers questions better one by one. "+
				"Ask each question on its own card instead. Keep a deck to compare images, or to review a text part by part.", open),
		})
	}
	if d.State == "draft" && d.Round > 1 && d.ArchivedAt == nil &&
		d.Audience != DeckAudienceAgents {
		warnings = append(warnings, DeckWarning{
			Code:    DeckWarningNextVersionInDraft,
			Message: "The human has the version of the deck they were given: this change is in the next one, a draft they do not see until you deliver it.",
		})
	}
	return warnings
}

// panelHasTitle reports whether the block that opens a panel names it: the caption of
// a file, or a heading at the head of its text. What the title says is not judged.
func panelHasTitle(b Block) bool {
	if b.Type == "attachment" {
		return b.Caption != nil && strings.TrimSpace(*b.Caption) != ""
	}
	if b.Content == nil {
		return false
	}
	head, _, _ := strings.Cut(strings.TrimLeft(strings.ReplaceAll(*b.Content, "\r", "\n"), " \t\n"), "\n")
	return headerHeadingPattern.MatchString(head)
}

func HumanSeesDeckChangeNow(d Deck, threadState string) bool {
	return d.State == string(DeckStateReady) &&
		d.Audience != DeckAudienceAgents &&
		d.ArchivedAt == nil &&
		threadState == ThreadStateOpen
}
