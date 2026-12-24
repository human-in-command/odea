package operations

import (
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
		case apiv3.DeckWarningNoQuestion:
			out = append(out, "  fix: odea doc edit "+thread+" "+docID+" --question \"…\"")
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
		if b.Archived || b.Type == apiv3.BlockTypeSection || b.HeadingOnly || b.Panel != nil ||
			len(b.Choices) == 0 || b.Recommended != nil || panelDecided(b) {
			continue
		}
		out = append(out, docID+"."+blockNumber(b, i))
	}
	return out
}

// panelDecided: the server's rule for a panel that holds a verdict; editing it would
// ask its decision again.
func panelDecided(b *apiv3.BlockResponse) bool {
	st := strings.ToLower(strings.TrimSpace(derefStr(b.Status)))
	return st != "" && st != "to_review" && st != "a_voir"
}

// appendWarnings adds the warning lines under what the human will see, if any.
func appendWarnings(out string, lines []string) string {
	if len(lines) == 0 {
		return out
	}
	return out + "\n" + strings.Join(lines, "\n")
}
