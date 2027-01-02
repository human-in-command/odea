package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func NormalizeBlockType(raw string) (string, *Refusal) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "text", "texte":
		return "text", nil
	case "attachment", "piece":
		return "attachment", nil
	case "section":
		return "section", nil
	default:
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Unsupported block type.",
			"Use one of: text, attachment, or section.",
			apiv3.FieldProblem{Name: "type", Problem: "must be text, attachment, or section"},
		)
	}
}

func NormalizeAudience(raw string) (string, *Refusal) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "human":
		return "human", nil
	case "agents", "agent":
		return "agents", nil
	default:
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Unsupported audience value.",
			"Use 'human' or 'agents'.",
			apiv3.FieldProblem{Name: "audience", Problem: "must be human or agents"},
		)
	}
}

type DeckRoundSummary struct {
	N          int
	ReadyAt    *time.Time
	ReviewedAt *time.Time
}

// Only a first draft, which its readers have never received, is left out of their lists.
// A draft in a later round was delivered before: it stays listed, and its new round shows once marked ready (#130).
func DeckHiddenAsDraft(state string, round int) bool {
	return state == "draft" && round <= 1
}

// Global remarks once recorded in round 1 by mistake come back this way, without a data migration (#134).
func GlobalRemarkInRound(remarkRound int, resolved bool, target int) bool {
	if remarkRound <= 0 {
		remarkRound = 1
	}
	if target <= 0 {
		target = 1
	}
	if remarkRound == target {
		return true
	}
	return remarkRound < target && !resolved
}

func ReviewOfRound(readyAt, reviewedAt *time.Time) *time.Time {
	if reviewedAt == nil {
		return nil
	}
	if readyAt != nil && reviewedAt.Before(*readyAt) {
		return nil
	}
	return reviewedAt
}

// A draft above round 1 has no review of its own: the feedback that reopened it closed the previous round,
// and the messages of that feedback may carry the draft's number (#1915).
func ReviewOfCurrentRound(state string, round int, readyAt, roundReviewedAt, deckReviewedAt *time.Time) *time.Time {
	if state == "draft" && round > 1 {
		return nil
	}
	if last := ReviewOfRound(readyAt, deckReviewedAt); last != nil {
		return last
	}
	return ReviewOfRound(readyAt, roundReviewedAt)
}

func DeckRoundForHuman(state string, round, requested int) int {
	if state != "draft" || round <= 1 {
		return requested
	}
	if requested <= 0 || requested >= round {
		return round - 1
	}
	return requested
}

// Empty defaults to "ready" for backward compatibility; agent-audience decks are always created in the "ready" state.
func NormalizeDeckState(raw, audience string) (string, *Refusal) {
	st := strings.ToLower(strings.TrimSpace(raw))
	if st == "" {
		st = "ready"
	}
	if st != "draft" && st != "ready" {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Unsupported deck state.",
			"Use 'draft' or 'ready'.",
			apiv3.FieldProblem{Name: "state", Problem: "must be draft or ready"},
		)
	}
	if audience == "agents" {
		st = "ready"
	}
	return st, nil
}

func ValidateDeckChoices(raw []DeckChoice) ([]DeckChoice, *Refusal) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) < 2 || len(raw) > 4 {
		return nil, InvalidInput(
			apiv3.CodeInvalidChoices,
			"A panel offers between 2 and 4 choices.",
			"Provide between 2 and 4 distinct choices, or none to ask no decision.",
			apiv3.FieldProblem{Name: "choices", Problem: "must contain between 2 and 4 entries"},
		)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]DeckChoice, 0, len(raw))
	for i, c := range raw {
		label := strings.TrimSpace(c.Label)
		labelLen := utf8.RuneCountInString(label)
		if labelLen < 1 || labelLen > 40 {
			return nil, InvalidInput(
				apiv3.CodeInvalidChoices,
				fmt.Sprintf("Choice #%d label must be between 1 and 40 characters.", i+1),
				"Provide a concise non-empty label of at most 40 characters for every choice.",
				apiv3.FieldProblem{Name: "choices", Problem: "each label must be 1..40 characters"},
			)
		}
		key := NormalizeDeckChoiceKey(c.Key)
		if key == "" {
			key = ChoiceKeyOf(label)
		}
		if !choiceKeyPattern.MatchString(key) {
			return nil, InvalidInput(
				apiv3.CodeInvalidChoices,
				fmt.Sprintf("Choice key %q is invalid.", key),
				"Choice keys must match ^[a-z0-9_]{1,40}$.",
				apiv3.FieldProblem{Name: "choices", Problem: "invalid choice key format"},
			)
		}
		if key == "to_review" {
			return nil, InvalidInput(
				apiv3.CodeInvalidChoices,
				"Choice key 'to_review' is reserved for undecided blocks.",
				"Choose a different key name for this option.",
				apiv3.FieldProblem{Name: "choices", Problem: "'to_review' is reserved"},
			)
		}
		if _, dup := seen[key]; dup {
			return nil, InvalidInput(
				apiv3.CodeInvalidChoices,
				fmt.Sprintf("Duplicate choice key %q.", key),
				"Ensure every choice has a unique key.",
				apiv3.FieldProblem{Name: "choices", Problem: "duplicate choice key"},
			)
		}
		seen[key] = struct{}{}
		out = append(out, DeckChoice{
			Key:    key,
			Label:  label,
			Resume: c.Resume,
		})
	}
	return out, nil
}

