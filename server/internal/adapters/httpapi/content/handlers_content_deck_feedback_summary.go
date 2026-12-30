package content

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"odea/server/internal/domain"
)

func truncateText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return strings.TrimSpace(string(runes[:maxLen-1])) + "…"
}

func blockExcerptText(b domain.Block, maxLen int) string {
	if b.Type == "attachment" {
		if b.Caption != nil && strings.TrimSpace(*b.Caption) != "" {
			return truncateText(*b.Caption, maxLen)
		}
		if b.Attachment != nil && b.Attachment.Name != "" {
			return truncateText(b.Attachment.Name, maxLen)
		}
		return fmt.Sprintf("block #%d", b.ID)
	}
	if b.Content == nil {
		return fmt.Sprintf("block #%d", b.ID)
	}
	for _, line := range strings.Split(*b.Content, "\n") {
		clean := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if clean != "" {
			return truncateText(clean, maxLen)
		}
	}
	return fmt.Sprintf("block #%d", b.ID)
}

func choiceLabelFor(status string, choices []domain.DeckChoice) string {
	for _, c := range choices {
		if c.Key == status && c.Label != "" {
			return c.Label
		}
	}
	return status
}

// BuildFeedbackSummaries writes what an answer carries: the choices made, those left empty,
// the remarks. readOnly: choices cannot be made where it was read, so none is reported empty.
func BuildFeedbackSummaries(deck domain.Deck, blocks []domain.Block, remarks []domain.BlockRemark, readOnly bool) (shortSummary, detail string) {
	liveBlocks := unarchivedBlocks(blocks)
	byID := make(map[int64]domain.Block, len(liveBlocks))
	for _, b := range liveBlocks {
		byID[b.ID] = b
	}

	shortParts := make([]string, 0, 2)
	detailLines := make([]string, 0, 16)

	if deck.Nature == "decide" {
		if tally, lines, _ := decisionTallySummary(liveBlocks); tally != "" {
			shortParts = append(shortParts, tally)
			detailLines = append(detailLines, lines...)
		}
		if empty := leftEmptyLines(liveBlocks); !readOnly {
			detailLines = append(detailLines, empty...)
		} else if len(empty) > 0 {
			detailLines = append(detailLines, "- Read where this deck is read-only: its choices are still open.")
		}
	}
	if lines := favoriteLines(liveBlocks); len(lines) > 0 {
		shortParts = append(shortParts, countLabel(len(lines), "favorite"))
		detailLines = append(detailLines, "- **Favorites** (one per section):")
		detailLines = append(detailLines, lines...)
	}
	if n := deck.FavoritesRemoved; n > 0 {
		detailLines = append(detailLines, fmt.Sprintf("- %s removed since the last send.", countLabel(n, "favorite mark")))
	}
	var panels map[int]map[int64]domain.Block
	if deck.Earlier != nil {
		panels = deck.Earlier.Panels
		if n := len(deck.Earlier.Choices); n > 0 {
			shortParts = append(shortParts, fmt.Sprintf("%d from an earlier version", n))
			detailLines = append(detailLines, earlierChoiceLines(deck.Earlier.Choices)...)
		}
	}
	if len(remarks) > 0 {
		shortParts = append(shortParts, countLabel(len(remarks), "remark"))
		detailLines = append(detailLines, remarkSummaryLines(deck.ThreadID, remarks, byID, panels)...)
	}
	if n := len(deck.Corrections); n > 0 {
		shortParts = append(shortParts, countLabel(n, "correction"))
		detailLines = append(detailLines, correctionSummaryLines(deck.ThreadID, deck.Corrections)...)
	}

	return strings.Join(shortParts, " · "), strings.Join(detailLines, "\n")
}

func favoriteLines(liveBlocks []domain.Block) []string {
	var lines []string
	for _, b := range liveBlocks {
		if b.Favorite {
			lines = append(lines, fmt.Sprintf("  - `#%d` %q", b.ID, blockExcerptText(b, 44)))
		}
	}
	return lines
}

func earlierChoiceLines(choices []domain.EarlierChoice) []string {
	lines := []string{"- **Chosen on an earlier version, not sent until now**:"}
	for _, c := range choices {
		lines = append(lines, fmt.Sprintf("  - Version %d, `#%d` %q: %s", c.Round, c.Panel.ID,
			blockExcerptText(c.Panel, 44), choiceLabelFor(strings.TrimSpace(*c.Panel.Status), c.Panel.Choices)))
	}
	return lines
}

