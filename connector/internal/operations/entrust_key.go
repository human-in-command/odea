package operations

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func (g *Operations) entrustKey(args A, _ *string) (Output, error) {
	form := "odea entrust-key <subscription> --machine <machine> --thread <id>"
	body := struct {
		Machine  string `json:"machine"`
		ThreadID int64  `json:"thread_id"`
	}{
		Machine: strings.TrimSpace(args.String("machine")),
	}
	subscription, _ := args.Int64("subscription")
	body.ThreadID, _ = args.Int64("thread")
	if subscription <= 0 || body.Machine == "" || body.ThreadID <= 0 {
		return Output{}, usage("the subscription, --machine and --thread are required", form)
	}
	asked, raw, err := answeredRuntime[apiv3.KeyEntrustmentRecorded](g, "POST",
		fmt.Sprintf("/api/v3/tool-accounts/%d/key-entrustments", subscription), body)
	if err != nil {
		return Output{}, err
	}
	answer := "ok asked"
	if !asked.Created {
		answer = "already asked"
	}
	text := fmt.Sprintf("%s: request %d is %s; only the owner answers it, and the thread says the result",
		answer, asked.Entrustment.ID, asked.Entrustment.State)
	if stops := asked.Entrustment.StopsTools; len(stops) > 0 {
		text += " · tools that would stop using this subscription: " + strings.Join(stops, ", ")
	}
	return Output{Text: text, Raw: raw}, nil
}
