package httpx

import (
	"strconv"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func ParseWaitSeconds(raw string, def time.Duration) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	seconds, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || seconds < 0 || seconds > 55 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Query parameter 'wait' must be a number between 0 and 55.",
			"Provide a wait duration between 0 and 55 seconds.",
			apiv3.FieldProblem{Name: "wait", Problem: "must be between 0 and 55"},
		)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

func ParseOptionalTimestamp(raw, field string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, trimmed)
		if err != nil {
			return nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Timestamp must be formatted in RFC3339.",
				"Provide an ISO-8601 / RFC3339 timestamp.",
				apiv3.FieldProblem{Name: field, Problem: "must be a valid RFC3339 timestamp"},
			)
		}
	}
	inUTC := parsed.UTC()
	return &inUTC, nil
}

func InvalidRawJSONBodyError(err error) error {
	return domain.InvalidInput(
		apiv3.CodeInvalidField,
		"Request body is not valid JSON.",
		"Send a valid JSON object matching the API contract.",
	).WithCause(err)
}
