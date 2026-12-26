package contract

import (
	"slices"
	"strings"

	"odea/shared/apiv3"
)

// The words and codes by which each tool states a failure. A new message of a
// provider is added here, with its sample in testdata/failure_samples.json: the
// adapters hold no such list. A failure that matches nothing stays unknown and
// no decision is taken on it.

// SignMark: what a sign tells the adapter that reads it, a closed list.
type SignMark string

const (
	// MarkRefusal: the provider refuses the turn for quota, credit or rate.
	MarkRefusal SignMark = "refusal"
	// MarkLasting: such a refusal lasts: the plan is spent, not one model busy.
	MarkLasting SignMark = "lasting"
	// MarkBusy: such a refusal passes by itself: a busy model or a short burst.
	MarkBusy SignMark = "busy"
	// MarkUnavailable: the endpoint cannot serve for now.
	MarkUnavailable SignMark = "unavailable"
	// MarkModelGone: the model does not exist, in words of that tool alone.
	MarkModelGone SignMark = "modelGone"
	// MarkSignedOut: the tool must be signed in again.
	MarkSignedOut SignMark = "signedOut"
	// MarkNames429: free text that stands for a missing status 429.
	MarkNames429 SignMark = "names429"
	// MarkWindowHours: the spent window is the five-hour one.
	MarkWindowHours SignMark = "windowHours"
	// MarkWindowDay: the spent window is the day's.
	MarkWindowDay SignMark = "windowDay"
	// MarkWindowCycle: the spent window is the billing cycle's.
	MarkWindowCycle SignMark = "windowCycle"
)

// FailureSign: one line of the table, a text or a code.
type FailureSign struct {
	// Text is looked for in the message, whatever its case unless ExactCase.
	Text string
	// Code is a structured status or error code, compared as a whole.
	Code string
	Kind apiv3.TurnFailureKind
	Mark SignMark
	// Sample is the id of the message in testdata/failure_samples.json.
	Sample    string
	ExactCase bool
	AtEnd     bool
}

// anyTool: the signs read for no tool in particular.
const anyTool = ""