func IsBlockDecided(status *string) bool {
	if status == nil {
		return false
	}
	st := strings.ToLower(strings.TrimSpace(*status))
	return st != "" && st != "to_review" && st != "a_voir"
}

func ValidateGatewayName(raw string) (string, *Refusal) {
	name := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if length := utf8.RuneCountInString(name); length < GatewayNameMinLen || length > GatewayNameMaxLen {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Gateway guest name must be between 2 and 40 characters.",
			"Provide a guest name between 2 and 40 characters.",
			apiv3.FieldProblem{Name: "name", Problem: "must be between 2 and 40 characters"},
		)
	}
	return name, nil
}

func NormalizeGatewayCode(raw string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return strings.ToUpper(cleaned)
}

// Empty defaults to read_write for backward compatibility.
func ValidateGatewayPermissions(raw string) (string, *Refusal) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return GatewayPermissionReadWrite, nil
	}
	switch mode {
	case GatewayPermissionReadWrite, GatewayPermissionReadOnly, GatewayPermissionWriteOnly, GatewayPermissionReadAsk:
		return mode, nil
	default:
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Unsupported gateway permissions mode.",
			"Use one of: read_write, read_only, write_only, or read_ask.",
			apiv3.FieldProblem{Name: "permissions", Problem: "must be read_write, read_only, write_only, or read_ask"},
		)
	}
}

// Gateway proposal action values persisted in gateway_proposals.action.
const (
	GatewayProposalActionCreate = "create"
	GatewayProposalActionRearm  = "rearm"
	GatewayProposalActionExtend = "extend"
	GatewayProposalActionRevoke = "revoke"
)

// It carries no code and opens no access.
type GatewayProposal struct {
	ID               int64
	ThreadID         int64
	Action           string
	TargetGatewayID  *int64
	Name             string
	DurationHours    int
	IncludeHistory   bool
	Permissions      string
	RequesterAgentID *int64
	RequesterSession *int64
	RequesterHandle  string
	State            string
	Reason           string
	GatewayID        *int64
	CreatedAt        time.Time
	DecidedAt        *time.Time
}

func (p GatewayProposal) NormalizedAction() string {
	switch p.Action {
	case GatewayProposalActionRearm, GatewayProposalActionExtend, GatewayProposalActionRevoke:
		return p.Action
	default:
		return GatewayProposalActionCreate
	}
}

func ValidateDeckQuestion(raw *string) (*string, *Refusal) {
	if raw == nil {
		return nil, nil
	}
	q := strings.TrimSpace(*raw)
	if q == "" {
		return nil, nil
	}
	if strings.ContainsAny(q, "\r\n") {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			"The question of a deck is one line.",
			"Write the question on one line, without a line break.",
			apiv3.FieldProblem{Name: "question", Problem: "must be one line"},
		)
	}
	if utf8.RuneCountInString(q) > apiv3.DeckQuestionMaxLen {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("The question of a deck is at most %d characters.", apiv3.DeckQuestionMaxLen),
			fmt.Sprintf("Shorten the question to one line of %d characters or fewer.", apiv3.DeckQuestionMaxLen),
			apiv3.FieldProblem{Name: "question", Problem: fmt.Sprintf("must be 1 to %d characters", apiv3.DeckQuestionMaxLen)},
		)
	}
	return &q, nil
}

func ValidateRecommended(rec *int, choices []DeckChoice) *Refusal {
	if rec == nil {
		return nil
	}
	if *rec < 1 || *rec > len(choices) {
		what := fmt.Sprintf("choice %d", *rec)
		if len(choices) == 0 {
			what = "a choice: this panel offers none"
		}
		return InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("The recommended choice must be one of the panel's choices, not %s.", what),
			fmt.Sprintf("Give the 1-based position of one of the %d choices of this panel, or omit it.", len(choices)),
			apiv3.FieldProblem{Name: "recommended", Problem: "must be the 1-based index of one of the panel's choices"},
		)
	}
	return nil
}
