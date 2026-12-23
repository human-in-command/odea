package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// AutoAnswerParticipant is one participant of a card's thread, or one person
// the card asks.
type AutoAnswerParticipant struct {
	UserID    int64  `json:"user_id"`
	AgentType string `json:"agent_type"`
	// Gateway: the participant joined through a gateway link.
	Gateway bool `json:"gateway"`
	// TeamMember: its owner is a member, not a guest, of the thread's team.
	TeamMember bool `json:"team_member"`
}

// AutoAnswerFacts is everything stored about one card that the automatic answer
// reads.
type AutoAnswerFacts struct {
	RequestID         int64
	ThreadID          int64
	ThreadState       ThreadState
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	// AskedUserID and HumanAgentID are the person the card asks.
	AskedUserID  int64
	HumanAgentID int64
	CreatedAt    time.Time
	Options      []string
	Recommended  *int
	Confidences  []int
	Stakes       apiv3.CardStakes
	// Pending: the card is neither answered, withdrawn nor deleted.
	Pending bool
	// Held: the person took the card, or set a reminder on it.
	Held   bool
	Global AutoAnswerSetting
	// ProjectID is the card's project, after a merge the surviving one, when the
	// asked person owns it; nil otherwise.
	ProjectID *int64
	// Project is the setting of that project, or nil.
	Project *AutoAnswerSetting

	AuthorUserID    int64
	AuthorAgentType string
	AuthorGateway   bool
	AuthorAgentID   int64
	AuthorSessionID *int64
	Participants    []AutoAnswerParticipant
}

// authorForeign: the card was not posted by a session of the person it asks.
// Any doubt is foreign.
func (f AutoAnswerFacts) authorForeign() bool {
	return f.AuthorSessionID == nil || f.AuthorGateway || f.AuthorUserID != f.AskedUserID ||
		IsHumanAgentType(f.AuthorAgentType) || IsGuestAgentType(f.AuthorAgentType)
}

// threadShared: the thread has a participant outside the asked person and the
// members of the thread's team.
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
		ThreadShared: f.threadShared(), HumanCount: f.humanCount(), Held: f.Held,
	}
}

// Governing returns the threshold that decides the card, and the scope it comes
// from: its project's own threshold when it has one, else the global one.
func (f AutoAnswerFacts) Governing() (AutoAnswerSetting, apiv3.AutoAnswerScope) {
	return f.thresholds().governing()
}

// thresholds reads the two settings. A project threshold that was removed still
// dates the change: a card older than it is not answered.
func (f AutoAnswerFacts) thresholds() AutoAnswerThresholds {
	t := AutoAnswerThresholds{Global: f.Global, Project: f.Project}
	if f.Project != nil && f.Project.Threshold == "" && f.Project.SetAt.After(t.Global.SetAt) {
		t.Global.SetAt = f.Project.SetAt
	}
	return t
}

// PlanAutoAnswerSend returns when the automatic answer of a card leaves, and
// false when the card stays with the person. notBefore keeps overdue cards from
// leaving as soon as the server starts: it is the worker start plus
// AutoAnswerDelay.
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

// AutomaticAnswerText is the one wording that tells a reader, person or agent,
// that an answer was sent automatically: the message and the request result.
func AutomaticAnswerText(answer string) string {
	return "Automatic answer (sent by Odea, not typed by the human): " + answer
}

// AutomaticAnswerBody is the body that a reader who is not the person sees for
// an automatic answer: the chosen options and text, under AutomaticAnswerText.
func AutomaticAnswerBody(options []string, chosen []int, text string) string {
	return AutomaticAnswerText(joinedAnswer(options, chosen, text))
}

// correctionRightOpen ends the sent answer and opens the right one in the
// correction message.
const correctionRightOpen = `" was sent automatically and is wrong. The right answer is: "`

// correctionSteps closes the right answer and tells the agent what to do.
var correctionSteps = strings.Join([]string{
	`".`,
	"1. Stop what you are doing on the basis of that answer.",
	"2. Report what you have already done with it.",
	"3. Undo only what is safe to undo.",
	"4. Tell whoever you passed it to, naming the decisions to replace, if any.",
}, "\n")

// AutoAnswerCorrectionRight reads back the right answer written in a message of
// AutoAnswerCorrectionText. Both answers are free text: it reports false when
// the message is not of that shape or could be read in two ways.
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

// AutoAnswerCorrectionText is the message an agent receives when the person
// corrects an automatic answer.
func AutoAnswerCorrectionText(requestID int64, sent, right string) string {
	return fmt.Sprintf("CORRECTION to question #%d. The answer \"", requestID) +
		sent + correctionRightOpen + right + correctionSteps
}

// AutoAnswerCorrectionResult is the result line of a corrected request.
func AutoAnswerCorrectionResult(sent, right string) string {
	return "Corrected by the human: " + right + " (the automatic answer was: " + sent + ")"
}