var failureSigns = map[string][]FailureSign{
	"claude-code": {
		refusal("hit your limit", "claude-hit-limit"),
		refusal("usage limit", "claude-usage-limit"),
		refusal("rate_limit_error", "claude-rate-limit-error"),
		refusal("rate limit exceeded", "claude-rate-limit-exceeded"),
		refusal("quota exceeded", "claude-quota"),
		refusal("http 429", "claude-quota"),
		refusal("status 429", "status-429"),
		refusal("error 429", "error-429"),
		exactCase(signedOut("Login reached its time limit", "claude-login-limit")),
		exactCase(signedOut("/login", "claude-login-limit")),
	},
	"cursor-agent": {
		refusal("hit your limit", "claude-hit-limit"),
		refusal("usage limit", "cursor-usage-limit"),
		refusal("spending limit", "cursor-spending-limit"),
		refusal("monthly limit", "monthly-limit"),
		refusal("plan limit", "cursor-plan-limit"),
		refusal("quota exceeded", "cursor-quota"),
		refusal("insufficient_quota", "cursor-insufficient-quota-code"),
		refusal("insufficient quota", "cursor-insufficient-quota"),
		refusal("out of credit", "cursor-credit"),
		refusal("credit balance", "credit-balance"),
		refusal("rate_limit_error", "cursor-rate-limit-error"),
		refusal("rate limit exceeded", "rate-limit-exceeded"),
		refusal("rate-limited", "rate-limited"),
		refusal("too many requests", "http-429-many"),
		refusal("resource_exhausted", "resource-exhausted"),
		refusal("http 429", "http-429-many"),
		refusal("status 429", "status-429"),
		refusal("code 429", "code-429"),
		refusal("error 429", "error-429"),
		modelGone("cannot use this model", "cursor-model"),
	},
	"gemini": {
		coded(refusal("", "gemini-rate-limit"), "429"),
		refusal("resource_exhausted", "resource-exhausted"),
		refusal("quota exceeded", "resource-exhausted"),
		refusal("usage limit", "gemini-usage-limit"),
		refusal("rate limit", "gemini-rate-limit"),
		refusal("rate-limited", "rate-limited"),
		refusal("rate_limit_error", "claude-rate-limit-error"),
		refusal("ratelimit", "ratelimit"),
		refusal("too many requests", "http-429-many"),
		refusal("capacity exceeded", "capacity"),
		refusal("model_capacity_exhausted", "gemini-capacity-exhausted"),
		refusal("exhausted your capacity", "gemini-exhausted-capacity"),
		refusal("http 429", "http-429"),
		refusal("status 429", "gemini-rate-limit"),
		refusal("status: 429", "status-colon-429"),
		refusal("code 429", "code-429"),
		refusal("error 429", "error-429"),
		modelGone("unknown model id", "gemini-unknown-model-id"),
		modelGone("model_not_found", "gemini-model-not-found"),
		modelGone("model not found", "gemini-model-not-found-text"),
		modelGone("model is not supported", "gemini-model-not-supported"),
		modelGone("unsupported model", "gemini-unsupported-model"),
		modelGone("model unavailable", "gemini-model-unavailable"),
		modelGone("model_unavailable", "gemini-model-unavailable-code"),
		signedOut("oauth token expired", "gemini-oauth-expired"),
		signedOut("token has expired", "gemini-token-has-expired"),
		signedOut("token expired", "gemini-token-expired"),
		signedOut("invalid_grant", "gemini-invalid-grant"),
		signedOut("unauthenticated", "gemini-unauthenticated"),
		signedOut("authentication required", "gemini-auth-required"),
		signedOut("credentials expired", "gemini-creds-expired"),
		signedOut("re-authenticate", "gemini-reauth"),
		signedOut("please sign in", "gemini-signin"),
		signedOut("please log in", "gemini-login"),
	},
	"grok": {
		coded(refusal("", "grok-weekly"), "429"),
		refusal("rate-limited", "rate-limited"),
		refusal("rate limit", "rate-limit-exceeded"),
		refusal("ratelimit", "ratelimit"),
		refusal("quota exceeded", "cursor-quota"),
		refusal("insufficient credits", "insufficient-credits"),
		refusal("out of credits", "out-of-credits"),
		refusal("credit balance", "credit-balance"),
		refusal("too many requests", "grok-burst"),
		refusal("usage limit", "grok-weekly"),
		refusal("weekly limit", "grok-weekly-limit"),
		refusal("http 429", "grok-weekly"),
		refusal("status 429", "status-429"),
		refusal("code 429", "code-429"),
		refusal("error 429", "error-429"),
		busy("upstream", "upstream"),
		busy("per minute", "grok-burst"),
		busy("per-minute", "per-minute-dash"),
		busy("rpm", "rpm"),
		busy("tpm", "tpm"),
		busy("try again in a few seconds", "grok-burst"),
		lasting("quota", "daily"),
		lasting("weekly", "grok-weekly"),
		lasting("credit", "credit-balance"),
		windowHours("5h", "five-h"),
		windowHours("five hour", "five-hour"),
		windowHours("5-hour", "five-hour-dash"),
		windowDay("daily", "daily"),
		windowDay("per day", "per-day"),
		windowDay("per-day", "free-per-day"),
	},
	"opencode": {
		coded(refusal("", "upstream"), "429"),
		coded(refusal("", "insufficient-credits"), "402"),
		refusal("rate-limited", "rate-limited"),
		refusal("rate limit", "rate-limit-exceeded"),
		refusal("ratelimit", "ratelimit"),
		refusal("quota exceeded", "cursor-quota"),
		refusal("insufficient_quota", "cursor-insufficient-quota-code"),
		refusal("insufficient quota", "cursor-insufficient-quota"),
		refusal("exceeded your current quota", "current-quota"),
		refusal("exceeded your quota", "your-quota"),
		refusal("insufficient credits", "insufficient-credits"),
		refusal("insufficient credit", "insufficient-credit"),
		refusal("out of credit", "cursor-credit"),
		refusal("credit balance", "credit-balance"),
		refusal("key limit exceeded", "key-limit"),
		refusal("spending limit", "spending-limit"),
		refusal("usage limit", "gemini-usage-limit"),
		refusal("monthly limit", "monthly-limit"),
		refusal("too many requests", "http-429-many"),
		refusal("http 429", "http-429"),
		refusal("status 429", "status-429"),
		refusal("status: 429", "status-colon-429"),
		refusal("code 429", "code-429"),
		refusal("error 429", "error-429"),
		refusal("free-models-per-day", "free-per-day"),
		lasting("usage limit", "gemini-usage-limit"),
		lasting("quota", "cursor-quota"),
		lasting("credit", "credit-balance"),
		lasting("key limit", "key-limit"),
		lasting("spending limit", "spending-limit"),
		lasting("month", "monthly-limit"),
		lasting("per-day", "free-per-day"),
		lasting("per day", "per-day"),
		lasting("daily", "daily"),
		lasting("budget", "budget"),
		lasting("billing", "billing"),
		lasting("balance", "credit-balance"),
		lasting("insufficient", "insufficient-credit"),
		busy("upstream", "upstream"),
		busy("temporarily rate-limited", "upstream"),
		busy("temporarily rate limited", "temp-rate-limited"),
		busy("temporarily unavailable", "temp-unavailable"),
		busy("model is busy", "model-is-busy"),
		busy("model busy", "model-busy"),
		busy("concurrent requests", "concurrent"),
		busy("overloaded", "overloaded"),
		busy("try again shortly", "model-is-busy"),
		busy("retry shortly", "retry-shortly"),
		coded(unavailable("", "bad-gateway"), "502"),
		coded(unavailable("", "service-unavailable"), "503"),
		unavailable("http 503", "http-503"),
		unavailable("status 503", "status-503"),
		unavailable("status: 503", "status-colon-503"),
		unavailable("code 503", "code-503"),
		unavailable("error 503", "error-503"),
		unavailable("http 502", "http-502"),
		unavailable("status 502", "status-502"),
		unavailable("status: 502", "status-colon-502"),
		unavailable("code 502", "code-502"),
		unavailable("error 502", "error-502"),
		unavailable("service unavailable", "service-unavailable"),
		unavailable("bad gateway", "bad-gateway"),
		unavailable("model is loading", "service-unavailable"),
		unavailable("loading model", "loading-model"),
		atEnd(modelGone(": not found", "not-found-suffix")),
		windowDay("per-day", "free-per-day"),
		windowDay("per day", "per-day"),
		windowDay("daily", "daily"),
		windowCycle("month", "monthly-limit"),
		windowCycle("budget", "budget"),
		windowCycle("credit", "credit-balance"),
		windowCycle("billing", "billing"),
		windowCycle("balance", "credit-balance"),
		windowCycle("insufficient", "insufficient-credit"),
		windowCycle("key limit", "key-limit"),
		windowCycle("spending limit", "spending-limit"),
	},
	"vibe": {
		coded(refusal("", "vibe-429"), "429"),
		coded(refusal("", "code-1300"), "1300"),
		coded(refusal("", "vibe-429"), "rate_limit"),
		refusal("rate-limited", "rate-limited"),
		refusal("rate limit", "vibe-429"),
		refusal("rate limits exceeded", "vibe-limits"),
		refusal("ratelimit", "ratelimit"),
		refusal("quota exceeded", "cursor-quota"),
		refusal("insufficient_quota", "cursor-insufficient-quota-code"),
		refusal("insufficient quota", "cursor-insufficient-quota"),
		refusal("too many requests", "http-429-many"),
		refusal("http 429", "budget"),
		refusal("status 429", "status-429"),
		refusal("code 429", "code-429"),
		refusal("status: 429", "status-colon-429"),
		refusal("error 429", "error-429"),
		refusal("capacity exceeded", "capacity"),
		refusal("credit balance", "budget"),
		refusal("monthly limit", "monthly-limit"),
		refusal("code 1300", "code-1300"),
		names429("429", "bare-429"),
		windowCycle("month", "monthly-limit"),
		windowCycle("budget", "budget"),
		windowCycle("credit", "credit-balance"),
		windowCycle("billing", "billing"),
		windowCycle("balance", "credit-balance"),
		windowCycle("insufficient", "insufficient-credit"),
		windowDay("per-day", "free-per-day"),
		windowDay("per day", "per-day"),
		windowDay("daily", "daily"),
	},
	// the shared reading of the quota window, for a tool without its own.
	anyTool: {
		windowDay("per-day", "free-per-day"),
		windowDay("per day", "per-day"),
		windowDay("daily", "daily"),
		windowCycle("month", "monthly-limit"),
		windowCycle("budget", "budget"),
		windowCycle("credit", "credit-balance"),
		windowCycle("billing", "billing"),
		windowCycle("balance", "credit-balance"),
		windowCycle("insufficient", "insufficient-credit"),
	},
}

