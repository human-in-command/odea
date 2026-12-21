package operations

import "fmt"

type secretCreateRequest struct {
	Label      string `json:"label"`
	Value      string `json:"value"`
	ForHuman   bool   `json:"for_human"`
	TTLMinutes int64  `json:"ttl_minutes"`
}

type secretCreateResponse struct {
	ID         jsonID  `json:"id"`
	Label      jsonStr `json:"label"`
	TTLMinutes jsonID  `json:"ttl_minutes"`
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
	res, raw, err := decodeReply[secretCreateResponse](r)
	if err != nil {
		return Output{}, err
	}
	label := res.Label.Val
	if label == "" {
		label = a.String("label")
	}
	ttl := res.TTLMinutes.String()
	if ttl == "" {
		ttl = "15"
	}
	line := fmt.Sprintf("ok secret #%s %q entrusted for human · thread %s · expires in %s min", res.ID.String(), label, a.String("thread"), ttl)
	return Output{Text: line, Raw: raw}, nil
}
