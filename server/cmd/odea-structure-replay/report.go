package main

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"odea/server/internal/domain"
)

const notMeasured = `Not measured:
- "odea signal": it cannot be told from the notices of Odea without reading their text.
- Pauses: the replay never pauses the crew.
- Gestures of the owner, and what Odea does by itself: the rule does not judge them.
- What Odea would have done by itself: launch a session to reinforce a seat, or pass a late request up to the seat above.
- Gestures recorded after the end of their session: they are left out of every count.
- In an encrypted database, a document to read whose list of choices is empty: it counts as a question to the owner, because a sealed empty list looks like a filled one.
- What happened stays in the count even when the rule would have refused it, so one early refusal can bring others.
`

func writeReport(out io.Writer, report domain.StructureReplayReport) error {
	var text bytes.Buffer
	fmt.Fprintf(&text, "Replay from %s to %s. Nothing was written.\n", moment(report.Since), moment(report.Until))
	counts := map[domain.StructureVerdict]int{}
	for _, answer := range report.Answers {
		counts[answer.Verdict] += answer.Count
	}
	fmt.Fprintf(&text, "Gestures judged: %d allowed, %d needing an agreement, %d refused.\n",
		counts[domain.StructureVerdictYes], counts[domain.StructureVerdictAgreement], counts[domain.StructureVerdictNo])

	table(&text, "Answers by constraint", "ANSWER\tCONSTRAINT\tGESTURE\tREASON\tCOUNT", report.Answers, func(answer domain.StructureReplayAnswer) string {
		return fmt.Sprintf("%s\t%s\t%s\t%s\t%d", answer.Verdict, cmp.Or(answer.Ground.String(), "-"), answer.Gesture, answer.Reason, answer.Count)
	})
	writeExamples(&text, report.Answers)
	table(&text, "Gestures that could not be judged", "GESTURE\tCAUSE\tCOUNT", report.NotJudged, func(gap domain.StructureReplayGap) string {
		return fmt.Sprintf("%s\t%s\t%d", gap.Gesture, gap.Cause, gap.Count)
	})
	table(&text, "Unclassified threads: absent from the mapping, not judged", threadHeader, report.Unclassified, threadLine)
	table(&text, "Liaison threads, opened by Odea", threadHeader, report.Liaison, threadLine)
	table(&text, "Sessions without a seat, by the seat above them", "SESSION\tUNDER", report.WithoutSeat, func(session domain.StructureReplaySession) string {
		return fmt.Sprintf("%s\t%s", session.Code, session.LaunchedBy)
	})
	table(&text, "Response times, from the request", "ASKED\tBY\tREQUESTS\tANSWERED\tMEDIAN\t90%", report.Responses, func(response domain.StructureReplayResponse) string {
		median, slow := "-", "-"
		if response.Answered > 0 {
			median, slow = duration(response.Median), duration(response.Slow)
		}
		return fmt.Sprintf("%s\t%s\t%d\t%d\t%s\t%s", place(response.Asked), place(response.Asking), response.Requests, response.Answered, median, slow)
	})
	fmt.Fprintf(&text, "\n%s", notMeasured)
	if _, err := text.WriteTo(out); err != nil {
		return fmt.Errorf("write the report: %w", err)
	}
	return nil
}

const threadHeader = "THREAD\tOPENED UNDER\tGESTURES"

func threadLine(thread domain.StructureReplayThread) string {
	return fmt.Sprintf("#%d\t%s\t%d", thread.Thread, cmp.Or(string(thread.OpenedBy), "-"), thread.Gestures)
}

func table[T any](text *bytes.Buffer, title, header string, rows []T, line func(T) string) {
	fmt.Fprintf(text, "\n%s\n", title)
	if len(rows) == 0 {
		fmt.Fprintln(text, "  none")
		return
	}
	lines := []string{"  " + header}
	for _, row := range rows {
		lines = append(lines, "  "+line(row))
	}
	columns := tabwriter.NewWriter(text, 0, 0, 2, ' ', 0)
	_, _ = io.WriteString(columns, strings.Join(lines, "\n")+"\n")
	_ = columns.Flush()
}

func writeExamples(text *bytes.Buffer, answers []domain.StructureReplayAnswer) {
	var lines []string
	for _, answer := range answers {
		for _, example := range answer.Examples {
			where := "outside any thread"
			if example.Thread != 0 {
				where = fmt.Sprintf("#%d", example.Thread)
			}
			lines = append(lines, fmt.Sprintf("  %s, %s, %s: %s", moment(example.At), where, answer.Gesture, example.Why))
		}
	}
	if len(lines) > 0 {
		fmt.Fprintf(text, "\nExamples, %d at most for each line above\n%s\n", domain.StructureReplayExamplesMax, strings.Join(lines, "\n"))
	}
}

func moment(at time.Time) string { return at.UTC().Format("2006-01-02 15:04 UTC") }

func duration(length time.Duration) string {
	if length < time.Minute {
		return length.Round(time.Second).String()
	}
	return strings.TrimSuffix(length.Round(time.Minute).String(), "0s")
}

func place(member domain.CrewMember) string {
	if member.Party == domain.PlanPartyOwner {
		return "owner"
	}
	return string(member.Seat)
}
