package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type AutoAnswerParticipant struct {
	UserID     int64  `json:"user_id"`
	AgentType  string `json:"agent_type"`
	Gateway    bool   `json:"gateway"`
	TeamMember bool   `json:"team_member"`
}

type AutoAnswerFacts struct {
	RequestID         int64
	ThreadID          int64
	ThreadState       ThreadState
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	AskedUserID       int64
	HumanAgentID      int64
	CreatedAt         time.Time
	Options           []string
	Recommended       *int
	Confidences       []int
	Stakes            apiv3.CardStakes
	AnswerMode        apiv3.QuestionAnswerMode
	Pending           bool
	Held              bool
	Timed             bool
	Global            AutoAnswerSetting
	ProjectID         *int64
	Project           *AutoAnswerSetting

	AuthorUserID    int64
	AuthorAgentType string
	AuthorGateway   bool
	AuthorAgentID   int64
	AuthorSessionID *int64
	Participants    []AutoAnswerParticipant
}

// Any doubt counts as foreign.
func (f AutoAnswerFacts) authorForeign() bool {
	return f.AuthorSessionID == nil || f.AuthorGateway || f.AuthorUserID != f.AskedUserID ||
		IsHumanAgentType(f.AuthorAgentType) || IsGuestAgentType(f.AuthorAgentType)
}

func (f AutoAnswerFacts) threadShared() bool {
	for _, p := range f.Participants {
		if p.Gateway || IsGuestAgentType(p.AgentType) {
			return true
		}
		if p.UserID != f.AskedUserID && !p.TeamMember {
			return true
		}
	}
	return false
}

func (f AutoAnswerFacts) humanCount() int {
	humans := map[int64]bool{f.AskedUserID: true}
	for _, p := range f.Participants {
		if IsHumanAgentType(p.AgentType) {
			humans[p.UserID] = true
		}
	}
	return len(humans)
}

func (f AutoAnswerFacts) card() AutoAnswerCard {
	return AutoAnswerCard{
		At: f.CreatedAt, OptionCount: len(f.Options), Recommended: f.Recommended,
		Confidences: f.Confidences, Stakes: f.Stakes, AuthorForeign: f.authorForeign(),
		ThreadShared: f.threadShared(), HumanCount: f.humanCount(), AnswerMode: f.AnswerMode, Held: f.Held, Timed: f.Timed,
	}
}

func (f AutoAnswerFacts) Governing() (AutoAnswerSetting, apiv3.AutoAnswerScope) {
	return f.thresholds().governing()
}

// A project threshold that was removed still dates the change: a card older than it is not answered.
func (f AutoAnswerFacts) thresholds() AutoAnswerThresholds {
	t := AutoAnswerThresholds{Global: f.Global, Project: f.Project}
	if f.Project != nil && f.Project.Threshold == "" && f.Project.SetAt.After(t.Global.SetAt) {
		t.Global.SetAt = f.Project.SetAt
	}
	return t
}

// notBefore keeps overdue cards from leaving as soon as the server starts.
func PlanAutoAnswerSend(f AutoAnswerFacts, notBefore, now time.Time) (time.Time, bool) {
	if !f.Pending || f.ThreadState != ThreadStateOpen || f.AskedUserID <= 0 {
		return time.Time{}, false
	}
	plan := PlanAutoAnswer(f.card(), f.thresholds(), now)
	if !plan.Answered() {
		return time.Time{}, false
	}
	if notBefore.After(plan.DepartAt) {
		return notBefore, true
	}
	return plan.DepartAt, true
}

// The single wording that tells a reader, person or agent, that an answer was sent automatically.
func AutomaticAnswerText(answer string) string {
	return "Automatic answer (sent by Odea, not typed by the human): " + answer
}

func AutomaticAnswerBody(options []string, chosen []int, text string) string {
	return AutomaticAnswerText(joinedAnswer(options, chosen, text))
}

const correctionRightOpen = `" was sent automatically and is wrong. The right answer is: "`

var correctionSteps = strings.Join([]string{
	`".`,
	"1. Stop what you are doing on the basis of that answer.",
	"2. Report what you have already done with it.",
	"3. Undo only what is safe to undo.",
	"4. Tell whoever you passed it to, naming the decisions to replace, if any.",
}, "\n")

// Both answers are free text: it reports false when the message could be read in two ways.
func AutoAnswerCorrectionRight(message string) (string, bool) {
	if !strings.HasPrefix(message, "CORRECTION to question #") || strings.Count(message, correctionRightOpen) != 1 {
		return "", false
	}
	_, rest, _ := strings.Cut(message, correctionRightOpen)
	right, ok := strings.CutSuffix(rest, correctionSteps)
	if !ok || right == "" {
		return "", false
	}
	return right, true
}

func AutoAnswerCorrectionText(requestID int64, sent, right string) string {
	return fmt.Sprintf("CORRECTION to question #%d. The answer \"", requestID) +
		sent + correctionRightOpen + right + correctionSteps
}

func AutoAnswerCorrectionResult(sent, right string) string {
	return "Corrected by the human: " + right + " (the automatic answer was: " + sent + ")"
}
