package operations

import (
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// warningLines formats each warning of a write with the command that fixes it,
// using only the panels carried by the server's warning.
func warningLines(thread, docID string, warnings []apiv3.DeckWarning) []string {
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
			out = append(out, untitledFixes(w.Panels, thread, docID)...)
		case apiv3.DeckWarningQuestionsWithoutFile:
			out = append(out, "  instead: odea ask "+thread+" --to <person> --option \"…\" for each question, one card each (odea help ask)")
		case apiv3.DeckWarningNoRecommendation:
			out = append(out, unrecommendedFixes(w.Panels, thread, docID)...)
		}
	}
	return out
}

func unrecommendedFixes(panels []apiv3.DeckWarningPanel, thread, docID string) []string {
	if len(panels) == 0 {
		return []string{"  fix: odea doc edit " + thread + " " + docID + ".<n> --recommend <n>, the number of a panel still to decide from odea doc " + thread + " " + docID}
	}
	out := make([]string, 0, len(panels))
	for _, p := range panels {
		out = append(out, "  fix: odea doc edit "+thread+" "+docID+"."+strconv.Itoa(p.Position)+" --recommend <n>")
	}
	return out
}

func untitledFixes(panels []apiv3.DeckWarningPanel, thread, docID string) []string {
	const caption = " --caption \"<its question>\""
	const heading = ", its text starting with \"## <its question>\" on standard input"
	if len(panels) == 0 {
		return []string{"  fix: odea doc edit " + thread + " " + docID + ".<n>" + heading + " (a file alone: --caption), the panel's number from odea doc " + thread + " " + docID}
	}
	out := make([]string, 0, len(panels))
	for _, p := range panels {
		how := heading
		if p.Type == apiv3.BlockTypeAttachment {
			how = caption
		}
		out = append(out, "  fix: odea doc edit "+thread+" "+docID+"."+strconv.Itoa(p.Position)+how)
	}
	return out
}

func (g *Operations) shownLines(thread, docID string, warnings []apiv3.DeckWarning, humanSeesNow bool) []string {
	return g.shownDocLines(thread, docID, warnings, humanSeesNow, false)
}

func (g *Operations) shownDocLines(thread, docID string, warnings []apiv3.DeckWarning, humanSeesNow, inDocsOnly bool) []string {
	lines := warningLines(thread, docID, warnings)
	if humanSeesNow {
		if inDocsOnly {
			lines = append(lines, "  visible in Documents and the thread only (not in \"For you\", no --choices); link [[doc:"+thread+"/"+docID+"|…]] in the thread or add --choices / odea ask if human action is expected")
		} else {
			lines = append(lines, "  the human sees this change now")
		}
	}
	return lines
}

// appendWarnings adds the warning lines under what the human will see, if any.
func appendWarnings(out string, lines []string) string {
	if len(lines) == 0 {
		return out
	}
	return out + "\n" + strings.Join(lines, "\n")
}
