package contract

import (
	"regexp"

	"odea/shared/apiv3"
)

// Matches a model that no longer exists: 'model', then one id, then the verb. A bare verb needs a quoted id or one with a separator or a digit, so 'model file not found' never matches.
// Also after 'was / is / has been' with any single-token id. A 404 on a file, or 'the model called a tool ... not found', never matches.
var modelGoneRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bmodel\b\s+(?:` + "`[^`\\s]{1,120}`" + `|["'][^"'\s]{1,120}["']|[\w./:@~+-]*[./:@~+-][\w./:@~+-]*|[\w./:@~+-]*[0-9][\w./:@~+-]*)?\s*(?:does not exist|not found|no longer (?:exists|available)|withdrawn|retired)\b`),
	regexp.MustCompile(`(?i)\bmodel\b\s+(?:` + "`[^`\\s]{1,120}`" + `|["'][^"'\s]{1,120}["']|[\w./:@~+-]{1,120})\s+(?:was|is|has been)\s+(?:does not exist|not found|no longer (?:exists|available)|withdrawn|retired)\b`),
	regexp.MustCompile(`(?i)\b(?:model_not_found|unknown_model|unknown model|no_such_model|model_unavailable|model_retired)\b`),
	// cursor-agent answers an unknown model only on stderr: "Cannot use this model: …".
	regexp.MustCompile(`(?i)\bcannot use this model\b`),
}

var (
	quotaRe = regexp.MustCompile(`(?i)rate[-_ ]?limit|quota|usage limit|hit your limit|weekly limit|` +
		`out of credits|insufficient credits|credit balance|too many requests|free-models-per-day|` +
		`\b(?:http|status|code|error) 429\b`)
	networkRe = regexp.MustCompile(`(?i)timed? ?out|timeoutexpired|deadline exceeded|no such host|` +
		`connection (?:refused|reset|closed)|\bECONN\w+|\bENOTFOUND\b|\bEAI_AGAIN\b|fetch failed|unreachable|` +
		`tls handshake|broken pipe|socket hang up|\bnetwork\b`)
)

// Quota causes that mean the plan itself ran out, not one busy model or a momentary rate limit.
var usageLimitRe = regexp.MustCompile(`(?i)quota|usage limit|hit your limit|weekly limit|` +
	`out of credits|insufficient credits|credit balance|free-models-per-day`)

// Odea hears of a cut by a usage limit at once: the session has unfinished work and must not wait for a third failure in a row.
func CutByLimit(cause string) bool {
	return ClassifyFailure(cause) == apiv3.TurnFailureQuota && usageLimitRe.MatchString(cause)
}

// Derived here once and sent with the turn-failure report: the server validates the value against the closed list and never re-classifies it.
func ClassifyFailure(cause string) apiv3.TurnFailureKind {
	if ModelGone(cause) {
		return apiv3.TurnFailureModelGone
	}
	if SignInNeeded(cause) {
		return apiv3.TurnFailureSignIn
	}
	if quotaRe.MatchString(cause) {
		return apiv3.TurnFailureQuota
	}
	if networkRe.MatchString(cause) {
		return apiv3.TurnFailureNetwork
	}
	return apiv3.TurnFailureOther
}

// Odea hears of a gone model at once: another attempt cannot help.
func ModelGone(cause string) bool {
	for _, re := range modelGoneRes {
		if re.MatchString(cause) {
			return true
		}
	}
	return false
}
