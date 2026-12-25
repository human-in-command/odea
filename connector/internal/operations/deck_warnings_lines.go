package operations

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// warningLines: each warning of a write, with the command that fixes it. The server
// words the warning; the connector adds the command, which it can name. d is the
// document as it now reads, nil when it could not be read.
func warningLines(d *apiv3.DeckResponse, thread, docID string, warnings []apiv3.DeckWarning) []string {
	var out []string
	for _, w := range warnings {
		out = append(out, "warning: "+w.Message)
		switch w.Code {
		case apiv3.DeckWarningNoQuestion, apiv3.DeckWarningQuestionNotShown:
			out = append(out, "  fix: odea doc edit "+thread+" "+docID+".<n>, the panel's text starting with \"## <its question>\" on standard input (a file alone: --caption \"…\")")
			if w.Code == apiv3.DeckWarningQuestionNotShown {
				out = append(out, "  then: odea doc edit "+thread+" "+docID+" --question= removes the deck's question, and this warning")
			}
		case apiv3.DeckWarningNextVersionInDraft:
			out = append(out, "  once all your changes are in: odea doc ready "+thread+" "+docID)
		case apiv3.DeckWarningNoPanelTitle:
			out = append(out, untitledFixes(d, thread, docID)...)
		case apiv3.DeckWarningQuestionsWithoutFile:
			out = append(out, "  instead: odea ask "+thread+" --to <person> --option \"…\" for each question, one card each (odea help ask)")
		case apiv3.DeckWarningNoRecommendation:
			if d == nil {
				out = append(out, "  fix: odea doc edit "+thread+" "+docID+".<n> --recommend <n>, the number of a panel still to decide from odea doc "+thread+" "+docID)
				continue
			}
			for _, target := range unrecommendedPanels(d) {
				out = append(out, "  fix: odea doc edit "+thread+" "+target+" --recommend <n>")
			}
		}
	}
	return out
}

// unrecommendedPanels: the number of each panel still to decide that has no
// recommended choice, as odea doc edit takes it (<deck>.<block>).
func unrecommendedPanels(d *apiv3.DeckResponse) []string {
	docID := strconv.FormatInt(d.ID, 10)
	var out []string
	blocks := deckBlocks(d)
	for i := range blocks {
		b := &blocks[i]
		if !opensDecision(b) || panelDecided(b) || b.Recommended != nil {
			continue
		}
		out = append(out, docID+"."+blockNumber(b, i))
	}
	return out
}

// untitledFixes: one command for each panel still to decide that has no title, by the
// kind of the block that opens it.
func untitledFixes(d *apiv3.DeckResponse, thread, docID string) []string {
	const caption = " --caption \"<its question>\""
	const heading = ", its text starting with \"## <its question>\" on standard input"
	if d == nil {
		return []string{"  fix: odea doc edit " + thread + " " + docID + ".<n>" + heading + " (a file alone: --caption), the panel's number from odea doc " + thread + " " + docID}
	}
	var out []string
	blocks := deckBlocks(d)
	for i := range blocks {
		b := &blocks[i]
		if !opensDecision(b) || panelDecided(b) || panelTitled(b) {
			continue
		}
		how := heading
		if b.Type == apiv3.BlockTypeAttachment {
			how = caption
		}
		out = append(out, "  fix: odea doc edit "+thread+" "+docID+"."+blockNumber(b, i)+how)
	}
	return out
}

// opensDecision: the live block that opens a panel offering choices.
func opensDecision(b *apiv3.BlockResponse) bool {
	return !b.Archived && b.Type != apiv3.BlockTypeSection && !b.HeadingOnly && b.Panel == nil && len(b.Choices) > 0
}

// panelDecided: the server's rule for a panel that holds a verdict; editing it would
// ask its decision again.
func panelDecided(b *apiv3.BlockResponse) bool {
	st := strings.ToLower(strings.TrimSpace(derefStr(b.Status)))
	return st != "" && st != "to_review" && st != "a_voir"
}

// panelTitled: the server's rule for a panel's title, a caption on a file or a
// heading at the head of a text.
func panelTitled(b *apiv3.BlockResponse) bool {
	if b.Type == apiv3.BlockTypeAttachment {
		return strings.TrimSpace(derefStr(b.Caption)) != ""
	}
	head, _, _ := strings.Cut(strings.TrimLeft(strings.ReplaceAll(derefStr(b.Content), "\r", "\n"), " \t\n"), "\n")
	return panelHeading.MatchString(head)
}

var panelHeading = regexp.MustCompile(`^\s{0,3}#{1,6}\s+\S`)

func (g *Operations) shownLines(thread, docID string, warnings []apiv3.DeckWarning) []string {
	lines := warningLines(nil, thread, docID, warnings)
	if slices.ContainsFunc(warnings, func(w apiv3.DeckWarning) bool { return w.Code == apiv3.DeckWarningNextVersionInDraft }) {
		return lines
	}
	var d apiv3.DeckResponse
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+docID, &d); err != nil {
		return lines
	}
	return append(lines, seenNowLines(&d)...)
}

func seenNowLines(d *apiv3.DeckResponse) []string {
	if d.State != apiv3.DeckStateReady || d.Audience == apiv3.DocumentAudienceAgents {
		return nil
	}
	return []string{"  the human sees this change now"}
}

// appendWarnings adds the warning lines under what the human will see, if any.
func appendWarnings(out string, lines []string) string {
	if len(lines) == 0 {
		return out
	}
	return out + "\n" + strings.Join(lines, "\n")
}