// ReadFailureSign (pure): the sign of this mark that a failure of this tool
// carries. A matching code is answered first; otherwise the text is read.
func ReadFailureSign(tool string, mark SignMark, text string, codes ...string) (FailureSign, bool) {
	signs := failureSigns[tool]
	for _, s := range signs {
		if s.Mark == mark && s.Code != "" && slices.Contains(codes, s.Code) {
			return s, true
		}
	}
	lower := strings.ToLower(text)
	for _, s := range signs {
		if s.Mark == mark && s.Text != "" && s.in(text, lower) {
			return s, true
		}
	}
	return FailureSign{}, false
}

// HasFailureSign (pure): ReadFailureSign, when only the answer matters.
func HasFailureSign(tool string, mark SignMark, text string, codes ...string) bool {
	_, found := ReadFailureSign(tool, mark, text, codes...)
	return found
}

// HasSharedFailureSign (pure): HasFailureSign, for the signs of no tool in
// particular.
func HasSharedFailureSign(mark SignMark, text string) bool {
	return HasFailureSign(anyTool, mark, text)
}

func (s FailureSign) in(text, lower string) bool {
	want := s.Text
	if !s.ExactCase {
		text, want = lower, strings.ToLower(want)
	}
	if s.AtEnd {
		return strings.HasSuffix(text, want)
	}
	return strings.Contains(text, want)
}

func refusal(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkRefusal, Sample: sample}
}

func lasting(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkLasting, Sample: sample}
}

func busy(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkBusy, Sample: sample}
}

func unavailable(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureNetwork, Mark: MarkUnavailable, Sample: sample}
}

func modelGone(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureModelGone, Mark: MarkModelGone, Sample: sample}
}

func signedOut(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureSignIn, Mark: MarkSignedOut, Sample: sample}
}

func names429(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkNames429, Sample: sample}
}

func windowHours(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkWindowHours, Sample: sample}
}

func windowDay(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkWindowDay, Sample: sample}
}

func windowCycle(text, sample string) FailureSign {
	return FailureSign{Text: text, Kind: apiv3.TurnFailureQuota, Mark: MarkWindowCycle, Sample: sample}
}

func coded(s FailureSign, code string) FailureSign {
	s.Code = code
	return s
}

func exactCase(s FailureSign) FailureSign {
	s.ExactCase = true
	return s
}

func atEnd(s FailureSign) FailureSign {
	s.AtEnd = true
	return s
}
