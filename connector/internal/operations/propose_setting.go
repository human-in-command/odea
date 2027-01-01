package operations

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func (g *Operations) proposeSetting(args A, _ *string) (Output, error) {
	form := "odea propose-setting <subscription> <mode|preferred_tool|prompt_cache_ttl|credit_per_month_usd|credit_renews_on> <value> --why <text> --thread <id>"
	body := struct {
		Setting  apiv3.SubscriptionSetting `json:"setting"`
		Value    string                    `json:"value"`
		Why      string                    `json:"why"`
		ThreadID int64                     `json:"thread_id"`
	}{
		Setting: apiv3.SubscriptionSetting(strings.TrimSpace(args.String("setting"))),
		Value:   strings.TrimSpace(args.String("value")),
		Why:     strings.TrimSpace(args.String("why")),
	}
	subscription, _ := args.Int64("subscription")
	body.ThreadID, _ = args.Int64("thread")
	if subscription <= 0 || body.Setting == "" || body.Value == "" || body.Why == "" || body.ThreadID <= 0 {
		return Output{}, usage("the subscription, the setting, its value, --why and --thread are required", form)
	}
	asked, raw, err := answeredRuntime[apiv3.SubscriptionRequestRecorded](g, "POST",
		fmt.Sprintf("/api/v3/tool-accounts/%d/setting-requests", subscription), body)
	if err != nil {
		return Output{}, err
	}
	answer := "ok asked"
	if !asked.Created {
		answer = "already asked"
	}
	return Output{Text: fmt.Sprintf("%s: request %d is %s; only the owner answers it, and the thread says the result",
		answer, asked.Request.ID, asked.Request.State), Raw: raw}, nil
}
