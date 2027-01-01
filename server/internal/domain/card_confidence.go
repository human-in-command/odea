package domain

import (
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// A card posted without a confidence keeps nothing: it is posted as before.
type CardConfidence struct {
	Confidences []int
	Stakes      apiv3.CardStakes
	// Only a card with a confidence records it, so a card without one changes nothing.
	ProjectFromSession bool
}

func CheckCardConfidence(rawConfidence, rawStakes *string, optionCount int, recommended *int) (CardConfidence, error) {
	if rawStakes != nil && !apiv3.CardStakes(*rawStakes).Valid() {
		return CardConfidence{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Stakes must be one value of the list: "+joinCardStakes()+".",
			"Give one value of the list to --stakes.",
			apiv3.FieldProblem{Name: "request.stakes", Problem: "not a value of the list"},
		)
	}
	if rawConfidence == nil {
		if rawStakes != nil {
			return CardConfidence{}, InvalidInput(
				apiv3.CodeInvalidField,
				"Stakes only qualify a confidence: --stakes needs --confidence.",
				"Add --confidence \"<one value per option>\", or remove --stakes.",
				apiv3.FieldProblem{Name: "request.stakes", Problem: "cannot be set without confidence"},
			)
		}
		return CardConfidence{}, nil
	}
	if rawStakes == nil {
		return CardConfidence{}, PreFlightRequired(
			apiv3.CodeStakesRequired,
			"A card with a confidence must say what answering it commits: stakes is missing.",
			"Rerun with --stakes <value>, one of: "+joinCardStakes()+". A card that grants a lasting permission is other.",
		)
	}
	confidences, ok := parseCardConfidence(*rawConfidence)
	if !ok {
		return CardConfidence{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Confidence must be whole numbers from 0 to 100, separated by |.",
			"Give one number per option, for example --confidence \"96|3\".",
			apiv3.FieldProblem{Name: "request.confidence", Problem: "not a list of whole numbers"},
		)
	}
	if len(confidences) != optionCount {
		return CardConfidence{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Confidence needs one number per option: "+strconv.Itoa(len(confidences))+" given, "+strconv.Itoa(optionCount)+" option(s).",
			"Give one --option per answer and one confidence per option, in the same order.",
			apiv3.FieldProblem{Name: "request.confidence", Problem: "count does not match the options"},
		)
	}
	if recommended != nil && *recommended != 0 {
		return CardConfidence{}, InvalidInput(
			apiv3.CodeInvalidField,
			"A card with a confidence recommends option 1 only.",
			"Rerun with --recommend 1, or without --recommend.",
			apiv3.FieldProblem{Name: "request.recommended", Problem: "must be option 1 with confidence"},
		)
	}
	if !ValidateConfidences(confidences, optionCount) {
		return CardConfidence{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Confidences must each be 0 to 100, add up to at most 100, and option 1 must be strictly the highest.",
			"Lower the other options or raise option 1 so that option 1 is strictly the highest, and keep the total at most 100.",
			apiv3.FieldProblem{Name: "request.confidence", Problem: "breaks the confidence rule"},
		)
	}
	return CardConfidence{
		Confidences:        confidences,
		Stakes:             apiv3.CardStakes(*rawStakes),
		ProjectFromSession: true,
	}, nil
}

func parseCardConfidence(raw string) ([]int, bool) {
	parts := strings.Split(raw, "|")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" || len(token) > 3 {
			return nil, false
		}
		for _, c := range token {
			if c < '0' || c > '9' {
				return nil, false
			}
		}
		n, err := strconv.Atoi(token)
		if err != nil || n > 100 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func joinCardStakes() string {
	values := make([]string, 0, len(apiv3.AllCardStakes()))
	for _, v := range apiv3.AllCardStakes() {
		values = append(values, string(v))
	}
	return strings.Join(values, ", ")
}
