package httpx

import (
	"time"

	"odea/shared/apiv3"
)

func QuestionTimingJSON(urgency apiv3.QuestionUrgency, expiresAt, expiredAt *time.Time) (apiv3.QuestionUrgency, *string, *string) {
	var shown apiv3.QuestionUrgency
	if urgency != "" && urgency != apiv3.QuestionUrgencyNormal {
		shown = urgency
	}
	return shown, OptionalTimeJSON(expiresAt), OptionalTimeJSON(expiredAt)
}

func OptionalTimeJSON(when *time.Time) *string {
	if when == nil {
		return nil
	}
	formatted := when.UTC().Format(time.RFC3339Nano)
	return &formatted
}
