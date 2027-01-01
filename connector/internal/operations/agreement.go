package operations

import (
	"fmt"
	"strconv"

	"odea/shared/apiv3"
)

type agreementAnswerBody struct {
	Answer string `json:"answer"`
	Reason string `json:"reason,omitempty"`
}

func (g *Operations) agreement(args A, _ *string) (Output, error) {
	if !args.Has("agreement") {
		return g.waitingAgreements()
	}
	number := args.String("agreement")
	if !args.Has("answer") {
		return Output{}, usage("an agreement needs an answer", "odea agreement "+number+" yes, or odea agreement "+number+" no --reason \"...\"")
	}
	body := agreementAnswerBody{Answer: args.String("answer"), Reason: args.String("reason")}
	if body.Answer == "no" && body.Reason == "" {
		return Output{}, usage("a refusal needs a reason", "odea agreement "+number+" no --reason \"...\"")
	}
	settled, raw, err := answered[apiv3.Agreement](g, "POST", "/api/v3/agreements/"+number+"/answer", body)
	if err != nil {
		return Output{}, err
	}
	line := "ok agreement " + number + " · "
	switch settled.State {
	case apiv3.AgreementMade:
		line += "done: " + settled.Act
	case apiv3.AgreementNotMade:
		line += "not done: " + settled.AnswerReason
	case apiv3.AgreementRefused:
		line += "refused, the reason is sent"
	case apiv3.AgreementPending, apiv3.AgreementAccepted:
		line += string(settled.State)
	}
	return Output{Text: line, Raw: raw}, nil
}

func (g *Operations) waitingAgreements() (Output, error) {
	listed, raw, err := answered[apiv3.AgreementsResponse](g, "GET", "/api/v3/agreements", nil)
	if err != nil {
		return Output{}, err
	}
	lines := make([]string, 0, len(listed.Agreements))
	for _, waiting := range listed.Agreements {
		lines = append(lines, g.agreementLine(waiting), "  not foreseen: "+OneLine(waiting.Why, 300))
		if waiting.GivenReason != "" {
			lines = append(lines, "  reason given: "+OneLine(waiting.GivenReason, 300))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "no agreement waits for you")
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func (g *Operations) agreementLine(waiting apiv3.Agreement) string {
	asker := waiting.AskedBy
	if asker == "" {
		asker = "a session that has ended"
	}
	if waiting.AskerSeat != "" {
		asker += " (" + waiting.AskerSeat + ")"
	}
	thread := ""
	switch {
	case waiting.ThreadSubject != "":
		thread = " \"" + OneLine(waiting.ThreadSubject, 50) + "\""
	case waiting.ThreadID != 0:
		thread = " (thread on invitation)"
	}
	number := strconv.FormatInt(waiting.ID, 10)
	return fmt.Sprintf("agreement %s · %s %s wants to %s%s — odea agreement %s <yes|no>", number, asker, g.hm(waiting.CreatedAt), waiting.Act, thread, number)
}