// decisionTallySummary counts the decisions taken on the live panels, by choice. It
// returns the tally ("2 yes, 1 no") and one line per question, or an empty tally when
// no panel has a decision yet.
func decisionTallySummary(liveBlocks []domain.Block) (string, []string, []domain.EventTally) {
	choices := domain.DeckChoicesOf(liveBlocks)
	counts := make(map[string]int)
	var lines []string
	for _, b := range liveBlocks {
		if b.Type == "section" || !domain.IsBlockDecided(b.Status) {
			continue
		}
		st := strings.TrimSpace(*b.Status)
		counts[st]++
		label := choiceLabelFor(st, b.Choices)
		if label == st {
			label = choiceLabelFor(st, choices)
		}
		lines = append(lines, fmt.Sprintf("  - `#%d` %q: %s", b.ID, blockExcerptText(b, 44), label))
	}
	if len(counts) == 0 {
		return "", nil, nil
	}
	order := make([]string, 0, len(counts))
	seen := make(map[string]bool, len(counts))
	for _, c := range choices {
		if counts[c.Key] > 0 {
			order = append(order, c.Key)
			seen[c.Key] = true
		}
	}
	// Statuses no choice names keep a stable order: sorted by key, after the
	// known statuses, so the tally never depends on map iteration order.
	var unknown []string
	for k := range counts {
		if !seen[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	order = append(order, unknown...)
	tallyParts := make([]string, 0, len(order))
	entries := make([]domain.EventTally, 0, len(order))
	for _, k := range order {
		label := choiceLabelFor(k, choices)
		entries = append(entries, domain.EventTally{Key: k, Label: label, Count: counts[k]})
		tallyParts = append(tallyParts, fmt.Sprintf("%d %s", counts[k], strings.ToLower(label)))
	}
	tally := strings.Join(tallyParts, ", ")
	return tally, append([]string{"- **Decisions**: " + tally}, lines...), entries
}

// leftEmptyLines tells the author which panels the human left without a choice and
// what to do with them: one line for the panels with a recommended choice, one for
// the others. A remark does not take a panel off these lines.
func leftEmptyLines(liveBlocks []domain.Block) []string {
	var recommended, open []string
	for _, b := range liveBlocks {
		if b.Type == "section" || b.PanelID != nil || !domain.BlockAsksDecision(b) || domain.IsBlockDecided(b.Status) {
			continue
		}
		part := fmt.Sprintf("`#%d` %q", b.ID, blockExcerptText(b, 44))
		if r := b.Recommended; r != nil && *r >= 1 && *r <= len(b.Choices) {
			recommended = append(recommended, fmt.Sprintf("%s (recommended: %q)", part, b.Choices[*r-1].Label))
		} else {
			open = append(open, part)
		}
	}
	var lines []string
	if len(recommended) > 0 {
		lines = append(lines, "- Left empty: "+strings.Join(recommended, ", ")+
			". If a remark clearly agrees, that is the answer; otherwise follow the recommendation. "+
			"Say which in the thread; ask again if it cannot be undone.")
	}
	if len(open) > 0 {
		lines = append(lines, "- Left empty: "+strings.Join(open, ", ")+". Ask again, unless a remark answers it.")
	}
	return lines
}

func eventTally(deck domain.Deck) []domain.EventTally {
	if deck.Nature != "decide" {
		return nil
	}
	_, _, entries := decisionTallySummary(unarchivedBlocks(deck.Blocks))
	return entries
}

func unarchivedBlocks(blocks []domain.Block) []domain.Block {
	live := make([]domain.Block, 0, len(blocks))
	for _, b := range blocks {
		if b.ArchivedAt == nil {
			live = append(live, b)
		}
	}
	return live
}

func countLabel(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func correctionSummaryLines(threadID int64, corrections []domain.Correction) []string {
	lines := []string{fmt.Sprintf("- **Corrected by hand (%d)**, read them before writing these panels again:", len(corrections))}
	shown := corrections[:min(len(corrections), 25)]
	for _, c := range shown {
		lines = append(lines, fmt.Sprintf("  - `#%d` %q: v%d → v%d — `odea block read %d %d --versions`",
			c.BlockID, truncateText(c.Excerpt, 44), c.FromVersion, c.ToVersion, threadID, c.BlockID))
	}
	if more := len(corrections) - len(shown); more > 0 {
		lines = append(lines, fmt.Sprintf("  - *… and %d more corrected panel(s) in the document.*", more))
	}
	return lines
}

// remarkSummaryLines lists the first 25 remarks, on their block when they have
// one, and says how many more the document holds.
func remarkSummaryLines(threadID int64, remarks []domain.BlockRemark, byID map[int64]domain.Block, earlier map[int]map[int64]domain.Block) []string {
	lines := []string{fmt.Sprintf("- **Remarks (%d)**:", len(remarks))}
	limit := len(remarks)
	if limit > 25 {
		limit = 25
	}
	for _, rm := range remarks[:limit] {
		txt := truncateText(strings.Join(strings.Fields(rm.Body), " "), 260)
		if rm.BlockID == nil {
			about := "Global"
			if _, then := earlier[rm.Round]; then {
				about = fmt.Sprintf("Global, version %d", rm.Round)
			}
			lines = append(lines, fmt.Sprintf("  - %s: %s", about, txt))
			continue
		}
		target := fmt.Sprintf("`#%d`", *rm.BlockID)
		blk, ok := byID[*rm.BlockID]
		if past, then := earlier[rm.Round][*rm.BlockID]; then {
			blk, ok = past, true
			target += fmt.Sprintf(" of version %d", rm.Round)
		}
		if ok {
			target += " · " + blockExcerptText(blk, 36)
		}
		target += remarkAnchorSuffix(rm.Anchor)
		lines = append(lines, fmt.Sprintf("  - On %s (`odea block read %d %d`): %s", target, threadID, *rm.BlockID, txt))
	}
	if len(remarks) > 25 {
		lines = append(lines, fmt.Sprintf("  - *… and %d more remark(s) in the document.*", len(remarks)-25))
	}
	return lines
}

// remarkAnchorSuffix quotes the text a remark is anchored to, or returns nothing
// when the anchor holds no usable quote or citation.
func remarkAnchorSuffix(anchor []byte) string {
	if len(anchor) == 0 {
		return ""
	}
	var anchorMap map[string]json.RawMessage
	if json.Unmarshal(anchor, &anchorMap) != nil {
		return ""
	}
	for _, key := range []string{"quote", "citation"} {
		var q string
		if raw, ok := anchorMap[key]; ok && json.Unmarshal(raw, &q) == nil && strings.TrimSpace(q) != "" {
			return fmt.Sprintf(" (\"*%s*\")", truncateText(q, 70))
		}
	}
	return ""
}
