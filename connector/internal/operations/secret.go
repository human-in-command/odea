package operations

import (
	"fmt"
	"strconv"

	"odea/shared/apiv3"
)

type secretCreateRequest struct {
	Label      string `json:"label"`
	Value      string `json:"value"`
	ForHuman   bool   `json:"for_human"`
	TTLMinutes int64  `json:"ttl_minutes"`
}

// secret entrusts an encrypted one-time secret for the human participant of a thread.
// The secret value is read strictly from standard input or --file and is never echoed.
func (g *Operations) secret(a A, text *string) (Output, error) {
	val := ""
	if text != nil {
		val = *text
	}
	if val == "" {
		return Output{}, usage(
			"secret value is empty",
			"pipe the secret on standard input or pass --file <path>",
		)
	}
	ttlMinutes := int64(15)
	if n, ok := strictArgInt64(a.Any("ttl")); ok {
		ttlMinutes = n
	}
	body := secretCreateRequest{
		Label:      a.String("label"),
		Value:      val,
		ForHuman:   true,
		TTLMinutes: ttlMinutes,
	}
	r, err := g.callTyped("POST", "/api/v3/threads/"+a.String("thread")+"/secrets", body)
	if err != nil {
		return Output{}, err
	}
	var res apiv3.EntrustHumanSecretResponse
	if err := decodeContentValue(rawBytesOf(r), &res); err != nil {
		return Output{}, err
	}
	label := res.Label
	if label == "" {
		label = a.String("label")
	}
	ttl := "15"
	if res.TTLMinutes > 0 {
		ttl = strconv.Itoa(res.TTLMinutes)
	}
	line := fmt.Sprintf("ok secret #%d %q entrusted for human · thread %s · expires in %s min", res.ID, label, a.String("thread"), ttl)
	return Output{Text: line, Raw: rawOrEmpty(r)}, nil
}
