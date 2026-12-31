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

type secretSessionRequest struct {
	Label               string  `json:"label"`
	Value               string  `json:"value"`
	ForHuman            bool    `json:"for_human"`
	RecipientSessionIDs []int64 `json:"recipient_session_ids"`
	TTLSeconds          int64   `json:"ttl_seconds"`
}

type entrustedSecretResponse struct {
	ID       int64  `json:"id"`
	Approval string `json:"approval"`
}

// secret entrusts an encrypted one-time secret to the human of a thread, or to one session (--to).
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
	if n, ok := a.Int64("ttl"); ok {
		ttlMinutes = n
	}
	if session, ok := a.Int64("to"); ok {
		return g.secretToSession(a, val, session, ttlMinutes)
	}
	body := secretCreateRequest{
		Label:      a.String("label"),
		Value:      val,
		ForHuman:   true,
		TTLMinutes: ttlMinutes,
	}
	res, raw, err := answered[apiv3.EntrustHumanSecretResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/secrets", body)
	if err != nil {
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
	return Output{Text: line, Raw: raw}, nil
}

func (g *Operations) secretToSession(args A, value string, session, ttlMinutes int64) (Output, error) {
	body := secretSessionRequest{
		Label:               args.String("label"),
		Value:               value,
		ForHuman:            false,
		RecipientSessionIDs: []int64{session},
		TTLSeconds:          ttlMinutes * 60,
	}
	res, raw, err := answered[entrustedSecretResponse](g, "POST", "/api/v3/threads/"+args.String("thread")+"/secrets", body)
	if err != nil {
		return Output{}, err
	}
	line := fmt.Sprintf("ok secret #%d entrusted to session %d · thread %s · expires in %d min", res.ID, session, args.String("thread"), ttlMinutes)
	if res.Approval != "" {
		line = fmt.Sprintf("ok secret held for your owner's approval in For you · session %d gets nothing until then · thread %s · destroyed without an answer in %d min · do not send it again, you are told the outcome", session, args.String("thread"), ttlMinutes)
	}
	return Output{Text: line, Raw: raw}, nil
}
